package playit

import (
	"database/sql"
	"errors"
	"strings"
)

// ForServer pins tunnel operations to one server. The agent and its account
// remain shared by the installation.
func (s *Store) ForServer(id int64) *Store {
	copy := *s
	copy.serverID = id
	copy.serverSelected = true
	return &copy
}

// An unscoped caller keeps compatibility with the saved active project.
func (s *Store) server() (int64, error) {
	if s.serverSelected {
		return s.serverID, nil
	}
	var id int64
	err := s.DB.QueryRow(`SELECT COALESCE(instance_id,0) FROM active_instance WHERE id=1`).Scan(&id)
	return id, err
}

func (s *Store) serverConfig(config Config) (Config, error) {
	id, err := s.server()
	if err != nil || id == 0 {
		return config, err
	}
	config.ServerID = id
	// The global row may contain a legacy address entered before any server
	// existed. It must not be assigned to several servers implicitly.
	config.TunnelID, config.PublicAddress, config.LocalPort = "", "", 25565
	var external string
	var externalPort int
	err = s.DB.QueryRow(`SELECT tunnel_id, public_address, local_port, external_address, external_port, external_selected, forwarding_paused
		FROM server_playit_tunnels WHERE instance_id=?`, id).Scan(
		&config.TunnelID, &config.PublicAddress, &config.LocalPort, &external, &externalPort, &config.External, &config.ForwardingPaused)
	if errors.Is(err, sql.ErrNoRows) {
		return config, nil
	}
	if err == nil && (config.External || config.ManagementMode == ManagementExternal) {
		config.TunnelID, config.PublicAddress, config.LocalPort = "", external, externalPort
		config.External = external != ""
	}
	return config, err
}

func validateExternalConfig(address string, port int) error {
	if address == "" || len(address) > 255 || strings.ContainsAny(address, "\r\n\t /\\@?#") {
		return errors.New("enter a valid Playit public host and optional port")
	}
	if port < 1 || port > 65535 {
		return errors.New("local port must be between 1 and 65535")
	}
	return nil
}

func (s *Store) SaveExternalRoute(address string, port int) error {
	address = strings.TrimSpace(address)
	if err := validateExternalConfig(address, port); err != nil {
		return err
	}
	id, err := s.server()
	if err != nil {
		return err
	}
	result, err := s.DB.Exec(`INSERT INTO server_playit_tunnels(instance_id,external_address,external_port,external_selected)
		SELECT ?,?,?,1 WHERE NOT EXISTS (SELECT 1 FROM playit_saved_guest_tunnels WHERE instance_id=?)
		ON CONFLICT(instance_id) DO UPDATE SET external_address=excluded.external_address,
		external_port=excluded.external_port,external_selected=1 WHERE tunnel_id=''`, id, address, port, id)
	if err != nil {
		return err
	}
	updated, err := result.RowsAffected()
	if err == nil && updated == 0 {
		return errors.New("remove this server's managed or saved guest tunnel before adding an external address")
	}
	return err
}

func (s *Store) ClearExternalRoute() error {
	id, err := s.server()
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`UPDATE server_playit_tunnels SET external_address='',external_selected=0 WHERE instance_id=?`, id)
	return err
}

func (s *Store) OtherTunnelIDs(serverID int64) (map[string]bool, error) {
	rows, err := s.DB.Query(`SELECT tunnel_id FROM server_playit_tunnels WHERE instance_id<>? AND tunnel_id<>''`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = true
	}
	return ids, rows.Err()
}

// ExcludedTunnelIDs includes the assignments of other servers and recently
// deleted tunnels. Run data can keep returning a deleted tunnel briefly.
func (s *Store) ExcludedTunnelIDs(serverID int64) (map[string]bool, error) {
	ids, err := s.OtherTunnelIDs(serverID)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(`SELECT tunnel_id FROM deleted_playit_tunnels WHERE removed_at >= datetime('now','-1 day')
		UNION SELECT reserved_tunnel_id FROM playit_named_tunnels WHERE reserved_tunnel_id<>''
		UNION SELECT tunnel_id FROM playit_port_tunnels WHERE agent_id=(SELECT agent_id FROM playit_settings WHERE id=1)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = true
	}
	return ids, rows.Err()
}

func (s *Store) saveServerTunnel(id int64, tunnelID, publicAddress string, localPort int) error {
	return saveServerTunnel(s.DB, id, tunnelID, publicAddress, localPort)
}

func saveServerTunnel(db interface {
	Exec(string, ...any) (sql.Result, error)
}, id int64, tunnelID, publicAddress string, localPort int) error {
	_, err := db.Exec(`INSERT INTO server_playit_tunnels(instance_id,tunnel_id,public_address,local_port) VALUES(?,?,?,?)
		ON CONFLICT(instance_id) DO UPDATE SET tunnel_id=excluded.tunnel_id, public_address=excluded.public_address,
		local_port=excluded.local_port,
		forwarding_paused=CASE WHEN server_playit_tunnels.tunnel_id=excluded.tunnel_id THEN server_playit_tunnels.forwarding_paused ELSE 0 END`, id, strings.TrimSpace(tunnelID), strings.TrimSpace(publicAddress), localPort)
	return err
}

// CheckLocalPort keeps two managed tunnel assignments from sharing one
// local listener, which would direct them both to whichever server runs.
func (s *Store) CheckLocalPort(serverID int64, port int) error {
	return s.CheckLocalRange(serverID, port, port)
}

func (s *Store) CheckLocalRange(serverID int64, first, last int) error {
	return s.checkLocalRange(serverID, 0, first, last)
}

func (s *Store) CheckReassignmentPort(sourceID, targetID int64, port int) error {
	return s.checkLocalRange(targetID, sourceID, port, port)
}

func (s *Store) checkLocalRange(serverID, sourceID int64, first, last int) error {
	var used bool
	err := s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM server_playit_tunnels
		WHERE instance_id NOT IN (?,?) AND tunnel_id<>'' AND local_port BETWEEN ? AND ?
		UNION ALL SELECT 1 FROM playit_saved_guest_tunnels
		WHERE instance_id<>? AND local_port BETWEEN ? AND ?
		UNION ALL SELECT 1 FROM playit_port_tunnels WHERE agent_id=(SELECT agent_id FROM playit_settings WHERE id=1)
		AND local_port BETWEEN ? AND ?)`, serverID, sourceID, first, last, serverID, first, last, first, last).Scan(&used)
	if err == nil && used {
		return ErrReservedPort
	}
	return err
}

func (s *Store) MoveTunnel(sourceID, targetID int64, tunnelID, address string, port int) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var occupied bool
	err = tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM server_playit_tunnels
		WHERE instance_id=? AND (tunnel_id<>'' OR external_selected=1)
		UNION ALL SELECT 1 FROM playit_saved_guest_tunnels WHERE instance_id=?)`, targetID, targetID).Scan(&occupied)
	if err != nil {
		return err
	}
	if occupied {
		return errors.New("the destination server already has a Playit tunnel")
	}
	result, err := tx.Exec(`UPDATE server_playit_tunnels SET tunnel_id='', public_address='', local_port=25565, forwarding_paused=0
		WHERE instance_id=? AND tunnel_id=? AND external_selected=0`, sourceID, tunnelID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("the tunnel assignment changed")
	}
	if err := saveServerTunnel(tx, targetID, tunnelID, address, port); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) HasManagedTunnel(serverID int64) (bool, error) {
	var linked bool
	err := s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM server_playit_tunnels WHERE instance_id=? AND tunnel_id<>''
		UNION ALL SELECT 1 FROM playit_saved_guest_tunnels WHERE instance_id=?)`, serverID, serverID).Scan(&linked)
	return linked, err
}

func (s *Store) ManagedPorts() (map[int64]int, error) {
	rows, err := s.DB.Query(`SELECT instance_id,local_port FROM server_playit_tunnels WHERE tunnel_id<>'' AND forwarding_paused=0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ports := make(map[int64]int)
	for rows.Next() {
		var id int64
		var port int
		if err := rows.Scan(&id, &port); err != nil {
			return nil, err
		}
		ports[id] = port
	}
	return ports, rows.Err()
}

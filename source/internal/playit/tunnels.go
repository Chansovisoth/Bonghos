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
	err = s.DB.QueryRow(`SELECT tunnel_id, public_address, local_port, external_address, external_port
		FROM server_playit_tunnels WHERE instance_id=?`, id).Scan(
		&config.TunnelID, &config.PublicAddress, &config.LocalPort, &external, &externalPort)
	if errors.Is(err, sql.ErrNoRows) {
		return config, nil
	}
	if config.ManagementMode == ManagementExternal && err == nil {
		config.TunnelID, config.PublicAddress, config.LocalPort = "", external, externalPort
	}
	return config, err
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
	rows, err := s.DB.Query(`SELECT tunnel_id FROM deleted_playit_tunnels WHERE removed_at >= datetime('now','-1 day')`)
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
	_, err := s.DB.Exec(`INSERT INTO server_playit_tunnels(instance_id,tunnel_id,public_address,local_port) VALUES(?,?,?,?)
		ON CONFLICT(instance_id) DO UPDATE SET tunnel_id=excluded.tunnel_id, public_address=excluded.public_address,
		local_port=excluded.local_port`, id, strings.TrimSpace(tunnelID), strings.TrimSpace(publicAddress), localPort)
	return err
}

// CheckLocalPort keeps two managed tunnel assignments from sharing one
// local listener, which would direct them both to whichever server runs.
func (s *Store) CheckLocalPort(serverID int64, port int) error {
	return s.CheckLocalRange(serverID, port, port)
}

func (s *Store) CheckLocalRange(serverID int64, first, last int) error {
	var used bool
	err := s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM server_playit_tunnels
		WHERE instance_id<>? AND tunnel_id<>'' AND local_port BETWEEN ? AND ?)`,
		serverID, first, last).Scan(&used)
	if err == nil && used {
		return errors.New("this local port is reserved by a managed Playit tunnel")
	}
	return err
}

func (s *Store) HasManagedTunnel(serverID int64) (bool, error) {
	var linked bool
	err := s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM server_playit_tunnels WHERE instance_id=? AND tunnel_id<>'')`, serverID).Scan(&linked)
	return linked, err
}

func (s *Store) ManagedPorts() (map[int64]int, error) {
	rows, err := s.DB.Query(`SELECT instance_id,local_port FROM server_playit_tunnels WHERE tunnel_id<>''`)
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

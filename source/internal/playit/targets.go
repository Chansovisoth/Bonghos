package playit

import (
	"errors"
)

var ErrReservedPort = errors.New("this local port is reserved by a managed Playit tunnel")

type TunnelTarget struct {
	TunnelType    TunnelType
	ServerID      int64
	TunnelID      string
	Name          string
	PublicAddress string
	Port          int
}

func (s *Store) PortTargets(agentID string) ([]TunnelTarget, error) {
	rows, err := s.DB.Query(`SELECT tunnel_id,name,public_address,local_port,tunnel_type FROM playit_port_tunnels WHERE agent_id=? ORDER BY name,tunnel_id`, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var targets []TunnelTarget
	for rows.Next() {
		var target TunnelTarget
		if err := rows.Scan(&target.TunnelID, &target.Name, &target.PublicAddress, &target.Port, &target.TunnelType); err != nil {
			return nil, err
		}
		targets = append(targets, target)
	}
	return targets, rows.Err()
}

func (s *Store) FindTarget(agentID, tunnelID string) (TunnelTarget, error) {
	var target TunnelTarget
	target.TunnelID = tunnelID
	err := s.DB.QueryRow(`SELECT COALESCE(instance_id,0),name,public_address,local_port,tunnel_type FROM (
		SELECT instance_id,'' AS name,public_address,local_port,tunnel_type FROM server_playit_tunnels WHERE tunnel_id=? AND external_selected=0
		UNION ALL SELECT NULL,name,public_address,local_port,tunnel_type FROM playit_port_tunnels WHERE agent_id=? AND tunnel_id=?)`,
		tunnelID, agentID, tunnelID).Scan(&target.ServerID, &target.Name, &target.PublicAddress, &target.Port, &target.TunnelType)
	return target, err
}

func (s *Store) CheckTargetPort(agentID, tunnelID string, serverID int64, port int, kind TunnelType) error {
	var used bool
	err := s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM server_playit_tunnels WHERE tunnel_id<>'' AND tunnel_id<>? AND (tunnel_type IN ('hytale','minecraft-bedrock'))=(? IN ('hytale','minecraft-bedrock')) AND local_port=?
		UNION ALL SELECT 1 FROM playit_saved_guest_tunnels WHERE instance_id<>? AND (tunnel_type IN ('hytale','minecraft-bedrock'))=(? IN ('hytale','minecraft-bedrock')) AND local_port=?
		UNION ALL SELECT 1 FROM playit_port_tunnels WHERE agent_id=? AND tunnel_id<>? AND (tunnel_type IN ('hytale','minecraft-bedrock'))=(? IN ('hytale','minecraft-bedrock')) AND local_port=?)`,
		tunnelID, kind, port, serverID, kind, port, agentID, tunnelID, kind, port).Scan(&used)
	if err == nil && used {
		return ErrReservedPort
	}
	return err
}

// ActiveServerRoutes lists only server-bound routes that have not been
// disabled in Playit. Explicit port targets never reserve a game listener.
func (s *Store) ActiveServerRoutes(exclude int64, first, last int, kind TunnelType) ([]TunnelTarget, error) {
	rows, err := s.DB.Query(`SELECT instance_id,tunnel_id,public_address,local_port,tunnel_type FROM server_playit_tunnels
		WHERE instance_id<>? AND tunnel_id<>'' AND forwarding_paused=0 AND (tunnel_type IN ('hytale','minecraft-bedrock'))=(? IN ('hytale','minecraft-bedrock')) AND local_port BETWEEN ? AND ?`, exclude, kind, first, last)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var targets []TunnelTarget
	for rows.Next() {
		var target TunnelTarget
		if err := rows.Scan(&target.ServerID, &target.TunnelID, &target.PublicAddress, &target.Port, &target.TunnelType); err != nil {
			return nil, err
		}
		targets = append(targets, target)
	}
	return targets, rows.Err()
}

func (s *Store) CheckForwardingRange(serverID int64, first, last int, kind TunnelType) error {
	var used bool
	err := s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM server_playit_tunnels
		WHERE instance_id<>? AND tunnel_id<>'' AND forwarding_paused=0 AND (tunnel_type IN ('hytale','minecraft-bedrock'))=(? IN ('hytale','minecraft-bedrock')) AND local_port BETWEEN ? AND ?
		UNION ALL SELECT 1 FROM playit_saved_guest_tunnels
		WHERE instance_id<>? AND forwarding_paused=0 AND (tunnel_type IN ('hytale','minecraft-bedrock'))=(? IN ('hytale','minecraft-bedrock')) AND local_port BETWEEN ? AND ?)`, serverID, kind, first, last, serverID, kind, first, last).Scan(&used)
	if err == nil && used {
		return ErrReservedPort
	}
	return err
}

func (s *Store) SetForwardingPaused(tunnelID string, paused bool) error {
	result, err := s.DB.Exec(`UPDATE server_playit_tunnels SET forwarding_paused=? WHERE tunnel_id=? AND tunnel_id<>''`, paused, tunnelID)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return errors.New("the tunnel assignment changed")
	}
	return nil
}

// SaveTarget replaces a tunnel's forwarding target without changing its
// provider allocation. A new server target is initially paused.
func (s *Store) SaveTarget(agentID string, namedID int64, target TunnelTarget) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if namedID > 0 {
		result, err := tx.Exec(`UPDATE playit_named_tunnels SET tunnel_id=?,reserved_tunnel_id=''
			WHERE agent_id=? AND id=? AND tunnel_id='' AND reserved_tunnel_id=?`, target.TunnelID, agentID, namedID, target.TunnelID)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.New("the named tunnel changed")
		}
	}
	if target.ServerID > 0 {
		var occupied bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM server_playit_tunnels WHERE instance_id=? AND
			((tunnel_id<>'' AND tunnel_id<>?) OR external_selected=1) UNION ALL
			SELECT 1 FROM playit_saved_guest_tunnels WHERE instance_id=?)`, target.ServerID, target.TunnelID, target.ServerID).Scan(&occupied); err != nil {
			return err
		}
		if occupied {
			return errors.New("the destination server already has a Playit tunnel")
		}
	}
	if _, err := tx.Exec(`UPDATE server_playit_tunnels SET tunnel_id='',public_address='',local_port=25565,forwarding_paused=0 WHERE tunnel_id=?`, target.TunnelID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM playit_port_tunnels WHERE agent_id=? AND tunnel_id=?`, agentID, target.TunnelID); err != nil {
		return err
	}
	if target.ServerID == 0 {
		if _, err := tx.Exec(`INSERT INTO playit_port_tunnels(agent_id,tunnel_id,name,public_address,local_port,tunnel_type) VALUES(?,?,?,?,?,?)`,
			agentID, target.TunnelID, target.Name, target.PublicAddress, target.Port, target.TunnelType); err != nil {
			return err
		}
	} else {
		if err := saveServerTunnel(tx, target.ServerID, target.TunnelID, target.PublicAddress, target.Port); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE server_playit_tunnels SET forwarding_paused=1 WHERE instance_id=?`, target.ServerID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CacheTargetAddress updates the existing assignment only, since a refresh can
// complete after the tunnel has been moved to a different target.
func (s *Store) CacheTargetAddress(agentID, tunnelID string, serverID int64, port int, address string) error {
	if serverID == 0 {
		_, err := s.DB.Exec(`UPDATE playit_port_tunnels SET public_address=? WHERE agent_id=? AND tunnel_id=? AND local_port=?`,
			address, agentID, tunnelID, port)
		return err
	}
	_, err := s.DB.Exec(`UPDATE server_playit_tunnels SET public_address=? WHERE instance_id=? AND tunnel_id=? AND local_port=?`,
		address, serverID, tunnelID, port)
	return err
}

func (s *Store) DeletePortTarget(agentID, tunnelID string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM playit_port_tunnels WHERE agent_id=? AND tunnel_id=?`, agentID, tunnelID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO deleted_playit_tunnels(tunnel_id,removed_at) VALUES(?,datetime('now'))
		ON CONFLICT(tunnel_id) DO UPDATE SET removed_at=excluded.removed_at`, tunnelID); err != nil {
		return err
	}
	return tx.Commit()
}

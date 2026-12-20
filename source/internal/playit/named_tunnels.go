package playit

import (
	"database/sql"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

type NamedTunnel struct {
	TunnelType    TunnelType `json:"tunnel_type"`
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	TunnelID      string     `json:"-"`
	ReservedID    string     `json:"-"`
	PublicAddress string     `json:"public_address,omitempty"`
	Reserved      bool       `json:"reserved,omitempty"`
}

func (s *Store) NamedTunnels(agentID string) ([]NamedTunnel, error) {
	rows, err := s.DB.Query(`SELECT id, name, tunnel_id, reserved_tunnel_id, tunnel_type FROM playit_named_tunnels WHERE agent_id=? ORDER BY id`, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tunnels []NamedTunnel
	for rows.Next() {
		var tunnel NamedTunnel
		if err := rows.Scan(&tunnel.ID, &tunnel.Name, &tunnel.TunnelID, &tunnel.ReservedID, &tunnel.TunnelType); err != nil {
			return nil, err
		}
		tunnel.Reserved = tunnel.ReservedID != ""
		tunnels = append(tunnels, tunnel)
	}
	return tunnels, rows.Err()
}

func (s *Store) AddNamedTunnel(agentID, name string, kind TunnelType) (NamedTunnel, error) {
	if kind == "" {
		kind = Java
	}
	if !kind.Valid() {
		return NamedTunnel{}, errors.New("unsupported Playit tunnel type")
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 || strings.ContainsFunc(name, unicode.IsControl) {
		return NamedTunnel{}, errors.New("enter a tunnel name between 1 and 100 characters")
	}
	result, err := s.DB.Exec(`INSERT OR IGNORE INTO playit_named_tunnels(agent_id,name,tunnel_type) VALUES(?,?,?)`, agentID, name, kind)
	if err != nil {
		return NamedTunnel{}, err
	}
	if count, err := result.RowsAffected(); err != nil || count == 0 {
		return NamedTunnel{}, errors.New("an unassigned tunnel already has that name")
	}
	id, err := result.LastInsertId()
	return NamedTunnel{ID: id, Name: name, TunnelType: kind}, err
}

func (s *Store) PendingNamedTunnel(agentID string, id int64) (NamedTunnel, error) {
	tunnel := NamedTunnel{ID: id}
	err := s.DB.QueryRow(`SELECT name, reserved_tunnel_id, tunnel_type FROM playit_named_tunnels WHERE agent_id=? AND id=? AND tunnel_id=''`, agentID, id).Scan(&tunnel.Name, &tunnel.ReservedID, &tunnel.TunnelType)
	return tunnel, err
}

func (s *Store) ReserveNamedTunnel(agentID string, id int64, tunnelID string) error {
	_, err := s.DB.Exec(`UPDATE playit_named_tunnels SET reserved_tunnel_id=? WHERE agent_id=? AND id=? AND tunnel_id=''`,
		tunnelID, agentID, id)
	return err
}

func (s *Store) DeletePendingNamedTunnel(agentID string, id int64) error {
	_, err := s.DB.Exec(`DELETE FROM playit_named_tunnels WHERE agent_id=? AND id=? AND tunnel_id=''`, agentID, id)
	return err
}

func (s *Store) AssignNamedTunnel(agentID string, id, serverID int64, tunnelID, publicAddress string, port int) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`UPDATE playit_named_tunnels SET tunnel_id=?, reserved_tunnel_id='' WHERE id=? AND agent_id=? AND tunnel_id=''`,
		tunnelID, id, agentID)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count == 0 {
		return sql.ErrNoRows
	}
	if err := saveServerTunnel(tx, serverID, tunnelID, publicAddress, port); err != nil {
		return err
	}
	return tx.Commit()
}

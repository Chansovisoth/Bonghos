package playit

import (
	"database/sql"
	"errors"
	"time"
)

func saveGuestProfile(tx *sql.Tx) error {
	if _, err := tx.Exec(`INSERT OR REPLACE INTO playit_saved_guest
		SELECT id,agent_secret_enc,agent_id,agent_name,tunnel_id,
			CASE WHEN management_mode='bonghos' THEN public_address ELSE '' END,local_port
		FROM playit_settings WHERE id=1`); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM playit_saved_guest_tunnels`); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO playit_saved_guest_tunnels
		SELECT instance_id,tunnel_id,public_address,local_port,forwarding_paused,tunnel_type FROM server_playit_tunnels WHERE tunnel_id<>''`)
	return err
}

func clearManagedAssignments(tx *sql.Tx) error {
	_, err := tx.Exec(`UPDATE server_playit_tunnels SET tunnel_id='',public_address='',forwarding_paused=0 WHERE tunnel_id<>''`)
	return err
}

// LogoutAccount removes the linked account credential locally and restores the
// previous guest agent and its assignments, when one exists on this host.
// The provider continues to own the account's tunnel allocations.
func (s *Store) LogoutAccount(updatedBy int64) (Config, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return Config{}, err
	}
	defer tx.Rollback()
	var linked bool
	if err := tx.QueryRow(`SELECT account_mode='account' AND COALESCE(length(agent_secret_enc),0)>0
		FROM playit_settings WHERE id=1`).Scan(&linked); err != nil {
		return Config{}, err
	}
	if !linked {
		return Config{}, errors.New("no Playit account is linked")
	}
	if err := clearManagedAssignments(tx); err != nil {
		return Config{}, err
	}
	if _, err := tx.Exec(`INSERT INTO server_playit_tunnels(instance_id,tunnel_id,public_address,local_port,forwarding_paused,tunnel_type)
		SELECT instance_id,tunnel_id,public_address,local_port,forwarding_paused,tunnel_type FROM playit_saved_guest_tunnels WHERE 1
		ON CONFLICT(instance_id) DO UPDATE SET tunnel_id=excluded.tunnel_id,public_address=excluded.public_address,
			local_port=excluded.local_port,forwarding_paused=excluded.forwarding_paused,tunnel_type=excluded.tunnel_type`); err != nil {
		return Config{}, err
	}
	if _, err := tx.Exec(`UPDATE playit_settings SET account_mode='guest',
		agent_secret_enc=(SELECT agent_secret_enc FROM playit_saved_guest),
		agent_id=COALESCE((SELECT agent_id FROM playit_saved_guest),''),
		agent_name=COALESCE((SELECT agent_name FROM playit_saved_guest),''),
		tunnel_id=COALESCE((SELECT tunnel_id FROM playit_saved_guest),''),
		public_address=CASE WHEN management_mode='external' THEN public_address
			ELSE COALESCE((SELECT public_address FROM playit_saved_guest),'') END,
		local_port=CASE WHEN management_mode='external' THEN local_port
			ELSE COALESCE((SELECT local_port FROM playit_saved_guest),25565) END,
		claim_code='',claim_started_at='',claim_instance_id=NULL,claim_account_mode='',
		updated_at=?,updated_by=? WHERE id=1`, time.Now().UTC().Format(time.RFC3339), nullableID(updatedBy)); err != nil {
		return Config{}, err
	}
	if _, err := tx.Exec(`DELETE FROM playit_saved_guest`); err != nil {
		return Config{}, err
	}
	if _, err := tx.Exec(`DELETE FROM playit_saved_guest_tunnels`); err != nil {
		return Config{}, err
	}
	if err := tx.Commit(); err != nil {
		return Config{}, err
	}
	return s.Config()
}

// Package playit implements Bonghos's optional Playit.gg integration.
// Agent settings are shared by one Bonghos installation. Each game server
// owns its tunnel and public address.
package playit

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/security"
)

const (
	AccountModeAccount = "account"
	AccountModeGuest   = "guest"

	ManagementNone     = "none"
	ManagementExternal = "external"
	ManagementBonghos  = "bonghos"
)

// Config is safe to return to the browser. Agent credentials are represented
// only by SecretConfigured and are never serialized or logged.
type Config struct {
	TunnelType       TunnelType `json:"tunnel_type,omitempty"`
	ServerID         int64      `json:"server_id,omitempty"`
	Enabled          bool       `json:"enabled"`
	AccountMode      string     `json:"account_mode"`
	GuestSaved       bool       `json:"guest_saved"`
	ManagementMode   string     `json:"management_mode"`
	External         bool       `json:"external,omitempty"`
	SecretConfigured bool       `json:"secret_configured"`
	AgentID          string     `json:"agent_id,omitempty"`
	AgentName        string     `json:"agent_name,omitempty"`
	TunnelID         string     `json:"tunnel_id,omitempty"`
	PublicAddress    string     `json:"public_address,omitempty"`
	LocalPort        int        `json:"local_port"`
	ForwardingPaused bool       `json:"forwarding_paused,omitempty"`
	ClaimServerID    int64      `json:"claim_server_id,omitempty"`
	ClaimAccountMode string     `json:"claim_account_mode,omitempty"`
	ClaimPending     bool       `json:"claim_pending"`
	ClaimURL         string     `json:"claim_url,omitempty"`
	ClaimExpiresAt   string     `json:"claim_expires_at,omitempty"`
	UpdatedAt        string     `json:"updated_at,omitempty"`
}

type storedConfig struct {
	Config
	secret         []byte
	claimCode      string
	claimStartedAt string
}

type Store struct {
	DB             *sql.DB
	SecretKey      []byte
	serverID       int64
	serverSelected bool
}

func validAccountMode(mode string) bool {
	return mode == AccountModeAccount || mode == AccountModeGuest
}

func NormalizeAgentName(agentName string) (string, error) {
	agentName = strings.TrimSpace(agentName)
	if agentName == "" || len(agentName) > 100 || strings.ContainsAny(agentName, "\r\n\t") {
		return "", errors.New("enter a valid Playit agent name")
	}
	return agentName, nil
}

func (s *Store) load(decryptSecret bool) (storedConfig, error) {
	var out storedConfig
	var enabled int
	var encrypted []byte
	err := s.DB.QueryRow(`SELECT enabled, account_mode, management_mode, agent_secret_enc,
		agent_id, agent_name, tunnel_id, public_address, local_port, claim_code, claim_started_at,
		COALESCE(claim_instance_id,0), claim_account_mode, updated_at,
		EXISTS(SELECT 1 FROM playit_saved_guest)
		FROM playit_settings WHERE id=1`).Scan(&enabled, &out.AccountMode, &out.ManagementMode,
		&encrypted, &out.AgentID, &out.AgentName, &out.TunnelID, &out.PublicAddress, &out.LocalPort,
		&out.claimCode, &out.claimStartedAt, &out.ClaimServerID, &out.ClaimAccountMode, &out.UpdatedAt, &out.GuestSaved)
	if err != nil {
		return storedConfig{}, err
	}
	out.Enabled = enabled != 0
	out.SecretConfigured = len(encrypted) > 0
	if decryptSecret && len(encrypted) > 0 {
		plain, err := security.Decrypt(s.SecretKey, encrypted)
		if err != nil {
			return storedConfig{}, fmt.Errorf("decrypting Playit agent secret: %w", err)
		}
		out.secret = plain
	}
	if out.claimCode != "" {
		started, err := time.Parse(time.RFC3339, out.claimStartedAt)
		out.ClaimPending = err == nil && time.Since(started) < 20*time.Minute
		if out.ClaimPending {
			out.ClaimURL = "https://playit.gg/claim/" + out.claimCode
			out.ClaimExpiresAt = started.Add(20 * time.Minute).UTC().Format(time.RFC3339)
		}
	}
	return out, nil
}

func (s *Store) Config() (Config, error) {
	stored, err := s.load(false)
	if err != nil {
		return Config{}, err
	}
	return s.serverConfig(stored.Config)
}

// SetPreference records explicit intent without provisioning credentials or
// contacting Playit. Disabling preserves credentials so a temporary opt-out
// does not destroy the user's public address.
func (s *Store) SetPreference(enabled bool, accountMode, managementMode string, updatedBy int64) (Config, error) {
	accountMode = strings.ToLower(strings.TrimSpace(accountMode))
	managementMode = strings.ToLower(strings.TrimSpace(managementMode))
	if !validAccountMode(accountMode) {
		return Config{}, errors.New("Playit account mode must be account or guest")
	}
	if managementMode != ManagementNone && managementMode != ManagementExternal && managementMode != ManagementBonghos {
		return Config{}, errors.New("invalid Playit management mode")
	}
	if enabled && managementMode == ManagementNone {
		return Config{}, errors.New("choose Bonghos-managed or external Playit")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.DB.Exec(`UPDATE playit_settings SET enabled=?,
		account_mode=CASE WHEN COALESCE(length(agent_secret_enc),0)=0 THEN ? ELSE account_mode END, management_mode=?,
		public_address=CASE WHEN management_mode<>? AND ?='bonghos' THEN '' ELSE public_address END,
		claim_code=CASE WHEN ?=0 THEN '' ELSE claim_code END,
		claim_started_at=CASE WHEN ?=0 THEN '' ELSE claim_started_at END,
		claim_instance_id=CASE WHEN ?=0 THEN NULL ELSE claim_instance_id END,
		claim_account_mode=CASE WHEN ?=0 THEN '' ELSE claim_account_mode END,
		updated_at=?, updated_by=? WHERE id=1`, boolInt(enabled), accountMode, managementMode,
		managementMode, managementMode, boolInt(enabled), boolInt(enabled), boolInt(enabled), boolInt(enabled), now, nullableID(updatedBy))
	if err != nil {
		return Config{}, err
	}
	return s.Config()
}

func (s *Store) BeginClaim(accountMode, code string, updatedBy int64) (Config, error) {
	accountMode = strings.ToLower(strings.TrimSpace(accountMode))
	code = strings.ToLower(strings.TrimSpace(code))
	if !validAccountMode(accountMode) {
		return Config{}, errors.New("Playit account mode must be account or guest")
	}
	if len(code) != 10 {
		return Config{}, errors.New("invalid Playit claim code")
	}
	id, err := s.server()
	if err != nil {
		return Config{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = s.DB.Exec(`UPDATE playit_settings SET claim_account_mode=?,
		claim_code=?, claim_started_at=?, claim_instance_id=?, updated_at=?, updated_by=? WHERE id=1`, accountMode,
		code, now, nullableID(id), now, nullableID(updatedBy))
	if err != nil {
		return Config{}, err
	}
	return s.Config()
}

func (s *Store) Claim() (code, accountMode string, serverID int64, err error) {
	stored, err := s.load(false)
	if err != nil {
		return "", "", 0, err
	}
	if !stored.ClaimPending || stored.claimCode == "" {
		if stored.claimCode != "" {
			return "", "", 0, errors.New("the Playit claim expired after 20 minutes; start setup again and approve the new link promptly")
		}
		return "", "", 0, errors.New("no active Playit claim")
	}
	return stored.claimCode, stored.ClaimAccountMode, stored.ClaimServerID, nil
}

func (s *Store) CancelClaim() error {
	_, err := s.DB.Exec(`UPDATE playit_settings SET claim_code='', claim_started_at='', claim_instance_id=NULL,
		claim_account_mode='', updated_at=? WHERE id=1`,
		time.Now().UTC().Format(time.RFC3339))
	return err
}

func (s *Store) CompleteClaim(secret string, updatedBy int64) (Config, error) {
	return s.CompleteVerifiedClaim(secret, "", updatedBy)
}

func (s *Store) CompleteVerifiedClaim(secret, agentID string, updatedBy int64) (Config, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" || len(secret) > 4096 {
		return Config{}, errors.New("Playit returned an invalid agent secret")
	}
	encrypted, err := security.Encrypt(s.SecretKey, []byte(secret))
	if err != nil {
		return Config{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.DB.Begin()
	if err != nil {
		return Config{}, err
	}
	defer tx.Rollback()
	var activeMode, pendingMode, activeAgentID string
	var linked bool
	if err := tx.QueryRow(`SELECT account_mode, claim_account_mode, agent_id, COALESCE(length(agent_secret_enc),0)>0
		FROM playit_settings WHERE id=1`).Scan(&activeMode, &pendingMode, &activeAgentID, &linked); err != nil {
		return Config{}, err
	}
	sameAgent := linked && agentID != "" && activeAgentID == agentID && activeMode == pendingMode
	if linked && activeMode == AccountModeGuest && pendingMode == AccountModeAccount {
		if err := saveGuestProfile(tx); err != nil {
			return Config{}, err
		}
	}
	if !sameAgent {
		if err := clearManagedAssignments(tx); err != nil {
			return Config{}, err
		}
	}
	if _, err := tx.Exec(`UPDATE playit_settings SET management_mode='bonghos',
		account_mode=COALESCE(NULLIF(claim_account_mode,''),account_mode),
		agent_secret_enc=?, agent_id=?, agent_name=CASE WHEN ? THEN agent_name ELSE '' END,
		tunnel_id=CASE WHEN ? THEN tunnel_id ELSE '' END, public_address=CASE WHEN ? THEN public_address ELSE '' END,
		local_port=CASE WHEN ? THEN local_port ELSE 25565 END,
		claim_code='', claim_started_at='', claim_instance_id=NULL, claim_account_mode='', updated_at=?, updated_by=? WHERE id=1`,
		encrypted, agentID, sameAgent, sameAgent, sameAgent, sameAgent, now, nullableID(updatedBy)); err != nil {
		return Config{}, err
	}
	if err := tx.Commit(); err != nil {
		return Config{}, err
	}
	return s.Config()
}

func (s *Store) Secret() (string, error) {
	stored, err := s.load(true)
	if err != nil {
		return "", err
	}
	if len(stored.secret) == 0 {
		return "", errors.New("Playit agent is not linked")
	}
	return string(stored.secret), nil
}

func (s *Store) SaveAgent(agentID string) error {
	agentID = strings.TrimSpace(agentID)
	_, err := s.DB.Exec(`UPDATE playit_settings SET agent_id=?, updated_at=? WHERE id=1`,
		agentID, time.Now().UTC().Format(time.RFC3339))
	return err
}

// SaveAgentName records a name only after Playit has accepted the remote
// rename. The agent run-data API does not return the current agent name, so
// Bonghos cannot discover names that were assigned outside Bonghos.
func (s *Store) SaveAgentName(agentName string) error {
	agentName, err := NormalizeAgentName(agentName)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`UPDATE playit_settings SET agent_name=?, updated_at=? WHERE id=1`,
		agentName, time.Now().UTC().Format(time.RFC3339))
	return err
}

func (s *Store) SaveTunnel(tunnelID, publicAddress string, localPort int) error {
	if localPort < 1 || localPort > 65535 {
		return errors.New("Local port must be between 1 and 65535")
	}
	id, err := s.server()
	if err != nil {
		return err
	}
	if id > 0 {
		return s.saveServerTunnel(id, tunnelID, publicAddress, localPort)
	}
	_, err = s.DB.Exec(`UPDATE playit_settings SET tunnel_id=?, public_address=?, local_port=?, updated_at=? WHERE id=1`,
		strings.TrimSpace(tunnelID), strings.TrimSpace(publicAddress), localPort,
		time.Now().UTC().Format(time.RFC3339))
	return err
}

// ClearTunnel forgets only Bonghos's association with a Playit tunnel. Callers
// must first delete the remote tunnel, or establish that it no longer exists.
func (s *Store) ClearTunnel() error {
	id, err := s.server()
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM deleted_playit_tunnels WHERE removed_at < datetime('now','-1 day')`); err != nil {
		return err
	}
	selectTunnel := `SELECT tunnel_id FROM server_playit_tunnels WHERE instance_id=?`
	clearTunnel := `UPDATE server_playit_tunnels SET tunnel_id='',public_address='',forwarding_paused=0 WHERE instance_id=?`
	if id == 0 {
		selectTunnel = `SELECT tunnel_id FROM playit_settings WHERE id=?`
		clearTunnel = `UPDATE playit_settings SET tunnel_id='',public_address='' WHERE id=?`
		id = 1
	}
	var tunnelID string
	if err := tx.QueryRow(selectTunnel, id).Scan(&tunnelID); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if tunnelID != "" {
		if _, err := tx.Exec(`INSERT INTO deleted_playit_tunnels(tunnel_id,removed_at) VALUES(?,datetime('now'))
            ON CONFLICT(tunnel_id) DO UPDATE SET removed_at=excluded.removed_at`, tunnelID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(clearTunnel, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SaveExternalAddress(publicAddress string, localPort int, updatedBy int64) (Config, error) {
	return s.SaveExternalConfig(true, publicAddress, localPort, updatedBy)
}

// SaveExternalConfig updates an externally managed connection without
// conflating configuration with whether Bonghos should advertise it as active.
func (s *Store) SaveExternalConfig(enabled bool, publicAddress string, localPort int, updatedBy int64) (Config, error) {
	publicAddress = strings.TrimSpace(publicAddress)
	if err := validateExternalConfig(publicAddress, localPort); err != nil {
		return Config{}, err
	}
	id, err := s.server()
	if err != nil {
		return Config{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.DB.Begin()
	if err != nil {
		return Config{}, err
	}
	defer tx.Rollback()
	if id > 0 {
		if _, err := tx.Exec(`INSERT INTO server_playit_tunnels(instance_id,external_address,external_port,external_selected) VALUES(?,?,?,1)
			ON CONFLICT(instance_id) DO UPDATE SET external_address=excluded.external_address,external_port=excluded.external_port,external_selected=1`,
			id, publicAddress, localPort); err != nil {
			return Config{}, err
		}
		if _, err := tx.Exec(`UPDATE playit_settings SET enabled=?, management_mode='external',
		    claim_code='', claim_started_at='', claim_instance_id=NULL, claim_account_mode='', updated_at=?, updated_by=? WHERE id=1`,
			boolInt(enabled), now, nullableID(updatedBy)); err != nil {
			return Config{}, err
		}
	} else if _, err := tx.Exec(`UPDATE playit_settings SET enabled=?, management_mode='external',
		public_address=?, local_port=?, claim_code='', claim_started_at='', claim_instance_id=NULL, claim_account_mode='', updated_at=?, updated_by=? WHERE id=1`,
		boolInt(enabled), publicAddress, localPort, now, nullableID(updatedBy)); err != nil {
		return Config{}, err
	}
	if err := tx.Commit(); err != nil {
		return Config{}, err
	}
	return s.Config()
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func nullableID(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

package auth

import (
	"database/sql"
	"errors"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

// Recheck inside the write transaction. A CLI reset may have revoked this
// request's cookie after the HTTP middleware accepted it.
func requireLiveSession(tx *sql.Tx, id int64, token string) error {
	var ok int
	err := tx.QueryRow(`SELECT 1 FROM sessions WHERE id=? AND user_id=? AND revoked=0 AND expires_at>?`, HashToken(token), id, now()).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidCredentials
	}
	return err
}

// PendingOwner keeps only a salted hash between browser setup steps.
type PendingOwner struct{ name, hash string }

func PrepareOwner(name, password string) (*PendingOwner, error) {
	if err := ValidateUsername(name); err != nil {
		return nil, err
	}
	if err := ValidatePassword(password); err != nil {
		return nil, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}
	return &PendingOwner{name: name, hash: hash}, nil
}

// CreateOwner commits the initial authenticator step and checks for concurrent
// setup (including the other setup interface) before committing the new user.
func (s *Store) CreateOwner(owner *PendingOwner, secret, code string) (*User, []string, error) {
	key, err := totpEncoding.DecodeString(secret)
	if owner == nil || owner.hash == "" || err != nil || len(key) != 20 {
		return nil, nil, errors.New("restart account setup")
	}
	step := matchingStep(secret, code, time.Now())
	if step < 0 {
		return nil, nil, errors.New("check the six-digit code in your authenticator")
	}
	return s.insertUser(owner.name, owner.hash, secret, authorization.RoleOwner, func(tx *sql.Tx, id int64) error {
		var other bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE role='owner' AND disabled=0 AND id<>?)", id).Scan(&other); err != nil {
			return err
		}
		if other {
			return errors.New("an Owner already exists")
		}
		_, err := tx.Exec("UPDATE users SET last_totp_step=? WHERE id=?", step, id)
		return err
	})
}

// ResetCredentials is local administration only. No old factor is invalidated
// until the operator proves possession of the replacement authenticator.
func (s *Store) ResetCredentials(user *User, password, secret, code string) ([]string, error) {
	if err := ValidatePassword(password); err != nil {
		return nil, err
	}
	key, err := totpEncoding.DecodeString(secret)
	if err != nil || len(key) != 20 {
		return nil, errors.New("invalid replacement authenticator")
	}
	step := matchingStep(secret, code, time.Now())
	if step < 0 {
		return nil, ErrInvalidCredentials
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}
	enc, err := security.Encrypt(s.SecretKey, []byte(secret))
	if err != nil {
		return nil, err
	}
	codes, err := GenerateRecoveryCodes(8)
	if err != nil {
		return nil, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE users SET password_hash=?,totp_secret_enc=?,last_totp_step=?,updated_at=?,
 credential_revision=credential_revision+1 WHERE id=? AND username=? AND credential_revision=?`,
		hash, enc, step, now(), user.ID, user.Username, user.credentialRevision)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return nil, errors.New("account changed, restart recovery")
	}
	if err = s.replaceRecoveryCodes(tx, user.ID, codes); err != nil {
		return nil, err
	}
	for _, query := range []string{
		"DELETE FROM passkeys WHERE user_id=?",
		"UPDATE sessions SET revoked=1 WHERE user_id=?",
		"UPDATE invitations SET revoked=1,enrollment_hash=NULL,enrollment_expires=NULL WHERE created_by=? AND used_at IS NULL",
	} {
		if _, err = tx.Exec(query, user.ID); err != nil {
			return nil, err
		}
	}
	if _, err = tx.Exec(`INSERT INTO audit_log(occurred_at,username,action,target,remote_addr)
 VALUES(?,'local CLI','account_credentials_reset',?,'local')`, now(), user.Username); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return codes, nil
}

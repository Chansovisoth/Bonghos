package auth

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

var (
	ErrGrantDenied        = errors.New("cannot grant permissions outside your current role")
	ErrInvalidCredentials = errors.New("the username, password, or authentication code is incorrect")
	ErrRateLimited        = errors.New("too many attempts; try again shortly")
	ErrLastOwner          = errors.New("the final Owner cannot be deleted, demoted or disabled")
	ErrUsernameTaken      = errors.New("username is not available")
)

type User struct {
	// Captured during authentication. A reset invalidates even an in-flight login.
	credentialRevision int64
	ID                 int64
	Username           string
	Role               authorization.Role
	Disabled           bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type Store struct {
	Idle time.Duration
	// CanDelegate checks customized permissions in the same transaction as the grant.
	CanDelegate func(*sql.Tx, authorization.Role, authorization.Role) bool
	// CanManageUsers checks the actor role still holds users.manage
	// (and web mode still allows it) in the mutation transaction.
	CanManageUsers func(*sql.Tx, authorization.Role) bool
	DB             *sql.DB
	SecretKey      []byte
	Sessions       time.Duration
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func NormalizeUsername(u string) string { return strings.ToLower(strings.TrimSpace(u)) }

func ValidateUsername(u string) error {
	u = strings.TrimSpace(u)
	if len(u) < 3 || len(u) > 32 {
		return errors.New("username must be 3-32 characters")
	}
	for _, r := range u {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.') {
			return errors.New("username may contain letters, numbers, '_', '-', '.'")
		}
	}
	return nil
}

func ValidatePassword(p string) error {
	if len(p) < 10 {
		return errors.New("password must be at least 10 characters")
	}
	if len(p) > 256 {
		return errors.New("password too long")
	}
	return nil
}

// CreateUser creates an account with an encrypted TOTP secret and hashed
// recovery codes, returning the user and plaintext recovery codes.
func (s *Store) CreateUser(username, password, totpSecret string, role authorization.Role) (*User, []string, error) {
	return s.createUser(username, password, totpSecret, role, nil)
}

func (s *Store) createUser(username, password, totpSecret string, role authorization.Role, beforeCommit func(*sql.Tx, int64) error) (*User, []string, error) {
	if err := ValidateUsername(username); err != nil {
		return nil, nil, err
	}
	if err := ValidatePassword(password); err != nil {
		return nil, nil, err
	}
	if !authorization.ValidRole(role) {
		return nil, nil, errors.New("invalid role")
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, nil, err
	}
	return s.insertUser(username, hash, totpSecret, role, beforeCommit)
}

func (s *Store) insertUser(username, hash, totpSecret string, role authorization.Role, beforeCommit func(*sql.Tx, int64) error) (*User, []string, error) {
	enc, err := security.Encrypt(s.SecretKey, []byte(totpSecret))
	if err != nil {
		return nil, nil, err
	}
	codes, err := GenerateRecoveryCodes(8)
	if err != nil {
		return nil, nil, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO users (username, password_hash, totp_secret_enc, role, created_at, updated_at)
		VALUES (?,?,?,?,?,?)`, username, hash, enc, string(role), now(), now())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, nil, ErrUsernameTaken
		}
		return nil, nil, err
	}
	id, _ := res.LastInsertId()
	for _, c := range codes {
		if _, err := tx.Exec(`INSERT INTO recovery_codes (user_id, code_hash) VALUES (?,?)`,
			id, s.recoveryDigest(c)); err != nil {
			return nil, nil, err
		}
	}
	if beforeCommit != nil {
		if err := beforeCommit(tx, id); err != nil {
			return nil, nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	return &User{ID: id, Username: username, Role: role}, codes, nil
}

func scanUser(row *sql.Row) (*User, string, []byte, error) {
	var u User
	var role, hash, created, updated string
	var enc []byte
	var disabled int
	err := row.Scan(&u.ID, &u.Username, &hash, &enc, &role, &disabled, &created, &updated, &u.credentialRevision)
	if err != nil {
		return nil, "", nil, err
	}
	u.Role = authorization.Role(role)
	u.Disabled = disabled != 0
	u.CreatedAt, _ = time.Parse(time.RFC3339, created)
	u.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
	return &u, hash, enc, nil
}

const userCols = `id, username, password_hash, totp_secret_enc, role, disabled, created_at, updated_at,credential_revision`

func (s *Store) UserByID(id int64) (*User, error) {
	u, _, _, err := scanUser(s.DB.QueryRow(`SELECT `+userCols+` FROM users WHERE id = ?`, id))
	return u, err
}

func (s *Store) UserByName(username string) (*User, error) {
	u, _, _, err := scanUser(s.DB.QueryRow(`SELECT `+userCols+` FROM users WHERE username = ?`, username))
	return u, err
}

func (s *Store) ListUsers() ([]User, error) {
	rows, err := s.DB.Query(`SELECT id, username, role, disabled, created_at FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		var role, created string
		var disabled int
		if err := rows.Scan(&u.ID, &u.Username, &role, &disabled, &created); err != nil {
			return nil, err
		}
		u.Role = authorization.Role(role)
		u.Disabled = disabled != 0
		u.CreatedAt, _ = time.Parse(time.RFC3339, created)
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) countActiveOwners() (int, error) {
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE role='owner' AND disabled=0`).Scan(&n)
	return n, err
}

// guardLastOwner is called in the same immediate transaction as the change.
func guardLastOwner(tx *sql.Tx, targetID int64) error {
	var last bool
	if err := tx.QueryRow(`SELECT role='owner' AND disabled=0 AND NOT EXISTS
   (SELECT 1 FROM users WHERE id<>? AND role='owner' AND disabled=0)
   FROM users WHERE id=?`, targetID, targetID).Scan(&last); err != nil {
		return err
	}
	if last {
		return ErrLastOwner
	}
	return nil
}

// ActorSession identifies the acting session for in-transaction
// revalidation. Key is the hashed session id. A zero value means
// local maintenance with no session to recheck.
type ActorSession struct {
	Key string
}

// checkActorSession revalidates the acting session and users.manage
// inside the mutation transaction: middleware snapshots go stale
// while a request body is still arriving, so a revoked session or
// a removed permission must stop the write.
func (s *Store) checkActorSession(tx *sql.Tx, actorID int64, actor authorization.Role, session ActorSession) error {
	if session.Key != "" {
		// Idle cutoff computed here, inside the transaction, so a
		// mutation that waited for the SQLite connection cannot
		// cross the actor's idle expiry and still pass.
		at := time.Now().UTC()
		cutoff := ""
		if s.Idle > 0 {
			cutoff = at.Add(-s.Idle).Format(time.RFC3339)
		}
		var one int
		err := tx.QueryRow(`SELECT 1 FROM sessions s JOIN users u ON s.user_id=u.id
			WHERE s.id=? AND u.id=? AND u.disabled=0 AND s.revoked=0 AND s.expires_at>? AND s.last_seen_at>?`,
			session.Key, actorID, at.Format(time.RFC3339), cutoff).Scan(&one)
		if err != nil {
			return ErrInvalidCredentials
		}
	}
	if s.CanManageUsers != nil && !s.CanManageUsers(tx, actor) {
		return ErrGrantDenied
	}
	return nil
}

func (s *Store) authorizeGrant(tx *sql.Tx, actorID, targetID int64, role authorization.Role) error {
	return s.authorizeGrantSession(tx, actorID, ActorSession{}, targetID, role)
}

func (s *Store) authorizeGrantSession(tx *sql.Tx, actorID int64, session ActorSession, targetID int64, role authorization.Role) error {
	var actor, current authorization.Role
	if err := tx.QueryRow("SELECT role FROM users WHERE id=? AND disabled=0", actorID).Scan(&actor); err != nil {
		return ErrGrantDenied
	}
	if err := s.checkActorSession(tx, actorID, actor, session); err != nil {
		return err
	}
	if targetID != 0 {
		if err := tx.QueryRow("SELECT role FROM users WHERE id=?", targetID).Scan(&current); err != nil {
			return ErrGrantDenied
		}
		if role == "" {
			role = current
		}
		if !authorization.CanManageUser(actor, actorID, current, targetID, &role) {
			return ErrGrantDenied
		}
	} else if !authorization.CanInviteRole(actor, role) {
		return ErrGrantDenied
	}
	if actor != authorization.RoleOwner && (s.CanDelegate == nil || !s.CanDelegate(tx, actor, role)) {
		return ErrGrantDenied
	}
	return nil
}

// authorizeManage rechecks, inside the write transaction, that the
// actor still exists, is enabled, and may manage the target's
// current role. Handler-side snapshots go stale: a target promoted
// mid-flight must not be disabled, deleted or session-revoked by a
// lower-role actor. Unlike authorizeGrant this is not a grant, so
// no delegation check applies. Self-management is allowed only
// where allowSelf says so (session revoke).
func (s *Store) authorizeManage(tx *sql.Tx, actorID, targetID int64, allowSelf bool) error {
	return s.authorizeManageSession(tx, actorID, ActorSession{}, targetID, allowSelf)
}

func (s *Store) authorizeManageSession(tx *sql.Tx, actorID int64, session ActorSession, targetID int64, allowSelf bool) error {
	var actor, current authorization.Role
	if err := tx.QueryRow("SELECT role FROM users WHERE id=? AND disabled=0", actorID).Scan(&actor); err != nil {
		return ErrGrantDenied
	}
	if err := s.checkActorSession(tx, actorID, actor, session); err != nil {
		return err
	}
	if err := tx.QueryRow("SELECT role FROM users WHERE id=?", targetID).Scan(&current); err != nil {
		return ErrGrantDenied
	}
	if actorID == targetID {
		if allowSelf {
			return nil
		}
		return ErrGrantDenied
	}
	if !authorization.CanManageUser(actor, actorID, current, targetID, nil) {
		return ErrGrantDenied
	}
	return nil
}

func (s *Store) SetRole(targetID int64, role authorization.Role) error {
	return s.SetRoleBy(0, targetID, role)
}

// SetRoleBy rechecks a delegated change. Actor zero is reserved for local maintenance.
func (s *Store) SetRoleBy(actorID, targetID int64, role authorization.Role) error {
	return s.SetRoleBySession(actorID, ActorSession{}, targetID, role)
}

func (s *Store) SetRoleBySession(actorID int64, session ActorSession, targetID int64, role authorization.Role) error {
	if !authorization.ValidRole(role) {
		return errors.New("invalid role")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if actorID != 0 {
		if err := s.authorizeGrantSession(tx, actorID, session, targetID, role); err != nil {
			return err
		}
	}
	if role != authorization.RoleOwner {
		if err := guardLastOwner(tx, targetID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE users SET role=?, updated_at=? WHERE id=?`, string(role), now(), targetID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetDisabled(targetID int64, disabled bool) error {
	return s.SetDisabledBy(0, targetID, disabled)
}
func (s *Store) SetDisabledBy(actorID, targetID int64, disabled bool) error {
	return s.SetDisabledBySession(actorID, ActorSession{}, targetID, disabled)
}

func (s *Store) SetDisabledBySession(actorID int64, session ActorSession, targetID int64, disabled bool) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if actorID != 0 {
		// Both directions: enabling is a grant, disabling a
		// promoted target is exactly the stale-snapshot race.
		if disabled {
			if err := s.authorizeManageSession(tx, actorID, session, targetID, false); err != nil {
				return err
			}
		} else if err := s.authorizeGrantSession(tx, actorID, session, targetID, ""); err != nil {
			return err
		}
	}
	if disabled {
		if err := guardLastOwner(tx, targetID); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE sessions SET revoked=1 WHERE user_id=?`, targetID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE users SET disabled=?, updated_at=? WHERE id=?`,
		boolInt(disabled), now(), targetID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteUser(targetID int64) error {
	return s.DeleteUserBy(0, targetID)
}

// DeleteUserBy rechecks the actor against the target's current role
// inside the delete transaction. Actor zero is local maintenance.
func (s *Store) DeleteUserBy(actorID, targetID int64) error {
	return s.DeleteUserBySession(actorID, ActorSession{}, targetID)
}

func (s *Store) DeleteUserBySession(actorID int64, session ActorSession, targetID int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if actorID != 0 {
		if err := s.authorizeManageSession(tx, actorID, session, targetID, false); err != nil {
			return err
		}
	}
	if err := guardLastOwner(tx, targetID); err != nil {
		return err
	}
	// Retire invitations involving this user and keep records for completed
	// work, with the creator references cleared.
	for _, query := range []string{
		`DELETE FROM invitations WHERE created_by=?`,
		`UPDATE invitations SET used_by=NULL, revoked=1 WHERE used_by=?`,
		`UPDATE operations SET created_by=NULL WHERE created_by=?`,
		`UPDATE backups SET triggered_by=NULL WHERE triggered_by=?`,
	} {
		if _, err := tx.Exec(query, targetID); err != nil {
			return err
		}
	}
	// A schedule cannot run under a deleted creator's permissions. A user
	// with schedule permissions can take ownership by editing it.
	if _, err := tx.Exec(`UPDATE schedules SET created_by=NULL, enabled=0, next_run_at=NULL, updated_at=?
		WHERE created_by=?`, now(), targetID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM users WHERE id=?`, targetID); err != nil {
		return err
	}
	return tx.Commit()
}

// ----- rate limiting ---------------------------------------------------------

const (
	rateWindow   = 10 * time.Minute
	rateMaxFails = 8
)

// Reservations count as failures until both factors succeed. Admission
// and recording happen in a single SQLite transaction.
func (s *Store) reserveLogin(user, ip string) ([2]int64, error) {
	var ids [2]int64
	tx, err := s.DB.Begin()
	if err != nil {
		return ids, err
	}
	defer tx.Rollback()
	at := time.Now().UTC()
	since := at.Add(-rateWindow).Format(time.RFC3339)
	for i, key := range []string{"u:" + user, "ip:" + ip} {
		var n int
		if err = tx.QueryRow("SELECT COUNT(*) FROM login_attempts WHERE identifier=? AND success=0 AND attempted_at>?", key, since).Scan(&n); err != nil {
			return ids, err
		}
		if n >= rateMaxFails {
			return ids, ErrRateLimited
		}
		res, err := tx.Exec("INSERT INTO login_attempts(identifier,attempted_at,success) VALUES(?,?,0)", key, at.Format(time.RFC3339))
		if err != nil {
			return ids, err
		}
		ids[i], err = res.LastInsertId()
		if err != nil {
			return ids, err
		}
	}
	if _, err = tx.Exec("DELETE FROM login_attempts WHERE attempted_at<?", at.Add(-24*time.Hour).Format(time.RFC3339)); err != nil {
		return ids, err
	}
	return ids, tx.Commit()
}

// Bound password work including unknown accounts and invitation activation.
var passwordSlots = make(chan struct{}, 2)

func acquireSlot() bool {
	select {
	case passwordSlots <- struct{}{}:
		return true
	default:
		return false
	}
}
func releaseSlot() { <-passwordSlots }

// ----- login -----------------------------------------------------------------

// Login performs the complete two-step verification in one backend call:
// username + password + TOTP (or recovery code). Work is equalized whether or
// not the account exists, and one generic error is returned for any failure.
func (s *Store) Login(username, password, code, remoteAddr string) (*User, error) {
	norm := NormalizeUsername(username)
	if !acquireSlot() {
		return nil, ErrRateLimited
	}
	defer releaseSlot()
	ids, err := s.reserveLogin(norm, remoteAddr)
	if err != nil {
		return nil, ErrRateLimited
	}

	row := s.DB.QueryRow(`SELECT `+userCols+` FROM users WHERE username = ?`, username)
	u, hash, enc, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		// equalize work for nonexistent accounts
		DummyVerify(password)
		DummyTOTPWork(code)
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	passOK := VerifyPassword(password, hash)

	secret, decErr := security.Decrypt(s.SecretKey, enc)
	step := int64(-1)
	if decErr == nil {
		step = matchingStep(string(secret), code, time.Now())
	} else {
		DummyTOTPWork(code)
	}
	if !passOK || u.Disabled || decErr != nil {
		return nil, ErrInvalidCredentials
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var current authorization.Role
	if err = tx.QueryRow("SELECT role FROM users WHERE id=? AND disabled=0 AND password_hash=? AND totp_secret_enc=?", u.ID, hash, enc).Scan(&current); err != nil {
		return nil, ErrInvalidCredentials
	}
	u.Role = current
	var res sql.Result
	if step >= 0 {
		res, err = tx.Exec("UPDATE users SET last_totp_step=? WHERE id=? AND last_totp_step<?", step, u.ID, step)
	} else {
		code = strings.ToLower(strings.TrimSpace(code))
		digest := s.recoveryDigest(code)
		// Existing installations keep their old codes until rotation.
		if len(code) == 11 {
			digest = HashToken(code)
		}
		res, err = tx.Exec("UPDATE recovery_codes SET used_at=? WHERE user_id=? AND code_hash=? AND used_at IS NULL", now(), u.ID, digest)
	}
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return nil, ErrInvalidCredentials
	}
	if _, err = tx.Exec("UPDATE login_attempts SET success=1 WHERE id IN (?,?)", ids[0], ids[1]); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return u, nil
}

// TOTPSecretFor decrypts a user's TOTP secret (setup/QR display during
// activation only; never exposed after enrollment completes).
func (s *Store) TOTPSecretFor(userID int64) (string, error) {
	var enc []byte
	if err := s.DB.QueryRow(`SELECT totp_secret_enc FROM users WHERE id=?`, userID).Scan(&enc); err != nil {
		return "", err
	}
	pt, err := security.Decrypt(s.SecretKey, enc)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

// ----- sessions --------------------------------------------------------------

type Session struct {
	Token     string // plaintext, only at creation
	UserID    int64
	ExpiresAt time.Time
}

func (s *Store) CreateSession(user *User, remoteAddr, userAgent string) (*Session, error) {
	tok, hash, err := NewToken()
	if err != nil {
		return nil, err
	}
	exp := time.Now().UTC().Add(s.Sessions)
	res, err := s.DB.Exec(`INSERT INTO sessions (id, user_id, created_at, expires_at, last_seen_at, remote_addr, user_agent)
 SELECT ?,id,?,?,?,?,? FROM users WHERE id=? AND disabled=0 AND credential_revision=?`, hash, now(), exp.Format(time.RFC3339), now(), remoteAddr, userAgent, user.ID, user.credentialRevision)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return nil, ErrInvalidCredentials
	}
	return &Session{Token: tok, UserID: user.ID, ExpiresAt: exp}, nil
}

func (s *Store) idleExpired(lastSeen string) bool {
	if s.Idle <= 0 {
		return false
	}
	last, err := time.Parse(time.RFC3339, lastSeen)
	return err != nil || time.Since(last) >= s.Idle
}

// ValidateSession resolves a cookie token to an active, non-disabled user.
func (s *Store) ValidateSession(token string) (*User, error) {
	if token == "" {
		return nil, ErrInvalidCredentials
	}
	hash := HashToken(token)
	var userID int64
	var expires, lastSeen string
	var revoked int
	err := s.DB.QueryRow(`SELECT user_id, expires_at,last_seen_at, revoked FROM sessions WHERE id=?`, hash).
		Scan(&userID, &expires, &lastSeen, &revoked)
	if err != nil {
		return nil, ErrInvalidCredentials
	}
	exp, _ := time.Parse(time.RFC3339, expires)
	if revoked != 0 || !time.Now().Before(exp) || s.idleExpired(lastSeen) {
		return nil, ErrInvalidCredentials
	}
	u, err := s.UserByID(userID)
	if err != nil || u.Disabled {
		return nil, ErrInvalidCredentials
	}
	// Throttle the activity write: every authenticated request used to
	// UPDATE the session row, serializing on the single SQLite
	// connection. Refreshing at most once a minute (and always well
	// inside the idle window) keeps idle expiry accurate enough.
	if lastSeenRefreshDue(lastSeen, s.Idle, time.Now()) {
		s.DB.Exec(`UPDATE sessions SET last_seen_at=? WHERE id=? AND last_seen_at=?`, now(), hash, lastSeen)
	}
	return u, nil
}

// lastSeenRefreshDue reports whether the stored activity timestamp is
// old enough to rewrite. The interval is a minute, shortened to a
// quarter of the idle window when that is smaller so a short idle
// timeout can never expire a session that is actively in use.
func lastSeenRefreshDue(lastSeen string, idle time.Duration, at time.Time) bool {
	interval := time.Minute
	if idle > 0 && idle/4 < interval {
		interval = idle / 4
	}
	last, err := time.Parse(time.RFC3339, lastSeen)
	if err != nil {
		return true
	}
	return at.Sub(last) >= interval
}

// SessionRole checks a live connection's session without writing an activity
// timestamp for every message delivered by a game server.
func (s *Store) SessionRole(token string, userID int64) (authorization.Role, error) {
	var role authorization.Role
	var expires, lastSeen string
	err := s.DB.QueryRow(`SELECT u.role,s.expires_at,s.last_seen_at FROM sessions s JOIN users u ON u.id=s.user_id
		WHERE s.id=? AND s.user_id=? AND s.revoked=0 AND u.disabled=0`,
		HashToken(token), userID).Scan(&role, &expires, &lastSeen)
	if err != nil {
		return "", ErrInvalidCredentials
	}
	expiry, err := time.Parse(time.RFC3339, expires)
	if err != nil || !time.Now().Before(expiry) || s.idleExpired(lastSeen) || !authorization.ValidRole(role) {
		return "", ErrInvalidCredentials
	}
	return role, nil
}

func (s *Store) RevokeSession(token string) error {
	_, err := s.DB.Exec(`UPDATE sessions SET revoked=1 WHERE id=?`, HashToken(token))
	return err
}

func (s *Store) RevokeAllSessions(userID int64) error {
	return s.RevokeAllSessionsBy(0, userID)
}

// RevokeAllSessionsBy rechecks the actor against the target's
// current role inside the write transaction. Actor zero is local
// maintenance; self-revoke stays allowed.
func (s *Store) RevokeAllSessionsBy(actorID, userID int64) error {
	return s.RevokeAllSessionsBySession(actorID, ActorSession{}, userID)
}

func (s *Store) RevokeAllSessionsBySession(actorID int64, session ActorSession, userID int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if actorID != 0 {
		if err := s.authorizeManageSession(tx, actorID, session, userID, true); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE sessions SET revoked=1 WHERE user_id=?`, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// ----- invitations -----------------------------------------------------------

type Invitation struct {
	ID        int64
	Token     string // plaintext at creation only
	Role      authorization.Role
	ExpiresAt time.Time
}

func (s *Store) CreateInvitation(createdBy int64, role authorization.Role, ttl time.Duration) (*Invitation, error) {
	return s.CreateInvitationBySession(createdBy, ActorSession{}, role, ttl)
}

func (s *Store) CreateInvitationBySession(createdBy int64, session ActorSession, role authorization.Role, ttl time.Duration) (*Invitation, error) {
	if role == authorization.RoleOwner {
		return nil, errors.New("invitations cannot grant the Owner role")
	}
	if !authorization.ValidRole(role) {
		return nil, errors.New("invalid role")
	}
	tok, hash, err := NewToken()
	if err != nil {
		return nil, err
	}
	exp := time.Now().UTC().Add(ttl)
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.authorizeGrantSession(tx, createdBy, session, 0, role); err != nil {
		return nil, err
	}
	res, err := tx.Exec(`INSERT INTO invitations (token_hash, role, created_by, created_at, expires_at)
		VALUES (?,?,?,?,?)`, hash, string(role), createdBy, now(), exp.Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return &Invitation{ID: id, Token: tok, Role: role, ExpiresAt: exp}, nil
}

// CheckInvitation validates an unused, unexpired, unrevoked token.
func (s *Store) CheckInvitation(token string) (authorization.Role, int64, error) {
	var id int64
	var role, expires string
	var usedBy sql.NullInt64
	var revoked int
	err := s.DB.QueryRow(`SELECT id, role, expires_at, used_by, revoked FROM invitations WHERE token_hash=? AND used_at IS NULL`,
		HashToken(token)).Scan(&id, &role, &expires, &usedBy, &revoked)
	if err != nil {
		return "", 0, errors.New("invitation is invalid")
	}
	exp, _ := time.Parse(time.RFC3339, expires)
	if revoked != 0 || usedBy.Valid || time.Now().UTC().After(exp) {
		return "", 0, errors.New("invitation is invalid or expired")
	}
	return authorization.Role(role), id, nil
}

// Only the newest QR issued for this invitation and username can be used.
func (s *Store) BeginEnrollment(token, username string) (string, error) {
	if err := ValidateUsername(username); err != nil {
		return "", err
	}
	secret, err := GenerateTOTPSecret()
	if err != nil {
		return "", err
	}
	res, err := s.DB.Exec("UPDATE invitations SET enrollment_hash=?, enrollment_expires=? WHERE token_hash=? AND revoked=0 AND used_at IS NULL AND used_by IS NULL AND expires_at>?", enrollmentHash(username, secret), time.Now().UTC().Add(15*time.Minute).Format(time.RFC3339), HashToken(token), now())
	if err != nil {
		return "", err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return "", errors.New("invitation is invalid or expired")
	}
	return secret, nil
}
func enrollmentHash(username, secret string) string {
	return HashToken(NormalizeUsername(username) + "\x00" + secret)
}

// ActivateInvitation atomically consumes an invitation and creates the user.
func (s *Store) ActivateInvitation(token, username, password, totpSecret, totpCode string) (*User, []string, error) {
	role, invID, err := s.CheckInvitation(token)
	if err != nil {
		return nil, nil, err
	}
	digest := enrollmentHash(username, totpSecret)
	var ok int
	if err = s.DB.QueryRow("SELECT 1 FROM invitations WHERE id=? AND enrollment_hash=? AND enrollment_expires>?", invID, digest, now()).Scan(&ok); err != nil {
		return nil, nil, errors.New("restart authenticator setup and scan the new QR code")
	}
	step := matchingStep(totpSecret, totpCode, time.Now())
	if step < 0 {
		return nil, nil, errors.New("authentication code did not match; scan the QR again and retry")
	}
	if !acquireSlot() {
		return nil, nil, ErrRateLimited
	}
	defer releaseSlot()
	return s.createUser(username, password, totpSecret, role, func(tx *sql.Tx, userID int64) error {
		if _, err := tx.Exec("UPDATE users SET last_totp_step=? WHERE id=?", step, userID); err != nil {
			return err
		}
		var creator int64
		if err := tx.QueryRow("SELECT created_by FROM invitations WHERE id=?", invID).Scan(&creator); err != nil {
			return ErrGrantDenied
		}
		if err := s.authorizeGrant(tx, creator, 0, role); err != nil {
			return err
		}
		ts := now()
		res, err := tx.Exec(`UPDATE invitations SET used_by=?, used_at=?, enrollment_hash=NULL, enrollment_expires=NULL
   WHERE id=? AND role=? AND enrollment_hash=? AND enrollment_expires>? AND used_by IS NULL AND used_at IS NULL AND revoked=0 AND expires_at>?`,
			userID, ts, invID, string(role), digest, ts, ts)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return errors.New("invitation is invalid, expired, or already used")
		}
		return nil
	})
}

// ----- audit -----------------------------------------------------------------

func (s *Store) Audit(userID int64, username, action, target, detail, remoteAddr string) {
	s.DB.Exec(`INSERT INTO audit_log (occurred_at, user_id, username, action, target, detail, remote_addr)
		VALUES (?,?,?,?,?,?,?)`, now(), userID, username, action, target, detail, remoteAddr)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

var _ = fmt.Sprintf

// ResetPassword replaces a user's password and revokes existing sessions together.
func (s *Store) ResetPassword(userID int64, newPassword string) error {
	if err := ValidatePassword(newPassword); err != nil {
		return err
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE users SET credential_revision=credential_revision+1,password_hash=?, updated_at=? WHERE id=?`, hash, now(), userID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE sessions SET revoked=1 WHERE user_id=?`, userID); err != nil {
		return err
	}
	return tx.Commit()
}

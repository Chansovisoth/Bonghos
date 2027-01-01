package app

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/auth"
	"github.com/Chansovisoth/Bonghos/internal/authorization"
)

func (a *App) sessionCutoff(at time.Time) string {
	if a.Auth.Idle <= 0 {
		return ""
	}
	return at.Add(-a.Auth.Idle).UTC().Format(time.RFC3339)
}

// Recheck the current session and role in the same transaction as account mutations.
func (a *App) currentAccountRole(tx *sql.Tx, r *http.Request) (authorization.Role, string, error) {
	token, err := currentSessionToken(r)
	if err != nil {
		return "", "", auth.ErrInvalidCredentials
	}
	key := auth.HashToken(token)
	at := time.Now().UTC()
	var role authorization.Role
	err = tx.QueryRow(`SELECT u.role FROM sessions s JOIN users u ON s.user_id=u.id
		WHERE s.id=? AND u.id=? AND u.disabled=0 AND s.revoked=0 AND s.expires_at>? AND s.last_seen_at>?`,
		key, currentUser(r).ID, at.Format(time.RFC3339), a.sessionCutoff(at)).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", auth.ErrInvalidCredentials
	}
	return role, key, err
}

// actorSession captures the acting session for in-transaction
// revalidation by account mutations.
func (a *App) actorSession(r *http.Request) auth.ActorSession {
	token, err := currentSessionToken(r)
	if err != nil {
		return auth.ActorSession{Key: "invalid"}
	}
	return auth.ActorSession{Key: auth.HashToken(token)}
}

func (a *App) requireUserManager(tx *sql.Tx, role authorization.Role) error {
	state, err := loadRolePermissionState(tx, role)
	if err != nil {
		return err
	}
	if !a.webPermissionAllowed(authorization.PermUsersManage) || !state.Permissions[authorization.PermUsersManage] {
		return auth.ErrGrantDenied
	}
	return nil
}

func accountManagementError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		writeErr(w, http.StatusUnauthorized, err)
	case errors.Is(err, auth.ErrGrantDenied):
		writeErr(w, http.StatusForbidden, err)
	case errors.Is(err, sql.ErrNoRows):
		writeErr(w, http.StatusNotFound, errors.New("account item is no longer available"))
	default:
		writeErr(w, http.StatusInternalServerError, errors.New("account request failed"))
	}
}

type pendingInvitation struct {
	ID        int64  `json:"id"`
	Role      string `json:"role"`
	Creator   string `json:"creator"`
	CreatedAt string `json:"created_at"`
	ExpiresAt string `json:"expires_at"`
}

// Owners can review all pending invitations. Other managers can review their own.
func (a *App) handlePendingInvitations(w http.ResponseWriter, r *http.Request) {
	tx, err := a.DB.Begin()
	if err != nil {
		accountManagementError(w, err)
		return
	}
	defer tx.Rollback()
	role, _, err := a.currentAccountRole(tx, r)
	if err == nil {
		err = a.requireUserManager(tx, role)
	}
	if err != nil {
		accountManagementError(w, err)
		return
	}
	rows, err := tx.Query(`SELECT i.id, i.role, u.username, i.created_at, i.expires_at
		FROM invitations i JOIN users u ON i.created_by=u.id
		WHERE i.revoked=0 AND i.used_at IS NULL AND i.used_by IS NULL AND i.expires_at>?
		AND (?='owner' OR i.created_by=?) ORDER BY i.created_at DESC, i.id DESC`,
		time.Now().UTC().Format(time.RFC3339), role, currentUser(r).ID)
	if err != nil {
		accountManagementError(w, err)
		return
	}
	defer rows.Close()
	items := []pendingInvitation{}
	for rows.Next() {
		var item pendingInvitation
		if err := rows.Scan(&item.ID, &item.Role, &item.Creator, &item.CreatedAt, &item.ExpiresAt); err != nil {
			accountManagementError(w, err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		accountManagementError(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		accountManagementError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, items)
}

func (a *App) handleInvitationRevoke(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, errors.New("invalid invitation id"))
		return
	}
	tx, err := a.DB.Begin()
	if err != nil {
		accountManagementError(w, err)
		return
	}
	defer tx.Rollback()
	role, _, err := a.currentAccountRole(tx, r)
	if err == nil {
		err = a.requireUserManager(tx, role)
	}
	if err != nil {
		accountManagementError(w, err)
		return
	}
	actor := currentUser(r)
	result, err := tx.Exec(`UPDATE invitations SET revoked=1,enrollment_hash=NULL,enrollment_expires=NULL
		WHERE id=? AND revoked=0 AND used_at IS NULL AND used_by IS NULL AND expires_at>?
		AND (?='owner' OR created_by=?)`, id, time.Now().UTC().Format(time.RFC3339), role, actor.ID)
	if err == nil {
		var changed int64
		changed, err = result.RowsAffected()
		if err == nil && changed != 1 {
			err = sql.ErrNoRows
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		accountManagementError(w, err)
		return
	}
	a.audit(actor.ID, actor.Username, "invitation_revoked", strconv.FormatInt(id, 10), "", remoteIP(r))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type managedSession struct {
	ID        string `json:"id"`
	Current   bool   `json:"current"`
	CreatedAt string `json:"created_at"`
	LastSeen  string `json:"last_seen_at"`
	ExpiresAt string `json:"expires_at"`
	UserAgent string `json:"user_agent"`
	RemoteIP  string `json:"remote_addr,omitempty"`
	key       string
}

func (a *App) sessionAccount(tx *sql.Tx, r *http.Request, role authorization.Role) (int64, string, error) {
	actor := currentUser(r)
	if r.PathValue("id") == "" {
		return actor.ID, actor.Username, nil
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, "", sql.ErrNoRows
	}
	if err := a.requireUserManager(tx, role); err != nil {
		return 0, "", err
	}
	var targetRole authorization.Role
	var username string
	if err := tx.QueryRow("SELECT role,username FROM users WHERE id=?", id).Scan(&targetRole, &username); err != nil {
		return 0, "", err
	}
	if id != actor.ID && !authorization.CanManageUser(role, actor.ID, targetRole, id, nil) {
		return 0, "", auth.ErrGrantDenied
	}
	return id, username, nil
}

func (a *App) activeAccountSessions(tx *sql.Tx, id int64, current string, revealIP bool) ([]managedSession, error) {
	at := time.Now().UTC()
	rows, err := tx.Query(`SELECT s.id,s.created_at,s.last_seen_at,s.expires_at,s.user_agent,s.remote_addr
		FROM sessions s JOIN users u ON s.user_id=u.id
		WHERE u.id=? AND u.disabled=0 AND s.revoked=0 AND s.expires_at>? AND s.last_seen_at>?
		ORDER BY s.last_seen_at DESC,s.created_at DESC,s.id`, id, at.Format(time.RFC3339), a.sessionCutoff(at))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sessions := []managedSession{}
	for rows.Next() {
		var session managedSession
		if err := rows.Scan(&session.key, &session.CreatedAt, &session.LastSeen, &session.ExpiresAt, &session.UserAgent, &session.RemoteIP); err != nil {
			return nil, err
		}
		session.ID = auth.HashToken("bonghos/session-reference/v1:" + session.key)
		session.Current = session.key == current
		if !revealIP {
			session.RemoteIP = ""
		}
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

func (a *App) handleAccountSessions(w http.ResponseWriter, r *http.Request) {
	if !isReadMethod(r) && r.Method != http.MethodDelete {
		methodNotAllowed(w)
		return
	}
	tx, err := a.DB.Begin()
	if err != nil {
		accountManagementError(w, err)
		return
	}
	defer tx.Rollback()
	role, current, err := a.currentAccountRole(tx, r)
	if err != nil {
		accountManagementError(w, err)
		return
	}
	target, username, err := a.sessionAccount(tx, r, role)
	if err != nil {
		accountManagementError(w, err)
		return
	}
	actor := currentUser(r)
	sessions, err := a.activeAccountSessions(tx, target, current, actor.ID == target || role == authorization.RoleOwner)
	if err != nil {
		accountManagementError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if isReadMethod(r) {
		if err := tx.Commit(); err != nil {
			accountManagementError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sessions)
		return
	}

	ref := r.PathValue("sessionID")
	var revoked []string
	for _, session := range sessions {
		if session.Current || (ref != "" && session.ID != ref) {
			continue
		}
		if _, err := tx.Exec("UPDATE sessions SET revoked=1 WHERE id=? AND user_id=?", session.key, target); err != nil {
			accountManagementError(w, err)
			return
		}
		revoked = append(revoked, session.key)
	}
	if ref != "" && len(revoked) == 0 {
		accountManagementError(w, sql.ErrNoRows)
		return
	}
	if err := tx.Commit(); err != nil {
		accountManagementError(w, err)
		return
	}
	for _, key := range revoked {
		a.Hub.DisconnectSession(key)
	}
	if len(revoked) > 0 {
		a.audit(actor.ID, actor.Username, "sessions_revoked", username, fmt.Sprintf("%d sessions revoked", len(revoked)), remoteIP(r))
	}
	writeJSON(w, http.StatusOK, map[string]int{"revoked": len(revoked)})
}

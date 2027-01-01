package app

import (
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
)

// B1: HEAD is routed to GET handlers by net/http; it must never reach a
// write branch, even with a body and no CSRF token.
func TestHeadNeverWritesRetentionOrSessions(t *testing.T) {
	e := newTestEnv(t)
	const pass = "correct horse battery"
	owner := e.newClient()
	owner.mustLogin("owner", pass, e.createUser("owner", pass, authorization.RoleOwner))
	member := e.newClient()
	member.mustLogin("member", pass, e.createUser("member", pass, authorization.RoleMember))
	// View-only for backups: no backups.create.
	perms := []string{string(authorization.PermServerView), string(authorization.PermBackupsView)}
	if n, b := putRolePermissions(owner, "member", perms, 0, nil); n != 200 {
		t.Fatal(n, b)
	}
	inst, _ := roadmapFixture(t, e, "head-boundary")
	prefix := "/api/servers/" + itoa(inst.ID)

	member.csrf = "" // HEAD is CSRF-exempt; the write must still not happen.
	if n, b := member.do("HEAD", prefix+"/backups/retention",
		map[string]any{"max_count": 7, "max_age_days": 3, "max_storage_mb": 11}, nil); n != 200 {
		t.Errorf("HEAD retention status = %d %s, want read-only 200", n, b)
	}
	var count int
	if err := e.app.DB.QueryRow(`SELECT COUNT(*) FROM retention_policies WHERE instance_id=?`, inst.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("HEAD wrote %d retention policies for a view-only role", count)
	}

	// A second (non-current) session must survive a bodyless HEAD.
	var memberID int64
	if err := e.app.DB.QueryRow(`SELECT id FROM users WHERE username='member'`).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if _, err := e.app.DB.Exec(`INSERT INTO sessions (id,user_id,created_at,expires_at,last_seen_at)
		VALUES ('head-fixture-session',?,?,?,?)`, memberID,
		now.Format(time.RFC3339), now.Add(24*time.Hour).Format(time.RFC3339), now.Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if n, b := member.do("HEAD", "/api/account/sessions", nil, nil); n != 200 {
		t.Errorf("HEAD sessions status = %d %s, want read-only 200", n, b)
	}
	var revoked int
	if err := e.app.DB.QueryRow(`SELECT revoked FROM sessions WHERE id='head-fixture-session'`).Scan(&revoked); err != nil {
		t.Fatal(err)
	}
	if revoked != 0 {
		t.Error("bodyless HEAD revoked the other session")
	}
}

// B2: the secret guard must classify the canonical/resolved path the file
// manager will actually open, not the raw supplied spelling.

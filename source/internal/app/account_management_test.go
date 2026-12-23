package app

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/auth"
	"github.com/Chansovisoth/Bonghos/internal/authorization"
)

func TestPendingInvitationScopeAndRevocation(t *testing.T) {
	env := newTestEnv(t)
	const password = "fixture account password"
	owner := env.newClient()
	admin := env.newClient()
	member := env.newClient()
	owner.mustLogin("owner", password, env.createUser("owner", password, authorization.RoleOwner))
	admin.mustLogin("admin", password, env.createUser("admin", password, authorization.RoleAdmin))
	member.mustLogin("member", password, env.createUser("member", password, authorization.RoleMember))

	type inviteResponse struct {
		Token string `json:"token"`
	}
	var own, delegated inviteResponse
	for _, pair := range []struct {
		client *client
		invite *inviteResponse
	}{{owner, &own}, {admin, &delegated}} {
		if status, body := pair.client.do(http.MethodPost, "/api/users/invite", map[string]string{"role": "viewer"}, pair.invite); status != 200 || pair.invite.Token == "" {
			t.Fatalf("create invite: %d %s", status, body)
		}
	}
	var pending []pendingInvitation
	status, body := admin.do(http.MethodGet, "/api/invitations/pending", nil, &pending)
	if status != 200 || len(pending) != 1 || pending[0].Creator != "admin" || strings.Contains(body, delegated.Token) {
		t.Fatalf("admin pending list: %d %s", status, body)
	}
	adminID := pending[0].ID
	pending = nil
	status, body = owner.do(http.MethodGet, "/api/invitations/pending", nil, &pending)
	if status != 200 || len(pending) != 2 || strings.Contains(body, own.Token) || strings.Contains(body, delegated.Token) {
		t.Fatalf("owner pending list: %d %s", status, body)
	}
	ownerID := pending[0].ID
	if ownerID == adminID {
		ownerID = pending[1].ID
	}
	if status, _ := admin.do(http.MethodDelete, fmt.Sprintf("/api/invitations/pending/%d", ownerID), nil, nil); status != 404 {
		t.Fatalf("another user's invite revoke: %d", status)
	}
	if status, _ := member.do(http.MethodGet, "/api/invitations/pending", nil, nil); status != 403 {
		t.Fatalf("member pending invite list: %d", status)
	}
	if status, body := owner.do(http.MethodDelete, fmt.Sprintf("/api/invitations/pending/%d", adminID), nil, nil); status != 200 {
		t.Fatalf("owner revoke invite: %d %s", status, body)
	}
	if status, _ := env.newClient().do(http.MethodGet, "/api/invitations/"+delegated.Token, nil, nil); status != 404 {
		t.Fatalf("revoked invite still available: %d", status)
	}
}

func TestAccountSessionManagementAndOwnerAuditIPs(t *testing.T) {
	env := newTestEnv(t)
	const password = "fixture account password"
	owner := env.newClient()
	admin := env.newClient()
	viewer := env.newClient()
	owner.mustLogin("owner", password, env.createUser("owner", password, authorization.RoleOwner))
	admin.mustLogin("admin", password, env.createUser("admin", password, authorization.RoleAdmin))
	viewer.mustLogin("viewer", password, env.createUser("viewer", password, authorization.RoleViewer))
	account, err := env.app.Auth.UserByName("viewer")
	if err != nil {
		t.Fatal(err)
	}
	extra, err := env.app.Auth.CreateSession(account, "192.0.2.20", "Fixture device")
	if err != nil {
		t.Fatal(err)
	}

	var sessions []managedSession
	status, body := viewer.do(http.MethodGet, "/api/account/sessions", nil, &sessions)
	if status != 200 || len(sessions) != 2 || strings.Contains(body, extra.Token) || strings.Contains(body, auth.HashToken(extra.Token)) {
		t.Fatalf("self sessions: %d %s", status, body)
	}
	var current, other managedSession
	for _, item := range sessions {
		if item.Current {
			current = item
		} else {
			other = item
		}
	}
	if current.ID == "" || other.ID == "" || other.RemoteIP != "192.0.2.20" {
		t.Fatalf("unexpected current and other device: %+v %+v", current, other)
	}
	if status, _ := viewer.do(http.MethodDelete, "/api/account/sessions/"+current.ID, nil, nil); status != 404 {
		t.Fatalf("current device removal from session panel: %d", status)
	}

	ownerUser, err := env.app.Auth.UserByName("owner")
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := admin.do(http.MethodGet, fmt.Sprintf("/api/users/%d/sessions", ownerUser.ID), nil, nil); status != 403 {
		t.Fatalf("admin inspected owner sessions: %d", status)
	}
	if status, body := admin.do(http.MethodGet, fmt.Sprintf("/api/users/%d/sessions", account.ID), nil, nil); status != 200 || strings.Contains(body, "192.0.2.20") {
		t.Fatalf("admin session metadata: %d %s", status, body)
	}
	if status, body := viewer.do(http.MethodDelete, "/api/account/sessions/"+other.ID, nil, nil); status != 200 {
		t.Fatalf("revoke other device: %d %s", status, body)
	}
	if _, err = env.app.Auth.ValidateSession(extra.Token); err == nil {
		t.Fatal("revoked token remained active")
	}
	if status, _ := viewer.do(http.MethodGet, "/api/auth/me", nil, nil); status != 200 {
		t.Fatal("current session was signed out")
	}

	env.app.Auth.Audit(ownerUser.ID, "owner", "login_success", "", "", "192.0.2.55")
	env.app.Auth.Audit(ownerUser.ID, "owner", "role_changed", "viewer", "", "192.0.2.56")
	if status, body := owner.do(http.MethodGet, "/api/activity", nil, nil); status != 200 || !strings.Contains(body, "192.0.2.55") || strings.Contains(body, "192.0.2.56") {
		t.Fatalf("owner audit IP policy: %d %s", status, body)
	}
	if status, body := admin.do(http.MethodGet, "/api/activity", nil, nil); status != 200 || strings.Contains(body, "remote_addr") {
		t.Fatalf("non-owner audit IP policy: %d %s", status, body)
	}
}

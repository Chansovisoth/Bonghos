package app

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
)

func TestActivityAccessIndependentOfConfiguration(t *testing.T) {
	env := newTestEnv(t)
	inst := createScopedFixture(t, env.app, "activity-permissions")
	const password = "correct horse battery"
	owner := env.newClient()
	owner.mustLogin("owner", password, env.createUser("owner", password, authorization.RoleOwner))
	for _, tc := range []struct {
		role  authorization.Role
		grant authorization.Permission
		want  int
	}{
		{authorization.RoleMember, authorization.PermConfigManage, http.StatusForbidden},
		{authorization.RoleViewer, authorization.PermActivityView, http.StatusOK},
	} {
		name := string(tc.role)
		grants := []string{string(authorization.PermServerView), string(tc.grant)}
		if status, body := putRolePermissions(owner, name, grants, 0, nil); status != http.StatusOK {
			t.Fatalf("role update %d: %s", status, body)
		}
		client := env.newClient()
		client.mustLogin(name, password, env.createUser(name, password, tc.role))
		for _, path := range []string{"/api/activity", fmt.Sprintf("/api/servers/%d/activity", inst.ID)} {
			if status, _ := client.do("GET", path, nil, nil); status != tc.want {
				t.Errorf("%s %s: got %d, want %d", name, path, status, tc.want)
			}
		}
		if env.app.websocketTopicAllowed(tc.role, "activity") != (tc.want == http.StatusOK) {
			t.Errorf("wrong WebSocket activity access for %s", name)
		}
	}
}

func TestWebMonitorOnlyAppliesToOwner(t *testing.T) {
	env := newTestEnv(t)
	env.app.Cfg.WebMonitorOnly = true
	const password = "correct horse battery"
	owner := env.newClient()
	owner.mustLogin("owner", password, env.createUser("owner", password, authorization.RoleOwner))
	var me struct{ Permissions []string }
	if code, _ := owner.do("GET", "/api/auth/me", nil, &me); code != http.StatusOK {
		t.Fatalf("profile status %d", code)
	}
	want := []string{"server.view", "server.performance.view", "server.console.view", "server.players.view",
		"server.backups.view", "activity.view", "host.view"}
	if !slices.Equal(me.Permissions, want) {
		t.Fatalf("unexpected owner permissions: %v", me.Permissions)
	}
	for _, role := range []authorization.Role{authorization.RoleOwner, authorization.RoleAdmin, authorization.RoleMember, authorization.RoleViewer} {
		for _, p := range authorization.AllPermissions() {
			if env.app.hasPermission(role, p) != (slices.Contains(want, string(p)) && authorization.Has(role, p) ||
				p == authorization.PermPerformanceView && authorization.Has(role, authorization.PermServerView)) {
				t.Errorf("unexpected %s access to %s", role, p)
			}
		}
	}
	for _, path := range []string{"/api/servers", "/api/server/start", "/api/servers/1/start", "/api/server/command", "/api/schedules", "/api/imports/upload", "/api/servers/1/backups/1/restore-as-new"} {
		if code, _ := owner.do("POST", path, nil, nil); code != http.StatusForbidden {
			t.Errorf("POST %s status %d, want 403", path, code)
		}
	}
	if !env.app.websocketTopicAllowed(authorization.RoleOwner, "console") ||
		env.app.websocketTopicAllowed(authorization.RoleOwner, "console_use") ||
		env.app.websocketTopicAllowed(authorization.RoleOwner, "console_auth") {
		t.Fatal("incorrect WebSocket console access")
	}
}

func TestDefaultAdminRequiresExplicitRuntimeGrants(t *testing.T) {
	env := newTestEnv(t)
	for _, p := range []authorization.Permission{authorization.PermFilesManage, authorization.PermConfigManage,
		authorization.PermImportManage, authorization.PermBackupsRestore, authorization.PermConsoleUse, authorization.PermSchedulesManage} {
		if env.app.hasPermission(authorization.RoleAdmin, p) || !env.app.hasPermission(authorization.RoleOwner, p) {
			t.Errorf("unexpected default grants for %s", p)
		}
	}
	if !env.app.hasPermission(authorization.RoleAdmin, authorization.PermServerStart) {
		t.Fatal("Admin lost lifecycle access")
	}
}

func TestConsoleHTTPRejectsInvalidLinesBeforeDispatch(t *testing.T) {
	env := newTestEnv(t)
	inst := createScopedFixture(t, env.app, "console-validation")
	const password = "correct horse battery"
	owner := env.newClient()
	owner.mustLogin("owner", password, env.createUser("owner", password, authorization.RoleOwner))
	for _, input := range []string{"list\n", "\tlist", "list\u2028"} {
		if code, _ := owner.do("POST", fmt.Sprintf("/api/servers/%d/command", inst.ID), map[string]string{"command": input}, nil); code != http.StatusBadRequest {
			t.Errorf("invalid command returned %d", code)
		}
	}
}

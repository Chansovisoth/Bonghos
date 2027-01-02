package app

import (
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
)

// The test home never owns the host panel unit, so reads report an
// unsupported state and writes refuse instead of toggling a live
// service. Admins are refused like the other panel controls.
func TestPanelStartupSwitch(t *testing.T) {
	env := newTestEnv(t)
	admin := env.newClient()
	admin.mustLogin("admin", "correct horse battery",
		env.createUser("admin", "correct horse battery", authorization.RoleAdmin))
	if status, body := admin.do("GET", "/api/system/startup", nil, nil); status != 403 {
		t.Fatal("admin startup read", status, body)
	}
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery",
		env.createUser("owner", "correct horse battery", authorization.RoleOwner))
	var state startupState
	if status, body := owner.do("GET", "/api/system/startup", nil, &state); status != 200 {
		t.Fatal("owner startup read", status, body)
	}
	if state.Supported {
		t.Skipf("test home unexpectedly owns a panel service: %+v", state)
	}
	if state.Detail == "" {
		t.Fatal("unsupported startup state needs a reason")
	}
	if status, body := owner.do("PUT", "/api/system/startup", map[string]any{"enabled": true}, nil); status != 409 {
		t.Fatal("unsupported startup write", status, body)
	}
}

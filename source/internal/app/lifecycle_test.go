package app

import (
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
)

func TestPanelLifecycle(t *testing.T) {
	env := newTestEnv(t)
	for _, role := range []authorization.Role{authorization.RoleAdmin, authorization.RoleOwner} {
		name := string(role)
		client := env.newClient()
		client.mustLogin(name, "correct horse battery", env.createUser(name, "correct horse battery", role))
		for _, action := range []string{"restart-web", "restart", "shutdown"} {
			req := map[string]any{"action": action, "servers": []RunningGame{}}
			status, body := client.do("POST", "/api/system/lifecycle", req, nil)
			if role != authorization.RoleOwner {
				if status != 403 {
					t.Fatal(status, body)
				}
				continue
			}
			if status != 202 {
				t.Fatal(status, body)
			}
			event := <-env.app.Lifecycle
			if event.Action != action {
				t.Fatal(event.Action)
			}
			if status, _ = client.do("POST", "/api/system/lifecycle", req, nil); status != 409 {
				t.Fatal("concurrent action accepted")
			}
			if _, err := env.app.Operations.Create("test", 0, 0, nil); err == nil {
				t.Fatal("operation entered during shutdown")
			}
			event.Release()
		}
		if role == authorization.RoleOwner {
			if status, _ := client.do("POST", "/api/system/lifecycle", map[string]any{"action": "shutdown", "servers": []RunningGame{{1, "stale"}}}, nil); status != 409 {
				t.Fatal("accepted stale game list")
			}
			env.app.Cfg.WebMonitorOnly = true
			if status, _ := client.do("POST", "/api/system/lifecycle", map[string]any{"action": "shutdown"}, nil); status != 403 {
				t.Fatal("monitor-only controls", status)
			}
		}
	}
}

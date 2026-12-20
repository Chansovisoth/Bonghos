package app

import (
	"net/http"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

func TestServerListHidesProjectsDuringSetup(t *testing.T) {
	env := newTestEnv(t)
	client := updateOwner(t, env)
	pending, _, _ := updateFixture(t, env, game.Terraria)
	existing := env.newServerProject(t, "existing-server")
	op, err := env.app.Operations.Create("install-terraria", pending.ID, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	env.app.Operations.SetStage(op.ID, "downloading", "")
	if _, err := env.app.Operations.Create("update-server", existing.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	// Some setup methods receive an upload or sign in before reserving a server.
	if _, err := env.app.Operations.Create("import-upload", 0, 0, nil); err != nil {
		t.Fatal(err)
	}
	check := func(wantPending bool) {
		t.Helper()
		var result struct {
			Servers []struct{ ID int64 }
		}
		status, body := client.do(http.MethodGet, "/api/servers", nil, &result)
		if status != http.StatusOK {
			t.Fatalf("list servers: %d %s", status, body)
		}
		var hasExisting, hasPending bool
		for _, server := range result.Servers {
			hasExisting = hasExisting || server.ID == existing.ID
			hasPending = hasPending || server.ID == pending.ID
		}
		if !hasExisting || hasPending != wantPending {
			t.Fatalf("unexpected server visibility: existing=%v pending=%v", hasExisting, hasPending)
		}
	}
	check(false)
	var active []operations.Operation
	status, body := client.do(http.MethodGet, "/api/operations?active=true", nil, &active)
	if status != http.StatusOK {
		t.Fatalf("list active operations: %d %s", status, body)
	}
	found := false
	for _, operation := range active {
		found = found || (operation.ID == op.ID && operation.InstanceID == pending.ID)
	}
	if !found {
		t.Fatal("install progress unavailable while the server is hidden")
	}
	env.app.reportInstalled(op.ID, pending)
	check(true)
}

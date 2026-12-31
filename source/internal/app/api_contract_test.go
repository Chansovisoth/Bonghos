package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
)

// An older supervisor may replay raw secret lines. History must redact
// them for every role and drop operator-only lines for non-operators,
// without relying on slice aliasing between the raw and filtered views.
func TestConsoleHistoryRedactsOldSupervisorSecretsForViewer(t *testing.T) {
	profile, _ := game.Lookup(game.Hytale)
	raw := []string{
		"rcon.password=oldsecretvalue",
		"discovery link https://example.invalid/secret-token",
		"Enter code: ABCD-EFGH",
		"Server started",
	}
	got := filterConsoleHistory(raw, profile, false)
	joined := strings.Join(got, "\n")
	for _, secret := range []string{"oldsecretvalue", "secret-token", "ABCD-EFGH"} {
		if strings.Contains(joined, secret) {
			t.Errorf("viewer history leaked %q: %q", secret, joined)
		}
	}
	if !strings.Contains(joined, "Server started") {
		t.Errorf("viewer history lost normal line: %q", joined)
	}
	// Raw supervisor lines must not be mutated in place.
	if raw[0] != "rcon.password=oldsecretvalue" {
		t.Errorf("raw history mutated: %q", raw[0])
	}
	operator := strings.Join(filterConsoleHistory(raw, profile, true), "\n")
	if strings.Contains(operator, "oldsecretvalue") || strings.Contains(operator, "secret-token") {
		t.Errorf("operator history leaked secret: %q", operator)
	}
	if !strings.Contains(operator, "ABCD-EFGH") {
		t.Errorf("operator history lost auth code line: %q", operator)
	}
}

func TestBackupsStorageEndpoint(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("admin", "correct horse battery", authorization.RoleAdmin)
	c := env.newClient()
	c.mustLogin("admin", "correct horse battery", secret)
	var out struct {
		Path     string `json:"path"`
		External bool   `json:"external"`
		Included bool   `json:"included_in_bonghos_size"`
	}
	status, body := c.do("GET", "/api/backups/storage", nil, &out)
	if status != 200 {
		t.Fatalf("storage status = %d body %s", status, body)
	}
	if out.Path != filepath.Join(env.home, config.DirBackups) || out.External || !out.Included {
		t.Errorf("storage = %+v", out)
	}
	status, body = c.do("GET", "/api/definitely-not-a-route", nil, nil)
	if status != 404 || !strings.Contains(body, "error") || strings.Contains(body, "<html") {
		t.Errorf("unknown api = %d %q", status, body)
	}
}

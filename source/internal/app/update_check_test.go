package app

import (
	"context"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
)

func TestUpdateCheckOwnerOnlyAndChannelPersists(t *testing.T) {
	env := newTestEnv(t)
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	adminSecret := env.createUser("admin", "correct horse battery", authorization.RoleAdmin)

	oldFetch, oldVersion := fetchUpdateReleases, Version
	defer func() { fetchUpdateReleases, Version = oldFetch, oldVersion }()
	Version = "0.3.0"
	fetchUpdateReleases = func(context.Context) ([]updateRelease, error) {
		return []updateRelease{
			{Tag: "v0.3.1-rc.1", Prerelease: true, Body: "rc notes", HTMLURL: "https://example.invalid/rc"},
			{Tag: "v0.3.0", Body: "current"},
		}, nil
	}

	admin := env.newClient()
	admin.mustLogin("admin", "correct horse battery", adminSecret)
	if status, _ := admin.do("GET", "/api/system/update", nil, nil); status != 403 {
		t.Fatalf("admin GET update = %d, want 403", status)
	}
	if status, _ := admin.do("POST", "/api/system/update/check", map[string]string{"channel": "prerelease"}, nil); status != 403 {
		t.Fatalf("admin POST update check = %d, want 403", status)
	}

	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)
	var out struct {
		Current         string `json:"current"`
		Channel         string `json:"channel"`
		UpdateAvailable bool   `json:"update_available"`
		Available       string `json:"available"`
		Prerelease      bool   `json:"prerelease"`
		Notes           string `json:"notes"`
	}
	if status, body := owner.do("POST", "/api/system/update/check", map[string]string{"channel": "stable"}, &out); status != 200 || out.UpdateAvailable {
		t.Fatalf("stable check = %d %+v %s", status, out, body)
	}
	if status, body := owner.do("POST", "/api/system/update/check", map[string]string{"channel": "prerelease"}, &out); status != 200 ||
		!out.UpdateAvailable || out.Available != "v0.3.1-rc.1" || !out.Prerelease || out.Notes != "rc notes" {
		t.Fatalf("prerelease check = %d %+v %s", status, out, body)
	}
	cfg, err := config.Load(env.app.Home)
	if err != nil || cfg.UpdateChannel != "prerelease" {
		t.Fatalf("channel not persisted: %+v %v", cfg, err)
	}
	if status, _ := owner.do("POST", "/api/system/update/check", map[string]string{"channel": "nightly"}, nil); status != 400 {
		t.Fatalf("bad channel = %d, want 400", status)
	}
	// CSRF: mutating request without token is rejected before the handler.
	good := owner.csrf
	owner.csrf = ""
	if status, _ := owner.do("POST", "/api/system/update/check", map[string]string{"channel": "stable"}, nil); status != 403 {
		t.Fatalf("no-CSRF check = %d, want 403", status)
	}
	owner.csrf = good
}

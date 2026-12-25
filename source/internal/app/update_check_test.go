package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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
	// Checking alone never persists the selected channel.
	cfg, err := config.Load(env.app.Home)
	if err != nil || cfg.UpdateChannel == "prerelease" {
		t.Fatalf("check persisted channel: %+v %v", cfg, err)
	}
	// Only a confirmed update switches the stored channel.
	var confirmed struct {
		UpdateCommand string `json:"update_command"`
		SavedChannel  string `json:"saved_channel"`
	}
	if status, body := owner.do("POST", "/api/system/update/check",
		map[string]any{"channel": "prerelease", "confirm": true}, &confirmed); status != 200 ||
		confirmed.UpdateCommand != "bonghos update --prerelease" || confirmed.SavedChannel != "prerelease" {
		t.Fatalf("confirm = %d %+v %s", status, confirmed, body)
	}
	cfg, err = config.Load(env.app.Home)
	if err != nil || cfg.UpdateChannel != "prerelease" {
		t.Fatalf("channel not persisted on confirm: %+v %v", cfg, err)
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

func TestSelectWebUpdateStableExcludesSemverPrerelease(t *testing.T) {
	list := []updateRelease{{Tag: "v0.3.2-rc.1"}, {Tag: "v0.3.1"}}
	got, ok := selectWebUpdate(list, "v0.3.0", "stable")
	if !ok || got.Tag != "v0.3.1" {
		t.Fatalf("stable = %+v %v", got, ok)
	}
}

func TestFetchUpdateReleasesCacheETagAndRateLimit(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("If-None-Match") == `"abc"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"abc"`)
		w.Write([]byte(`[{"tag_name":"v0.3.1"}]`))
	}))
	defer srv.Close()
	oldAPI := releasesAPI
	defer func() { releasesAPI = oldAPI }()
	releasesAPI = srv.URL
	updateCache.Lock()
	updateCache.etag, updateCache.releases, updateCache.fetchedAt = "", nil, time.Time{}
	updateCache.Unlock()
	for i := 0; i < 2; i++ {
		list, err := fetchUpdateReleases(context.Background())
		if err != nil || len(list) != 1 {
			t.Fatalf("fetch %d: %v %v", i, list, err)
		}
	}
	if calls != 1 {
		t.Fatalf("fresh cache made %d calls, want 1", calls)
	}
	updateCache.Lock()
	updateCache.fetchedAt = time.Now().Add(-time.Hour)
	updateCache.Unlock()
	if _, err := fetchUpdateReleases(context.Background()); err != nil || calls != 2 {
		t.Fatalf("etag revalidate calls=%d err=%v", calls, err)
	}
	// Rate limited with stale cache serves stale; without cache names reset.
	limited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Reset", "1798200000")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer limited.Close()
	releasesAPI = limited.URL
	updateCache.Lock()
	updateCache.fetchedAt = time.Now().Add(-time.Hour)
	updateCache.Unlock()
	if list, err := fetchUpdateReleases(context.Background()); err != nil || len(list) != 1 {
		t.Fatalf("stale on 403: %v %v", list, err)
	}
	updateCache.Lock()
	updateCache.releases, updateCache.etag = nil, ""
	updateCache.Unlock()
	if _, err := fetchUpdateReleases(context.Background()); err == nil || !strings.Contains(err.Error(), "rate limit") {
		t.Fatalf("403 error = %v", err)
	}
}

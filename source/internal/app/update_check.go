package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
)

const releasesAPI = "https://api.github.com/repos/Chansovisoth/Bonghos/releases?per_page=30"

type updateRelease struct {
	Tag        string `json:"tag_name"`
	Body       string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	HTMLURL    string `json:"html_url"`
}

// fetchUpdateReleases is replaceable in tests.
var fetchUpdateReleases = func(ctx context.Context) ([]updateRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releasesAPI, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Bonghos/"+Version)
	client := &http.Client{Timeout: 30 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New("release check failed: " + res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, (4<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 4<<20 {
		return nil, errors.New("release check response is too large")
	}
	var list []updateRelease
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func effectiveUpdateChannel(stored string) string {
	if stored == "stable" || stored == "prerelease" {
		return stored
	}
	if semver.Prerelease("v"+strings.TrimPrefix(Version, "v")) != "" {
		return "prerelease"
	}
	return "stable"
}

func selectWebUpdate(list []updateRelease, current, channel string) (updateRelease, bool) {
	var best updateRelease
	found := false
	for _, release := range list {
		if release.Draft || !semver.IsValid(release.Tag) {
			continue
		}
		if channel != "prerelease" && release.Prerelease {
			continue
		}
		if semver.Compare(release.Tag, current) <= 0 {
			continue
		}
		if !found || semver.Compare(release.Tag, best.Tag) > 0 {
			best, found = release, true
		}
	}
	return best, found
}

func (a *App) requireOwnerUpdate(w http.ResponseWriter, r *http.Request) bool {
	user := currentUser(r)
	if user == nil || user.Role != authorization.RoleOwner || !a.hasPermission(user.Role, authorization.PermHostManage) {
		writeErr(w, http.StatusForbidden, errors.New("update checks require an Owner"))
		return false
	}
	return true
}

// handleUpdateCheck serves GET (current version + stored channel) and
// POST (persist the chosen channel, then check GitHub releases).
// Applying an update stays with `bonghos update` on the host, where the
// signed package is verified; the panel never replaces its own binary.
func (a *App) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if !a.requireOwnerUpdate(w, r) {
		return
	}
	cfg, err := config.Load(a.Home)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	current := "v" + strings.TrimPrefix(Version, "v")
	if r.Method == http.MethodGet {
		writeJSON(w, 200, map[string]any{
			"current": current, "channel": effectiveUpdateChannel(cfg.UpdateChannel),
		})
		return
	}
	var req struct {
		Channel string `json:"channel"`
	}
	if err := readJSON(r, &req, 4096); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if req.Channel != "stable" && req.Channel != "prerelease" {
		writeErr(w, 400, errors.New(`channel must be "stable" or "prerelease"`))
		return
	}
	if cfg.UpdateChannel != req.Channel {
		cfg.UpdateChannel = req.Channel
		if err := os.MkdirAll(filepath.Join(a.Home, config.DirConfig), 0o700); err != nil {
			writeErr(w, 500, err)
			return
		}
		if err := config.Save(a.Home, cfg); err != nil {
			writeErr(w, 500, err)
			return
		}
		if a.Cfg != nil {
			a.Cfg.UpdateChannel = req.Channel
		}
		user := currentUser(r)
		a.audit(user.ID, user.Username, "update_channel", "panel", req.Channel, remoteIP(r))
	}
	releases, err := fetchUpdateReleases(r.Context())
	if err != nil {
		writeErr(w, 502, errors.New("could not check for updates: "+err.Error()))
		return
	}
	out := map[string]any{
		"current": current, "channel": req.Channel, "update_available": false,
		"update_command": "bonghos update",
	}
	if best, ok := selectWebUpdate(releases, current, req.Channel); ok {
		notes := strings.TrimSpace(best.Body)
		if len(notes) > 4000 {
			notes = notes[:4000] + "…"
		}
		out["update_available"] = true
		out["available"] = best.Tag
		out["prerelease"] = best.Prerelease
		out["notes"] = notes
		out["release_url"] = best.HTMLURL
	}
	writeJSON(w, 200, out)
}

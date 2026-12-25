package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/mod/semver"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/updatecheck"
)

type updateRelease = updatecheck.Release

// fetchUpdateReleases is replaceable in tests. It reads the public
// releases Atom feed, not the GitHub API, so checks never burn the
// 60/hour unauthenticated API quota.
var fetchUpdateReleases = func(ctx context.Context) ([]updateRelease, error) {
	return updatecheck.Fetch(ctx, Version)
}

func selectWebUpdate(list []updateRelease, current, channel string) (updateRelease, bool) {
	return updatecheck.Select(list, current, channel)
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

func (a *App) requireOwnerUpdate(w http.ResponseWriter, r *http.Request) bool {
	user := currentUser(r)
	if user == nil || user.Role != authorization.RoleOwner || !a.hasPermission(user.Role, authorization.PermHostManage) {
		writeErr(w, http.StatusForbidden, errors.New("update checks require an Owner"))
		return false
	}
	return true
}

// handleUpdateCheck serves GET (current version + stored channel) and
// POST (check GitHub releases on the selected channel). Checking never
// persists the channel; only a confirmed update (confirm: true, sent
// after the Update modal) switches the stored channel.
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
		Confirm bool   `json:"confirm"`
	}
	if err := readJSON(r, &req, 4096); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if req.Channel != "stable" && req.Channel != "prerelease" {
		writeErr(w, 400, errors.New(`channel must be "stable" or "prerelease"`))
		return
	}
	releases, err := fetchUpdateReleases(r.Context())
	if err != nil {
		writeErr(w, 502, errors.New("could not check for updates: "+err.Error()))
		return
	}
	savedChannel := effectiveUpdateChannel(cfg.UpdateChannel)
	switching := req.Channel != savedChannel
	if req.Confirm && cfg.UpdateChannel != req.Channel {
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
	if req.Confirm {
		savedChannel = req.Channel
	}
	command := "bonghos update"
	if switching {
		if req.Channel == "prerelease" {
			command += " --prerelease"
		} else {
			command += " --stable"
		}
	}
	out := map[string]any{
		"current": current, "channel": req.Channel, "saved_channel": savedChannel,
		"update_available": false, "update_command": command,
	}
	if best, ok := selectWebUpdate(releases, current, req.Channel); ok {
		notes := strings.TrimSpace(best.Body)
		if len(notes) > 4000 {
			notes = notes[:4000]
			for !utf8.ValidString(notes) {
				notes = notes[:len(notes)-1]
			}
			notes += "…"
		}
		out["update_available"] = true
		out["available"] = best.Tag
		out["prerelease"] = best.Prerelease
		out["notes"] = notes
		out["release_url"] = best.HTMLURL
	}
	writeJSON(w, 200, out)
}

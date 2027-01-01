package app

import (
	"context"
	"errors"
	"net/http"
	"runtime"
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

// checkUpdateAsset is replaceable in tests.
var checkUpdateAsset = func(ctx context.Context, tag, name string) (bool, error) {
	return updatecheck.HasAsset(ctx, Version, tag, name)
}

// platformUpdateAsset names the release asset this panel's platform
// installs from, mirroring the CLI updater. "" means this platform has
// no release asset, so no release can be offered.
func platformUpdateAsset(tag string) string {
	switch runtime.GOOS {
	case "windows":
		return "Bonghos-" + tag + "-windows-amd64.zip"
	case "linux":
		return "bonghos-linux-" + runtime.GOARCH
	default:
		return ""
	}
}

// selectWebUpdateWithAsset picks the newest channel upgrade that
// actually publishes this platform's asset. Without it the panel
// offered e.g. a Linux-only stable release to Windows installs, whose
// updater then found no package. Releases without the asset are
// skipped in favour of older ones that have it, like the CLI.
func selectWebUpdateWithAsset(ctx context.Context, list []updateRelease, current, channel string, assetName func(tag string) string) (updateRelease, bool, error) {
	for {
		release, found := selectWebUpdate(list, current, channel)
		if !found {
			return release, false, nil
		}
		name := assetName(release.Tag)
		if name == "" {
			return release, false, nil
		}
		ok, err := checkUpdateAsset(ctx, release.Tag, name)
		if err != nil {
			return release, false, err
		}
		if ok {
			return release, true, nil
		}
		next := make([]updateRelease, 0, len(list)-1)
		for _, r := range list {
			if r.Tag != release.Tag {
				next = append(next, r)
			}
		}
		list = next
	}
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
// POST (check GitHub releases on the selected channel). The panel never
// persists the channel: confirming only shows the host command (with an
// explicit --stable/--prerelease flag when switching), and the CLI
// records the switch after the update actually succeeds. Persisting on
// confirm switched the channel even when the command was never run.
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
	if isReadMethod(r) {
		writeJSON(w, 200, map[string]any{
			"current": current, "channel": effectiveUpdateChannel(cfg.UpdateChannel),
		})
		return
	}
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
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
	best, ok, err := selectWebUpdateWithAsset(r.Context(), releases, current, req.Channel, platformUpdateAsset)
	if err != nil {
		writeErr(w, 502, errors.New("could not check for updates: "+err.Error()))
		return
	}
	if ok {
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

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/mod/semver"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
)

var releasesAPI = "https://api.github.com/repos/Chansovisoth/Bonghos/releases?per_page=30"

type updateRelease struct {
	Tag        string `json:"tag_name"`
	Body       string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	HTMLURL    string `json:"html_url"`
}

// Release list cache: GitHub allows 60 unauthenticated requests/hour/IP,
// so repeat checks reuse a fresh copy, revalidate with ETag (304s do not
// count against the limit), and fall back to the stale copy on 403/429.
var updateCache struct {
	sync.Mutex
	etag      string
	releases  []updateRelease
	fetchedAt time.Time
}

const updateCacheFresh = 10 * time.Minute

func rateLimitError(res *http.Response) error {
	if secs, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && secs > 0 {
		return fmt.Errorf("GitHub rate limit reached; try again after %s", time.Now().Add(time.Duration(secs)*time.Second).Format("15:04"))
	}
	if reset, err := strconv.ParseInt(res.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && reset > 0 {
		return fmt.Errorf("GitHub rate limit reached; try again after %s", time.Unix(reset, 0).Local().Format("15:04"))
	}
	return errors.New("GitHub rate limit reached; try again later")
}

// fetchUpdateReleases is replaceable in tests.
var fetchUpdateReleases = func(ctx context.Context) ([]updateRelease, error) {
	updateCache.Lock()
	defer updateCache.Unlock()
	if updateCache.releases != nil && time.Since(updateCache.fetchedAt) < updateCacheFresh {
		return updateCache.releases, nil
	}
	client := &http.Client{Timeout: 30 * time.Second}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, releasesAPI, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "Bonghos/"+Version)
		if updateCache.etag != "" {
			req.Header.Set("If-None-Match", updateCache.etag)
		}
		res, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if res.StatusCode != http.StatusOK {
			res.Body.Close()
		}
		switch {
		case res.StatusCode == http.StatusNotModified && updateCache.releases != nil:
			updateCache.fetchedAt = time.Now()
			return updateCache.releases, nil
		case res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusTooManyRequests:
			if updateCache.releases != nil {
				return updateCache.releases, nil
			}
			return nil, rateLimitError(res)
		case res.StatusCode >= 500:
			lastErr = errors.New("release check failed: " + res.Status)
			continue
		case res.StatusCode != http.StatusOK:
			return nil, errors.New("release check failed: " + res.Status)
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, (4<<20)+1))
		res.Body.Close()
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
		updateCache.etag = res.Header.Get("ETag")
		updateCache.releases = list
		updateCache.fetchedAt = time.Now()
		return list, nil
	}
	if updateCache.releases != nil {
		return updateCache.releases, nil
	}
	return nil, lastErr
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
		if channel != "prerelease" && (release.Prerelease || semver.Prerelease(release.Tag) != "") {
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

package app

import (
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

const hytaleAuthRequired = "required"
const hytaleAuthReady = "authenticated"
const hytaleAuthUpdateError = "Sign in to Hytale in Console before downloading updates."

// hytaleAuthRefreshInterval bounds how stale the reported auth status may
// get. Hytale refreshes its session about hourly; re-asking for the status
// a few times per refresh cycle catches a rejected token even when the
// failure line was missed or rotated out of console history.
const hytaleAuthRefreshInterval = 15 * time.Minute

func hytaleUpdateNeedsAuth(line string) bool {
	return strings.Contains(line, "Cannot check for updates - server is not authenticated.")
}

func parseHytaleAuth(line string) string {
	line = strings.TrimSpace(line)
	switch {
	case line == "Token Source: Not authenticated",
		strings.Contains(line, "[HytaleServer] No server tokens configured."),
		hytaleUpdateNeedsAuth(line),
		// Definitive auth loss: a rejected refresh token while restoring
		// stored credentials, every refresh path failing on a live
		// session, invalid startup tokens, or an explicit logout. A
		// single "OAuth token refresh failed" is not final, because
		// Hytale retries through another path and logs the outcome.
		strings.Contains(line, "[ServerAuthManager] Failed to restore session from stored credentials"),
		strings.Contains(line, "[ServerAuthManager] All refresh attempts failed."),
		strings.Contains(line, "[ServerAuthManager] Token validation failed. Server starting unauthenticated."),
		strings.Contains(line, "[ServerAuthManager] Server logged out"),
		strings.Contains(line, "invalid_grant") && strings.Contains(strings.ToLower(line), "refresh token"):
		return hytaleAuthRequired
	case line == "Token Source: OAuth Device", line == "Token Source: OAuth Store",
		strings.Contains(line, "[ServerAuthManager] Authentication successful!"),
		strings.Contains(line, "[ServerAuthManager] Session restored from stored credentials"),
		strings.Contains(line, "[ServerAuthManager] Game session refresh successful"),
		strings.Contains(line, "[ServerAuthManager] New game session created via OAuth refresh"):
		return hytaleAuthReady
	default:
		return ""
	}
}

func (r *Runner) hytaleAuthForRun(runtime *supervisor.PersistedState) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if runtime != nil && runtime.StartedAt == r.hytaleAuthRun {
		return r.hytaleAuth
	}
	return ""
}

func (r *Runner) observeHytaleAuth(line string, live bool) {
	auth := parseHytaleAuth(line)
	if auth == "" {
		return
	}
	_, runtime := r.State()
	if runtime == nil || runtime.StartedAt == "" {
		return
	}
	r.mu.Lock()
	changed := r.hytaleAuthRun != runtime.StartedAt || r.hytaleAuth != auth
	r.hytaleAuthRun, r.hytaleAuth = runtime.StartedAt, auth
	if live {
		// A live result is as fresh as a probe; the next refresh is due
		// one interval from now. Replayed history proves nothing about
		// the current token, so it leaves the probe due on attach.
		r.hytaleAuthProbeRun, r.hytaleAuthProbeAt = runtime.StartedAt, time.Now()
	}
	clearUpdateError := auth == hytaleAuthReady && r.hytaleUpdate.Error == hytaleAuthUpdateError
	if clearUpdateError {
		r.hytaleUpdate = hytaleUpdateStatus{}
	}
	r.mu.Unlock()
	if live && changed {
		r.publishHytaleAuth(auth)
	}
	if live && clearUpdateError {
		r.publishHytaleUpdate(hytaleUpdateStatus{})
	}
}

func (r *Runner) publishHytaleAuth(auth string) {
	r.app.Hub.Broadcast("servers", "hytale_auth", map[string]any{"server_id": r.id, "auth": auth})
}

// hytaleAuthProbeDue reports whether the auth status for this run is
// unknown or older than the refresh interval.
func hytaleAuthProbeDue(probeRun, authRun, auth string, probeAt, now time.Time, startedAt string) bool {
	if startedAt == "" {
		return false
	}
	fresh := !probeAt.IsZero() && now.Sub(probeAt) < hytaleAuthRefreshInterval
	if fresh && (probeRun == startedAt || (authRun == startedAt && auth != "")) {
		return false
	}
	return true
}

// A long-running server's recent console history may omit its sign-in lines,
// and a token can be rejected long after sign-in. Ask Hytale for its auth
// status when the panel attaches without a known result for this run, and
// again whenever the last known result goes stale.
func (r *Runner) probeHytaleAuth(state string, runtime *supervisor.PersistedState) {
	if state != "running" || runtime == nil || runtime.StartedAt == "" {
		return
	}
	r.mu.Lock()
	if r.console == nil || !hytaleAuthProbeDue(r.hytaleAuthProbeRun, r.hytaleAuthRun,
		r.hytaleAuth, r.hytaleAuthProbeAt, time.Now(), runtime.StartedAt) {
		r.mu.Unlock()
		return
	}
	r.hytaleAuthProbeRun, r.hytaleAuthProbeAt = runtime.StartedAt, time.Now()
	r.mu.Unlock()
	_ = r.request("command", "auth status", "", 4*time.Second)
}

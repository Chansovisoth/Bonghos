package app

import (
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

const hytaleAuthRequired = "required"
const hytaleAuthReady = "authenticated"
const hytaleAuthUpdateError = "Sign in to Hytale in Console before downloading updates."

func hytaleUpdateNeedsAuth(line string) bool {
	return strings.Contains(line, "Cannot check for updates - server is not authenticated.")
}

func parseHytaleAuth(line string) string {
	line = strings.TrimSpace(line)
	switch {
	case line == "Token Source: Not authenticated",
		strings.Contains(line, "[HytaleServer] No server tokens configured."),
		hytaleUpdateNeedsAuth(line):
		return hytaleAuthRequired
	case line == "Token Source: OAuth Device", line == "Token Source: OAuth Store",
		strings.Contains(line, "[ServerAuthManager] Authentication successful!"):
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

// A long-running server's recent console history may omit its sign-in lines.
// Ask Hytale once if the panel attaches without a known result for this run.
func (r *Runner) probeHytaleAuth(state string, runtime *supervisor.PersistedState) {
	if state != "running" || runtime == nil || runtime.StartedAt == "" {
		return
	}
	r.mu.Lock()
	if r.console == nil || r.hytaleAuthProbeRun == runtime.StartedAt ||
		(r.hytaleAuthRun == runtime.StartedAt && r.hytaleAuth != "") {
		r.mu.Unlock()
		return
	}
	r.hytaleAuthProbeRun = runtime.StartedAt
	r.mu.Unlock()
	_ = r.request("command", "auth status", "", 4*time.Second)
}

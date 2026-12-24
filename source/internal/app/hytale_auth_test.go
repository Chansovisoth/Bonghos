package app

import (
	"testing"
	"time"
)

func TestParseHytaleAuth(t *testing.T) {
	for _, tc := range []struct{ line, want string }{
		{"[ServerAuthManager] No server tokens configured. Use /auth login to authenticate", ""},
		{"[HytaleServer] No server tokens configured. Use /auth login to authenticate.", hytaleAuthRequired},
		{"[ServerAuthManager] Authentication successful! Mode: OAUTH_STORE", hytaleAuthReady},
		{"Connection Auth: Authenticated (mTLS + JWT)", ""},
		{"Token Source: Not authenticated", hytaleAuthRequired},
		{"Token Source: OAuth Device", hytaleAuthReady},
		// A rejected refresh token must not leave a stale "authenticated"
		// status behind, whether it happens while restoring stored
		// credentials at startup or refreshing a live session.
		{"[ServerAuthManager] Failed to restore session from stored credentials", hytaleAuthRequired},
		{"[ServerAuthManager] All refresh attempts failed. Server may lose authentication.", hytaleAuthRequired},
		{"[ServerAuthManager] Token validation failed. Server starting unauthenticated. Use /auth login to authenticate.", hytaleAuthRequired},
		{"[ServerAuthManager] Server logged out", hytaleAuthRequired},
		{`invalid_grant: The refresh token expired.`, hytaleAuthRequired},
		// A single failed refresh is not final: Hytale retries through
		// OAuth and logs the outcome above.
		{"[ServerAuthManager] OAuth token refresh failed", ""},
		{"[ServerAuthManager] Game session refresh failed, attempting OAuth refresh...", ""},
		// Successful refreshes restore a ready status after an earlier failure.
		{"[ServerAuthManager] Game session refresh successful", hytaleAuthReady},
		{"[ServerAuthManager] New game session created via OAuth refresh", hytaleAuthReady},
		{"[ServerAuthManager] Session restored from stored credentials", hytaleAuthReady},
		{"Downloading: no", ""},
	} {
		if got := parseHytaleAuth(tc.line); got != tc.want {
			t.Errorf("%q returned %q, want %q", tc.line, got, tc.want)
		}
	}
}

func TestHytaleUnauthenticatedDownloadStopsProgressPolling(t *testing.T) {
	r := &Runner{}
	r.observeHytaleUpdate("[CommandManager] Console executed command: update download", false)
	r.observeHytaleUpdate(`Cannot check for updates - server is not authenticated. Use "/auth login" first.`, false)
	r.observeHytaleUpdate("Downloading: no", false)
	if got := r.hytaleUpdate; got.Stage != "failed" || got.Error != hytaleAuthUpdateError {
		t.Fatalf("rejected download still active: %+v", got)
	}
}

// Auth status must be refreshed periodically, not only probed once per
// run: a token rejected while the panel was detached (or whose log line
// rotated out of console history) would otherwise stay "authenticated".
func TestHytaleAuthProbeDue(t *testing.T) {
	now := time.Date(2026, 12, 24, 22, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name                    string
		probeRun, authRun, auth string
		probeAt                 time.Time
		want                    bool
	}{
		{"unknown status, never probed", "", "", "", time.Time{}, true},
		{"unknown status, probed recently", "run", "", "", now.Add(-time.Minute), false},
		{"unknown status, probe went stale", "run", "", "", now.Add(-time.Hour), true},
		{"ready status observed recently", "", "run", hytaleAuthReady, now.Add(-time.Minute), false},
		{"ready status went stale", "run", "run", hytaleAuthReady, now.Add(-time.Hour), true},
		{"new run", "old", "old", hytaleAuthReady, now.Add(-time.Minute), true},
	} {
		if got := hytaleAuthProbeDue(tc.probeRun, tc.authRun, tc.auth, tc.probeAt, now, "run"); got != tc.want {
			t.Errorf("%s: due = %v, want %v", tc.name, got, tc.want)
		}
	}
	if hytaleAuthProbeDue("", "", "", time.Time{}, now, "") {
		t.Error("probe due without a run")
	}
}

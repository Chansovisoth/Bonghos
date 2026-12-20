package app

import "testing"

func TestParseHytaleAuth(t *testing.T) {
	for _, tc := range []struct{ line, want string }{
		{"[ServerAuthManager] No server tokens configured. Use /auth login to authenticate", ""},
		{"[HytaleServer] No server tokens configured. Use /auth login to authenticate.", hytaleAuthRequired},
		{"[ServerAuthManager] Authentication successful! Mode: OAUTH_STORE", hytaleAuthReady},
		{"Connection Auth: Authenticated (mTLS + JWT)", ""},
		{"Token Source: Not authenticated", hytaleAuthRequired},
		{"Token Source: OAuth Device", hytaleAuthReady},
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

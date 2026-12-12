package app

import "testing"

func TestHytaleUpdateProgressFromGameConsole(t *testing.T) {
	r := &Runner{}
	for _, line := range []string{
		"[2026/12/11 14:47:59 INFO] [UpdateModule] Update available: 0.8.1 (current: 0.7.7)",
		"[2026/12/11 14:48:15 INFO] [CommandManager] Player executed command: update download",
		"Staged: none",
		"Downloading: 85% (1.3 GiB / 1.6 GiB) ETA: 1min 44sec",
	} {
		r.observeHytaleUpdate(line, false)
	}
	got := r.hytaleUpdate
	if got.Stage != "downloading" || got.Percent != 85 || got.Version != "0.8.1" || got.Downloaded == 0 || got.Total <= got.Downloaded {
		t.Fatalf("Hytale progress: %+v", got)
	}
	r.observeHytaleUpdate("[2026/12/11 15:00:50 INFO] [UpdateService] Update 0.8.1 downloaded and extracted to staging", false)
	if r.hytaleUpdate.Stage != "staged" || r.hytaleUpdate.Version != "0.8.1" {
		t.Fatalf("Hytale stage: %+v", r.hytaleUpdate)
	}
	for _, line := range []string{"Applying update 0.8.1...", "[bonghos] Installing staged Hytale update",
		"[bonghos] Hytale update installed", "Hytale Server Booted"} {
		r.observeHytaleUpdate(line, false)
	}
	if r.hytaleUpdate.Stage != "completed" {
		t.Fatalf("Hytale completion: %+v", r.hytaleUpdate)
	}
}

func TestHytaleUpdateCancellationFromConsole(t *testing.T) {
	for _, tc := range []struct {
		stage string
		line  string
		want  string
	}{
		{"downloading", "Download cancelled.", "cancelled"},
		{"staged", "Staged update 0.8.1 has been cancelled and deleted.", "cancelled"},
		{"downloading", "No download in progress and no staged update to cancel.", "cancelled"},
		{"cancelled", "[UpdateService] Failed to download: interrupted", "cancelled"},
		{"applying_update", "Download cancelled.", "applying_update"},
	} {
		r := &Runner{hytaleUpdate: hytaleUpdateStatus{Stage: tc.stage}}
		r.observeHytaleUpdate(tc.line, false)
		if got := r.hytaleUpdate.Stage; got != tc.want {
			t.Errorf("stage %q with %q: got %q, want %q", tc.stage, tc.line, got, tc.want)
		}
	}
}

func TestHytaleCheckResults(t *testing.T) {
	for _, tc := range []struct {
		line, stage, version string
	}{
		{"Update available: 0.8.1 (current: 0.7.7)", "available", "0.8.1"},
		{"Already running the latest version: 0.8.1", "up_to_date", "0.8.1"},
		{"Already running the latest version.", "up_to_date", ""},
		{"Failed to check for updates. See server logs for details.", "check_failed", ""},
		{"Update commands are disabled by the server host.", "check_failed", ""},
		{"Latest: 0.8.1 available", "", ""},
		{"[UpdateModule] Update available: 0.8.1 (current: 0.7.7)", "", ""},
	} {
		got := parseHytaleUpdateCheck(tc.line)
		if got.Stage != tc.stage || got.Version != tc.version {
			t.Errorf("%q: got %q %q, want %q %q", tc.line, got.Stage, got.Version, tc.stage, tc.version)
		}
	}
}

func TestHytaleNoDownloadWhenUpToDate(t *testing.T) {
	r := &Runner{hytaleUpdate: hytaleUpdateStatus{Stage: "downloading", Version: "0.8.1"}}
	r.observeHytaleUpdate("Already running the latest version: 0.7.7", false)
	if r.hytaleUpdate.Stage != "downloading" {
		t.Fatal("a version check interrupted an active download")
	}
	r.observeHytaleUpdate("Already running the latest version.", false)
	if r.hytaleUpdate.Stage != "up_to_date" || r.hytaleUpdate.Version != "" {
		t.Fatalf("up-to-date download response left stale progress: %+v", r.hytaleUpdate)
	}
}

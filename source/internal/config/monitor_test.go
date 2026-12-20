package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWebMonitorOnlyConfig(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, DirConfig), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := Default()
	if cfg.WebMonitorOnly {
		t.Fatal("monitoring mode must be explicitly enabled")
	}
	cfg.WebMonitorOnly = true
	if err := Save(home, cfg); err != nil {
		t.Fatal(err)
	}
	if cfg, err := Load(home); err != nil || !cfg.WebMonitorOnly {
		t.Fatalf("lost host restriction: %v", err)
	}
	for _, raw := range []string{"web_monitor_only = maybe", "web_monitor_only = true\nweb_monitor_only = false"} {
		if err := os.WriteFile(filepath.Join(home, FileConfig), []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(home); err == nil {
			t.Fatal("ambiguous host policy accepted")
		}
	}
}

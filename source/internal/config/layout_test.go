package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitHomeProtectsLegacyBackupDirectory(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, DirBackups)
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "legacy.tar.zst")
	if err := os.WriteFile(archive, []byte("existing backup"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := InitHome(home); err != nil {
		t.Fatal(err)
	}
	dir, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	if dir.Mode().Perm() != 0o700 {
		t.Fatalf("backup directory mode is %o", dir.Mode().Perm())
	}
	data, err := os.ReadFile(archive)
	if err != nil || string(data) != "existing backup" {
		t.Fatalf("legacy archive changed: %q %v", data, err)
	}
}

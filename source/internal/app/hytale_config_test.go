package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestInsertHytaleBackupArgs(t *testing.T) {
	args := []string{"java", "-jar", "HytaleServer.jar", "--assets", "Assets.zip", "--bind", "0.0.0.0:5520", "--accept-early-plugins"}
	got := insertHytaleBackupArgs(args, "/private/backups")
	want := []string{"java", "-jar", "HytaleServer.jar", "--assets", "Assets.zip",
		"--backup", "--backup-dir", "/private/backups", "--backup-frequency", "30",
		"--bind", "0.0.0.0:5520", "--accept-early-plugins"}
	if !slices.Equal(got, want) {
		t.Fatalf("backup args = %#v", got)
	}
}

func TestHytaleWorldConfigFiles(t *testing.T) {
	dir := t.TempDir()
	for _, world := range []string{"default", "creative"} {
		path := filepath.Join(dir, "Server", "universe", "worlds", world)
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "config.json"), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A world folder without a config yet is skipped.
	if err := os.MkdirAll(filepath.Join(dir, "Server", "universe", "worlds", "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	got := hytaleWorldConfigFiles(dir, "Server/config.json")
	want := []string{
		"Server/universe/worlds/creative/config.json",
		"Server/universe/worlds/default/config.json",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("world configs = %#v", got)
	}
	if got := hytaleWorldConfigFiles(dir, "config.json"); len(got) != 0 {
		t.Fatalf("flat layout world configs = %#v", got)
	}
}

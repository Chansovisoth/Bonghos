package backup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/game"
)

// A3: a scoped archive must never full-replacement restore, and an
// omitted scope derives from the archive type.
func TestScopedArchiveCannotFullRestore(t *testing.T) {
	m, target, root := scopeFixture(t, game.VanillaJava, map[string]string{
		"server.properties": "level-name=world\n",
		"world/level.dat":   "world-data",
		"server.jar":        "jar",
		"config/app.toml":   "x=1\n",
	})
	rec, err := m.Create(target, TypeConfig, "offline", "manual", 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.RestoreMode(t.Context(), rec, target, ScopeFull, ModeReplacement); err == nil {
		t.Error("config archive accepted a full_server replacement restore")
	}
	for _, keep := range []string{"world/level.dat", "server.jar"} {
		if _, err := os.Stat(filepath.Join(root, keep)); err != nil {
			t.Errorf("%s removed by rejected restore: %v", keep, err)
		}
	}
	// Omitted scope derives configuration_only, not full_server.
	res, err := m.RestoreMode(t.Context(), rec, target, "", ModeReplacement)
	if err != nil {
		t.Fatal(err)
	}
	if res.Scope != ScopeConfig {
		t.Errorf("omitted scope resolved to %q, want %q", res.Scope, ScopeConfig)
	}
	if _, err := os.Stat(filepath.Join(root, "world/level.dat")); err != nil {
		t.Errorf("world removed by derived-scope restore: %v", err)
	}
	// World archive cannot restore configuration scope either.
	wrec, err := m.Create(target, TypeWorld, "offline", "manual", 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.RestoreMode(t.Context(), wrec, target, ScopeConfig, ModeReplacement); err == nil {
		t.Error("world archive accepted a configuration_only replacement restore")
	}
	if _, err := m.RestoreMode(t.Context(), wrec, target, ScopeFull, ModeMerge); err == nil {
		t.Error("world archive accepted a full_server merge restore")
	}
}

// A2: an online Bedrock snapshot captures only the active level;
// replacement restore must not erase inactive levels.
func TestBedrockOnlineRestoreKeepsInactiveWorlds(t *testing.T) {
	m, target, root := scopeFixture(t, game.Bedrock, map[string]string{
		"server.properties":             "level-name=Active\n",
		"worlds/Active/level.dat":       "live",
		"worlds/Inactive/level.dat":     "inactive-data",
		"worlds/Inactive/db/000001.log": "inactive-log",
		"bedrock_server":                "binary",
	})
	snapshot := t.TempDir()
	snapFile := filepath.Join(snapshot, "worlds", "Active", "level.dat")
	if err := os.MkdirAll(filepath.Dir(snapFile), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(snapFile, []byte("snap"), 0o640); err != nil {
		t.Fatal(err)
	}
	m.BedrockSnapshot = snapshot
	rec, err := m.Create(target, TypeFull, "online", "manual", 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.BedrockSnapshot = ""
	// A level created after the backup must also survive.
	extra := filepath.Join(root, "worlds", "Later", "level.dat")
	if err := os.MkdirAll(filepath.Dir(extra), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(extra, []byte("later"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := m.RestoreMode(t.Context(), rec, target, ScopeFull, ModeReplacement); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "worlds/Active/level.dat")); string(data) != "snap" {
		t.Errorf("active level = %q, want snapshot", data)
	}
	for path, want := range map[string]string{
		"worlds/Inactive/level.dat":     "inactive-data",
		"worlds/Inactive/db/000001.log": "inactive-log",
		"worlds/Later/level.dat":        "later",
	} {
		data, err := os.ReadFile(filepath.Join(root, path))
		if err != nil || string(data) != want {
			t.Errorf("%s = %q, %v; want %q", path, data, err, want)
		}
	}
}

func TestBedrockOnlineRestoreReservedLevelName(t *testing.T) {
	m, target, root := scopeFixture(t, game.Bedrock, map[string]string{
		"server.properties":                      "level-name=.bonghos-restore-test\n",
		"worlds/.bonghos-restore-test/level.dat": "live",
		"worlds/Other/level.dat":                 "other",
	})
	snapshot := t.TempDir()
	snapFile := filepath.Join(snapshot, "worlds", ".bonghos-restore-test", "level.dat")
	if err := os.MkdirAll(filepath.Dir(snapFile), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(snapFile, []byte("snap"), 0o640); err != nil {
		t.Fatal(err)
	}
	m.BedrockSnapshot = snapshot
	rec, err := m.Create(target, TypeWorld, "online", "manual", 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.BedrockSnapshot = ""
	if _, err := m.RestoreMode(t.Context(), rec, target, ScopeWorld, ModeReplacement); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "worlds/.bonghos-restore-test/level.dat")); string(data) != "snap" {
		t.Errorf("reserved-name level = %q", data)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "worlds/Other/level.dat")); string(data) != "other" {
		t.Errorf("other level = %q", data)
	}
}

package backup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/game"
)

// Online Bedrock world backup archives the save-hold snapshot (truncated
// copies), never the live worlds/ tree that keeps changing.
func TestBedrockSnapshotBackupUsesSnapshotNotLiveWorld(t *testing.T) {
	m, target, root := scopeFixture(t, game.Bedrock, map[string]string{
		"server.properties":                  "level-name=Bedrock level\n",
		"worlds/Bedrock level/level.dat":     "live-grown-content",
		"worlds/Bedrock level/db/000003.log": "live-log-growth",
		"worlds/Bedrock level/unlisted.tmp":  "not in save list",
	})
	snapshot := t.TempDir()
	for rel, body := range map[string]string{
		"worlds/Bedrock level/level.dat":     "snap!",
		"worlds/Bedrock level/db/000003.log": "snap-log",
	} {
		full := filepath.Join(snapshot, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	m.BedrockSnapshot = snapshot
	rec, err := m.Create(target, TypeWorld, "online", "manual", 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rec.ConsistencyMode != "online" {
		t.Errorf("mode = %q", rec.ConsistencyMode)
	}
	// Restore into the same root after mutating live files: snapshot wins,
	// unlisted live file is removed by replacement semantics.
	if err := os.WriteFile(filepath.Join(root, "worlds/Bedrock level/level.dat"), []byte("changed"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := m.RestoreMode(t.Context(), rec, target, ScopeWorld, ModeReplacement); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, "worlds/Bedrock level/level.dat"))
	if string(data) != "snap!" {
		t.Errorf("restored level.dat = %q, want snapshot copy", data)
	}
	if _, err := os.Stat(filepath.Join(root, "worlds/Bedrock level/unlisted.tmp")); !os.IsNotExist(err) {
		t.Error("unlisted live file was archived")
	}
	// Snapshot scope is world/full online Bedrock only.
	m2, target2, _ := scopeFixture(t, game.Bedrock, map[string]string{
		"server.properties":              "level-name=Bedrock level\n",
		"worlds/Bedrock level/level.dat": "x",
	})
	m2.BedrockSnapshot = snapshot
	if _, err := m2.Create(target2, TypeConfig, "online", "manual", 0, nil, nil, nil); err == nil {
		t.Error("config backup accepted a world snapshot")
	}
}

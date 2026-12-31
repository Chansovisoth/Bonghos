package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/database"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
)

func scopeFixture(t *testing.T, serverType string, files map[string]string) (*Manager, *instance.Instance, string) {
	t.Helper()
	home := t.TempDir()
	if err := config.InitHome(home); err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(home, config.FileDatabase))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	target := &instance.Instance{Slug: "scope", DisplayName: "Scope",
		ServerType: serverType, SourceType: "existing-directory"}
	if err := (&instance.Store{DB: db}).Create(target); err != nil {
		t.Fatal(err)
	}
	root := target.AbsoluteDir(home)
	for path, body := range files {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	return &Manager{Home: home, DB: db}, target, root
}

func TestWorldBackupScopeAndRestoreModes(t *testing.T) {
	m, target, root := scopeFixture(t, game.VanillaJava, map[string]string{
		"server.properties":       "level-name=world\nrcon.password=x\n",
		"world/level.dat":         "overworld",
		"world/session.lock":      "lock",
		"world/playerdata/a.dat":  "player",
		"world_nether/level.dat":  "nether",
		"world_the_end/level.dat": "end",
		"world_backup_old/x":      "unrelated",
	})
	rec, err := m.Create(target, TypeWorld, "offline", "manual", 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.SecretBearing {
		t.Error("world backup containing server.properties must be secret-bearing")
	}
	preview, err := m.StoredPreview(rec)
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, e := range preview.Entries {
		paths[e.Path] = true
	}
	for _, want := range []string{"world", "world_nether", "world_the_end"} {
		if !paths[want] {
			t.Errorf("world backup missing %s: %v", want, paths)
		}
	}
	if paths["world_backup_old"] {
		t.Error("world backup must not prefix-match world_backup_old")
	}

	// Mutate: stale extra file inside world, changed nether.
	if err := os.WriteFile(filepath.Join(root, "world", "extra.dat"), []byte("extra"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "world_nether", "level.dat"), []byte("changed"), 0o640); err != nil {
		t.Fatal(err)
	}
	// Merge-restore keeps the extra file, restores archived content.
	res, err := m.RestoreMode(context.Background(), rec, target, ScopeWorld, ModeMerge)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != ModeMerge {
		t.Errorf("mode = %q", res.Mode)
	}
	if _, err := os.Stat(filepath.Join(root, "world", "extra.dat")); err != nil {
		t.Errorf("merge-restore must keep extra files: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "world_nether", "level.dat")); string(data) != "nether" {
		t.Errorf("merge-restore nether = %q", data)
	}
	if _, err := os.Stat(filepath.Join(root, "world", "session.lock")); !os.IsNotExist(err) {
		t.Error("session.lock must not be archived/restored")
	}
	// Replacement-restore removes the extra file (whole scope swap).
	if _, err := m.RestoreMode(context.Background(), rec, target, ScopeWorld, ModeReplacement); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "world", "extra.dat")); !os.IsNotExist(err) {
		t.Error("replacement-restore must remove stale files in scope")
	}
	if _, err := os.Stat(filepath.Join(root, "world_backup_old", "x")); err != nil {
		t.Errorf("unrelated folder must survive replacement: %v", err)
	}
}

func TestBedrockConfigScopeIncludesKeysConfigDevPacks(t *testing.T) {
	m, target, _ := scopeFixture(t, game.Bedrock, map[string]string{
		"server.properties":                    "server-name=x\n",
		"allowlist.json":                       "[]",
		"permissions.json":                     "[]",
		"keys/identity.key":                    "key",
		"config/default/secrets.json":          "{}",
		"development_behavior_packs/pack.json": "{}",
		"development_resource_packs/pack.json": "{}",
		"worlds/world/level.dat":               "world",
	})
	rec, err := m.Create(target, TypeConfig, "offline", "manual", 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.SecretBearing {
		t.Error("bedrock config backup with keys/config must be secret-bearing")
	}
	preview, err := m.StoredPreview(rec)
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, e := range preview.Entries {
		paths[e.Path] = true
	}
	for _, want := range []string{"keys", "config", "development_behavior_packs", "development_resource_packs"} {
		if !paths[want] {
			t.Errorf("bedrock config backup missing %s: %v", want, paths)
		}
	}
	if paths["worlds"] {
		t.Error("config backup must not include worlds")
	}
}

func TestPaperCustomWorldRestoreAfterDeclarationRemoved(t *testing.T) {
	for _, mode := range []string{ModeReplacement, ModeMerge} {
		t.Run(mode, func(t *testing.T) {
			m, target, root := scopeFixture(t, game.PaperJava, map[string]string{
				"server.properties":     "level-name=world\n",
				"bukkit.yml":            "worlds:\n  creative:\n    generator: VoidGen\n",
				"world/level.dat":       "overworld",
				"creative/level.dat":    "creative-world",
				"creative/region/r.mca": "region",
			})
			rec, err := m.Create(target, TypeWorld, "offline", "manual", 0, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			// Declaration removed and destination directory deleted.
			if err := os.WriteFile(filepath.Join(root, "bukkit.yml"), []byte("settings:\n  allow-end: true\n"), 0o640); err != nil {
				t.Fatal(err)
			}
			if err := os.RemoveAll(filepath.Join(root, "creative")); err != nil {
				t.Fatal(err)
			}
			if _, err := m.RestoreMode(context.Background(), rec, target, ScopeWorld, mode); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(root, "creative", "level.dat"))
			if err != nil {
				t.Fatalf("custom world omitted on %s restore: %v", mode, err)
			}
			if string(data) != "creative-world" {
				t.Errorf("creative level = %q", data)
			}
			if _, err := os.Stat(filepath.Join(root, "creative", "region", "r.mca")); err != nil {
				t.Errorf("custom world region missing: %v", err)
			}
		})
	}
}

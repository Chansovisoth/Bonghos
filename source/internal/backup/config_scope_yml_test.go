package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/game"
)

// Java config scope covers YAML server config and plugins/, for both
// backup creation and replacement-restore (stale plugin files removed,
// merge keeps them).
func TestJavaConfigScopeIncludesYmlAndPlugins(t *testing.T) {
	m, target, root := scopeFixture(t, game.VanillaJava, map[string]string{
		"server.properties":             "level-name=world\n",
		"bukkit.yml":                    "settings: {}\n",
		"paper-global.yml":              "proxies: {}\n",
		"plugins/Essentials.jar":        "jar",
		"plugins/Essentials/config.yml": "kits: {}\n",
		"world/level.dat":               "world",
	})
	rec, err := m.Create(target, TypeConfig, "offline", "manual", 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Mutate live config, add stale plugin, then replacement-restore.
	for path, body := range map[string]string{
		"bukkit.yml":             "changed: true\n",
		"plugins/Stale.jar":      "stale",
		"plugins/Essentials.jar": "changed jar",
		"world/level.dat":        "live world must survive config restore",
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.RestoreMode(context.Background(), rec, target, ScopeConfig, ModeReplacement); err != nil {
		t.Fatal(err)
	}
	if body, _ := os.ReadFile(filepath.Join(root, "bukkit.yml")); string(body) != "settings: {}\n" {
		t.Fatalf("bukkit.yml not restored: %q", body)
	}
	if body, _ := os.ReadFile(filepath.Join(root, "plugins/Essentials.jar")); string(body) != "jar" {
		t.Fatalf("plugin jar not restored: %q", body)
	}
	if _, err := os.Stat(filepath.Join(root, "plugins/Stale.jar")); !os.IsNotExist(err) {
		t.Fatal("replacement config restore kept stale plugin")
	}
	if body, _ := os.ReadFile(filepath.Join(root, "world/level.dat")); string(body) != "live world must survive config restore" {
		t.Fatalf("config restore touched world: %q", body)
	}
	// Merge-restore keeps extra files by design.
	if err := os.WriteFile(filepath.Join(root, "plugins/Extra.jar"), []byte("extra"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := m.RestoreMode(context.Background(), rec, target, ScopeConfig, ModeMerge); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "plugins/Extra.jar")); err != nil {
		t.Fatal("merge config restore removed extra plugin")
	}
}

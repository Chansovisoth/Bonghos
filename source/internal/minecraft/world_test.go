package minecraft

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestWorldScopeExactSiblingsAndCustom(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"alpha", "alpha_nether", "alpha_the_end",
		"alpha_backup_old", "custom_dim", "unrelated"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		"server.properties": "level-name=alpha\n",
		"bukkit.yml":        "settings:\n  allow-end: true\nworlds:\n  custom_dim:\n    generator: Void\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	scope := WorldScope(root)
	want := []string{"alpha", "alpha_nether", "alpha_the_end", "custom_dim"}
	if !slices.Equal(scope, want) {
		t.Errorf("scope = %v, want %v", scope, want)
	}
}

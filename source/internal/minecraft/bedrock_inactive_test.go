package minecraft

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyInactiveBedrockWorlds(t *testing.T) {
	dir := t.TempDir()
	for rel, body := range map[string]string{
		"worlds/Active/level.dat":       "active-live",
		"worlds/Inactive/level.dat":     "inactive",
		"worlds/Inactive/db/000001.log": "log",
		"worlds/loose.txt":              "loose",
	} {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	dest := t.TempDir()
	if err := CopyInactiveBedrockWorlds(t.Context(), dir, dest, "Active", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "worlds/Active/level.dat")); !os.IsNotExist(err) {
		t.Error("active level copied by inactive copy")
	}
	for rel, want := range map[string]string{
		"worlds/Inactive/level.dat":     "inactive",
		"worlds/Inactive/db/000001.log": "log",
		"worlds/loose.txt":              "loose",
	} {
		data, err := os.ReadFile(filepath.Join(dest, rel))
		if err != nil || string(data) != want {
			t.Errorf("%s = %q, %v", rel, data, err)
		}
	}
}

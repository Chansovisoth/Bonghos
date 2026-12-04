package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyFileKeepsSourceAndRefusesOverwrite(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "dest"), 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "source.txt")
	if err := os.WriteFile(source, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := &Manager{Root: root}
	if err := m.CopyFile("source.txt", "dest/source.txt"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("new source"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.CopyFile("source.txt", "dest/source.txt"); err == nil {
		t.Fatal("copy overwrote an existing destination")
	}
	for path, want := range map[string]string{"source.txt": "new source", "dest/source.txt": "original"} {
		got, err := os.ReadFile(filepath.Join(root, path))
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q, %v, want %q", path, got, err, want)
		}
	}
	if err := m.CopyFile("source.txt", "../outside.txt"); err == nil {
		t.Fatal("copy escaped the project root")
	}
}

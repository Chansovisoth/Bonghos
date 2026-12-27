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

func TestCopyFolderKeepsSourceAndRefusesOverwrite(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "world", "region"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "dest"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "world", "level.dat"), []byte("level"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "world", "region", "r.0.0.mca"), []byte("region"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &Manager{Root: root}
	if err := m.Copy("world", "dest/world"); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"world/level.dat":             "level",
		"dest/world/level.dat":        "level",
		"dest/world/region/r.0.0.mca": "region",
	} {
		got, err := os.ReadFile(filepath.Join(root, path))
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q, %v, want %q", path, got, err, want)
		}
	}
	if err := m.Copy("world", "dest/world"); err == nil {
		t.Fatal("folder copy overwrote an existing destination")
	}
	if err := m.Copy("world", "world/nested"); err == nil {
		t.Fatal("folder copy into itself was allowed")
	}
	if err := m.Copy("world", "../outside"); err == nil {
		t.Fatal("folder copy escaped the project root")
	}
}

func TestCopyTreeReportsProgressWithinLargeFile(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	const size = 2 << 20
	if err := os.WriteFile(filepath.Join(src, "world.dat"), make([]byte, size), 0o600); err != nil {
		t.Fatal(err)
	}
	var copied int64
	var sawPartial bool
	if err := CopyTreeWithProgress(src, dst, func(written int64) {
		copied += written
		sawPartial = sawPartial || (copied > 0 && copied < size)
	}); err != nil {
		t.Fatal(err)
	}
	if copied != size || !sawPartial {
		t.Fatalf("reported %d bytes with partial update %t", copied, sawPartial)
	}
}

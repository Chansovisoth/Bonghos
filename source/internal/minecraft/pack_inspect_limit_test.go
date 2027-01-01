package minecraft

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

// C2: ZIP inspection must run the central-directory preflight (entry
// count / directory size) before archive/zip allocates its file slice,
// using the same limit extraction will enforce.
func TestInspectZipPackPreflightLimit(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "pack.zip")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		entry, _ := w.Create(name)
		_, _ = entry.Write([]byte("x"))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, ok := InspectZipPack(archive, 2); ok {
		t.Fatal("inspection accepted a zip over the entry limit")
	}
	if _, ok := InspectZipPack(archive, 10); !ok {
		t.Fatal("inspection rejected a zip within the entry limit")
	}
}

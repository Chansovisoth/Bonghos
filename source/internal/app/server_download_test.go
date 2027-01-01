package app

import (
	"archive/zip"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/files"
)

func TestWriteServerZipIncludesFilesAndRejectsSymlinks(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "world"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "world", "level.dat"), []byte("world"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "server.properties"), []byte("motd=test"), 0600); err != nil {
		t.Fatal(err)
	}
	archive, err := os.CreateTemp(t.TempDir(), "server-*.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	req := httptest.NewRequest("GET", "/", nil)
	if err := writeProjectZip(req, archive, root, "", files.Limits{}, true); err != nil {
		t.Fatal(err)
	}
	info, err := archive.Stat()
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(archive, info.Size())
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, f := range z.File {
		found[f.Name] = true
	}
	if !found["world/level.dat"] || !found["server.properties"] {
		t.Fatalf("missing files: %v", found)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(root, "external")); err != nil {
		t.Fatal(err)
	}
	if err := writeProjectZip(req, archive, root, "", files.Limits{}, true); err == nil {
		t.Fatal("accepted symlink")
	}
}

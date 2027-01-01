package files

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// B8: extraction must not widen archived POSIX modes.
func TestExtractDoesNotWidenModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes")
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	entries := []struct {
		name string
		mode int64
		body string
		dir  bool
	}{
		{"private/", 0o700, "", true},
		{"private/secret.txt", 0o400, "s", false},
		{"private/run.sh", 0o750, "#!/bin/sh\n", false},
		{"shared/", 0o777, "", true},
		{"shared/open.txt", 0o666, "o", false},
		{"plain.txt", 0o644, "p", false},
	}
	for _, e := range entries {
		hdr := &tar.Header{Name: e.name, Mode: e.mode, Size: int64(len(e.body))}
		if e.dir {
			hdr.Typeflag = tar.TypeDir
			hdr.Size = 0
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if !e.dir {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "a.tar.gz")
	if err := os.WriteFile(src, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	if err := Extract(src, dest, lim(), nil); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{
		"private":            0o700,
		"private/secret.txt": 0o400,
		"private/run.sh":     0o750,
		"shared":             0o755, // group/other write stripped
		"shared/open.txt":    0o644,
		"plain.txt":          0o644,
	} {
		info, err := os.Stat(filepath.Join(dest, path))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s mode = %o, want %o", path, info.Mode().Perm(), want)
		}
	}
}

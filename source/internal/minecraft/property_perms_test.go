package minecraft

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The properties writer must never downgrade permissions on a
// secret-bearing file: creation writes 0640, an editor save must keep
// (or tighten) that, never widen to 0644.
func TestWritePropertyNeverDowngradesPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes")
	}
	root := t.TempDir()
	path := filepath.Join(root, "server.properties")
	if err := os.WriteFile(path, []byte("motd=hi\nrcon.password=x\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := WriteProperty(root, "motd", "hello"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got&0o027 != 0 {
		t.Errorf("permissions downgraded to %o, want no group-write/other access", got)
	}
	// A pre-existing 0600 file stays 0600.
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteProperty(root, "motd", "again"); err != nil {
		t.Fatal(err)
	}
	info, _ = os.Stat(path)
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("0600 file became %o", got)
	}
}

// Permissions must never widen in any bit: 0700/0500 must not gain
// group access by being rewritten as 0640.
func TestWritePropertyNeverWidensAnyBit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes")
	}
	for _, orig := range []os.FileMode{0o700, 0o500, 0o600, 0o640, 0o644, 0o777, 0o400} {
		root := t.TempDir()
		path := filepath.Join(root, "server.properties")
		if err := os.WriteFile(path, []byte("motd=hi\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, orig); err != nil {
			t.Fatal(err)
		}
		if err := WriteProperty(root, "motd", "hello"); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		got := info.Mode().Perm()
		if got&^orig != 0 {
			t.Errorf("orig %o widened to %o", orig, got)
		}
		if got&0o027 != 0 {
			t.Errorf("orig %o rewritten with group-write/other access %o", orig, got)
		}
	}
}

package files

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Tree copy must never widen an existing destination beyond either the
// source mode or its current mode.
func TestCopyTreeNeverWidensExistingDestination(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes")
	}
	src := t.TempDir()
	dst := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "config.yml"), []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "config.yml"), []byte("old"), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := CopyTree(src, dst); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dst, "config.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o640 {
		t.Errorf("wide destination became %o, want source mode 0640", got)
	}
	if err := os.Chmod(filepath.Join(dst, "config.yml"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CopyTree(src, dst); err != nil {
		t.Fatal(err)
	}
	info, _ = os.Stat(filepath.Join(dst, "config.yml"))
	if got := info.Mode().Perm(); got&^0o600 != 0 {
		t.Errorf("0600 destination widened to %o", got)
	}
}

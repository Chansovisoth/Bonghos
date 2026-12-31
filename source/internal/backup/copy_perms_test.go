package backup

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// copyFile creates 0600, but an existing wider destination must be
// tightened too: OpenFile permissions only apply on creation.
func TestCopyFileTightensExistingDestination(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "dst")
	if err := os.WriteFile(src, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(src, dst); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got&0o077 != 0 {
		t.Errorf("existing destination kept wide mode %o, want 0600 or tighter", got)
	}
	// A tighter existing destination must not widen either.
	if err := os.Chmod(dst, 0o400); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(src, dst); err != nil {
		t.Fatal(err)
	}
	info, _ = os.Stat(dst)
	if got := info.Mode().Perm(); got&^0o400 != 0 {
		t.Errorf("0400 destination widened to %o", got)
	}
}

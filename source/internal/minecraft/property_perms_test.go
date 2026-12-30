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

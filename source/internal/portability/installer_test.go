package portability

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallerOmitted(t *testing.T) {
	for _, path := range []string{"installer/setup.sh", "installer/.git/config", ".git/config", "system/config/installer.path", "bonghos.exe", "bonghos.home", ".bonghos-upgrade-X/previous.exe", "Installer/setup.sh"} {
		if exportIncluded(path, ScopeComplete, true) {
			t.Fatal(path)
		}
	}
	if !exportIncluded("servers/installer/world", ScopeComplete, true) {
		t.Fatal("unexpectedly omitted game files")
	}
}

func TestInstallerOmittedFromRoundTrip(t *testing.T) {
	home := filepath.Join(t.TempDir(), "Portable home ក")
	for _, name := range []string{"bonghos.exe", "installer/setup.sh", "system/bin/bonghos", "system/data/bonghos.db.pre-import-123", "system/config/secret.key", "servers/one/world.txt"} {
		path := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := Export(home, ExportOptions{Output: filepath.Join(home, "my-export.tar.zst")})
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "Moved")
	m, err := Import(out, dest, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Checksums) != 1 {
		t.Fatal(m.Checksums)
	}
	if b, err := os.ReadFile(filepath.Join(dest, "servers", "one", "world.txt")); err != nil || string(b) != "test" {
		t.Fatal(err)
	}
}

package minecraft

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectModpackVersionsFromStartupScript(t *testing.T) {
	root := t.TempDir()
	start := "startserver.sh"
	if err := os.WriteFile(filepath.Join(root, start), []byte("NEOFORGE_VERSION=21.1.247\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	game, loader := DetectModpackVersions(root, start, "neoforge")
	if game != "1.21.1" || loader != "21.1.247" {
		t.Fatalf("versions = %q, %q", game, loader)
	}
}

func TestDetectModpackVersionsKeepsReadsWithinServerDirectory(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "other-script")
	if err := os.WriteFile(outside, []byte("NEOFORGE_VERSION=21.1.247\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "startserver.sh")); err != nil {
		t.Fatal(err)
	}
	game, loader := DetectModpackVersions(root, "startserver.sh", "neoforge")
	if game != "" || loader != "" {
		t.Fatalf("read versions from outside the server directory: %q, %q", game, loader)
	}
}

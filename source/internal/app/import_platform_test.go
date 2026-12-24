package app

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/game"
)

// Copying a wrong-platform package must be rejected up front, naming the
// package to import instead, without creating a project or copying files.
// Linked imports already reject this way; copy/move used to stage the
// whole folder first and then fail with a generic missing-files message.
func TestWrongPlatformCopyImportRejectedUpFront(t *testing.T) {
	env := newTestEnv(t)
	client := updateOwner(t, env)
	src := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		p := filepath.Join(src, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want := "Windows"
	// Both the bare package root and the same package still wrapped in
	// its download folder (1462/...), which used to slip past the check
	// and fail later with the generic missing-files message.
	if runtime.GOOS == "windows" {
		write("Linux/TerrariaServer.bin.x86_64", []byte{0x7f, 'E', 'L', 'F'})
		want = "Linux"
	} else {
		write("Windows/TerrariaServer.exe", []byte{'M', 'Z'})
	}
	wrapped := t.TempDir()
	wrappedFile := filepath.Join(wrapped, "1462", "Windows", "TerrariaServer.exe")
	data := []byte{'M', 'Z'}
	if runtime.GOOS == "windows" {
		wrappedFile = filepath.Join(wrapped, "1462", "Linux", "TerrariaServer.bin.x86_64")
		data = []byte{0x7f, 'E', 'L', 'F'}
	}
	if err := os.MkdirAll(filepath.Dir(wrappedFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wrappedFile, data, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{src, wrapped} {
		for _, mode := range []string{"copy", "move"} {
			request := map[string]any{
				"path": source, "display_name": "Wrong platform " + mode,
				"server_type": game.Terraria, "mode": mode,
			}
			status, body := client.do(http.MethodPost, "/api/imports/existing-directory", request, nil)
			if status != http.StatusBadRequest || !strings.Contains(body, want) || strings.Contains(body, "missing") {
				t.Fatalf("%s import of %s: %d %s, want a 400 naming the %s package", mode, source, status, body, want)
			}
		}
	}
	projects, err := env.app.Instances.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 0 {
		t.Fatalf("rejected import created projects: %+v", projects)
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatalf("rejected import changed the source: %v", err)
	}
}

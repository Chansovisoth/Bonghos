package supervisor

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/game"
)

func TestHytaleUpdateExitInstallsStagedFilesEvenWithRestartDisabled(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"Assets.zip": "old assets", "Server/HytaleServer.jar": "old release",
		"Server/universe/world": "existing world", "Server/config.json": "{}",
		"updater/staging/Assets.zip": "new assets", "start.sh": "#!/bin/sh\n",
		"updater/backup/Assets.zip":                   "native backup",
		"Server/Licenses/license.txt":                 "old license",
		"updater/staging/Server/Licenses/license.txt": "new license",
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	jar := filepath.Join(root, "updater/staging/Server/HytaleServer.jar")
	if err := os.MkdirAll(filepath.Dir(jar), 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(jar)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	entry, err := z.Create("META-INF/MANIFEST.MF")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("Implementation-Version: 0.8.1\n\n")); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	p, _ := game.Lookup(game.Hytale)
	sup := New(Config{Home: t.TempDir(), ServerDir: root, Profile: p, RestartPolicy: "never",
		Launch: game.Launch{Args: []string{"/bin/sh", "-c", `echo 'Hytale Server Booted'
sleep 0.2
if [ "$(cat Assets.zip)" = "old assets" ]; then
    echo "Requesting update"
    exit 8
fi`}}})
	if err := sup.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"Assets.zip": "new assets", "Server/universe/world": "existing world",
		"Server/config.json": "{}", "updater/backup/Assets.zip": "native backup", "Server/Licenses/license.txt": "new license"} {
		got, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q, want %q (%v)", name, got, want, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "updater/staging")); !os.IsNotExist(err) {
		t.Fatalf("Hytale still sees an update in staging: %v", err)
	}
	if version := game.HytaleVersion(root); version != "0.8.1" || sup.Snapshot().RestartCount != 1 {
		t.Fatalf("version %q after %d restarts", version, sup.Snapshot().RestartCount)
	}
}

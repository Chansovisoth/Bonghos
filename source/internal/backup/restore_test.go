package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/database"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/instance"
)

func TestInterruptedRestoreRollsBackAlreadyReplacedAndNewEntries(t *testing.T) {
	home := t.TempDir()
	if err := config.InitHome(home); err != nil {
		t.Fatal(err)
	}
	m := &Manager{Home: home}
	target := &instance.Instance{ID: 1, ServerDirectory: "servers/test"}
	dir := target.AbsoluteDir(home)
	work := filepath.Join(dir, restoreWorkDir+"-test")
	original := filepath.Join(work, "original")
	if err := os.MkdirAll(original, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, value := range map[string]string{
		filepath.Join(original, "saved-world"): "old",
		filepath.Join(dir, "saved-world"):      "partially restored",
		filepath.Join(dir, "created-world"):    "new",
		filepath.Join(dir, "untouched"):        "untouched",
	} {
		if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, ino, err := host.Identity(dir, info)
	if err != nil {
		t.Fatal(err)
	}
	journal := restoreJournal{Root: dir, Work: filepath.Base(work), Inode: ino, Entries: []restoreEntry{{Name: "saved-world", HadOriginal: true}, {Name: "created-world"}}}
	if err := saveRestoreJournal(config.ServerRuntimePath(home, target.ID, ".restore.json"), journal); err != nil {
		t.Fatal(err)
	}
	if err := m.RecoverRestore(target); err != nil {
		t.Fatal(err)
	}
	if err := m.RecoverRestore(target); err != nil {
		t.Fatal(err)
	}
	world, err := os.ReadFile(filepath.Join(dir, "saved-world"))
	if err != nil || string(world) != "old" {
		t.Fatalf("original world: %s %v", world, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "created-world")); !os.IsNotExist(err) {
		t.Fatalf("new entry remained: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "untouched")); err != nil {
		t.Fatal(err)
	}
}

func TestRecoveryIgnoresGameDirectoryJournal(t *testing.T) {
	home := t.TempDir()
	target := &instance.Instance{ID: 7, ServerDirectory: "servers/test"}
	root := target.AbsoluteDir(home)
	work := filepath.Join(root, restoreWorkDir)
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := saveRestoreJournal(filepath.Join(work, "journal.json"), restoreJournal{
		Entries: []restoreEntry{{Name: "original-world"}},
	}); err != nil {
		t.Fatal(err)
	}
	world := filepath.Join(root, "original-world")
	if err := os.WriteFile(world, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &Manager{Home: home}
	if err := m.RecoverRestore(target); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(world)
	if err != nil || string(data) != "keep" {
		t.Fatalf("world changed during recovery: %q %v", data, err)
	}
}

func TestHytaleScopedBackupsKeepRuntimeLayoutAndSeparateFiles(t *testing.T) {
	home := t.TempDir()
	if err := config.InitHome(home); err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(home, config.FileDatabase))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	target := &instance.Instance{
		Slug: "hytale", DisplayName: "Hytale", ServerType: game.Hytale, SourceType: "existing-directory",
	}
	if err := (&instance.Store{DB: db}).Create(target); err != nil {
		t.Fatal(err)
	}
	root := target.AbsoluteDir(home)
	write := func(path, data string) {
		t.Helper()
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path, want string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, path))
		if err != nil || string(data) != want {
			t.Fatalf("%s: %q, %v", path, data, err)
		}
	}
	write("Assets.zip", "assets")
	write("Server/HytaleServer.jar", "server JAR")
	write("Server/universe/region", "saved world")
	write("Server/config.json", "saved config")
	write("hytale-network.properties", "port=5520")
	m := &Manager{Home: home, DB: db}
	world, err := m.Create(target, TypeWorld, "offline", "manual", 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := m.Create(target, TypeConfig, "offline", "manual", 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	write("Server/universe/region", "new world")
	write("Server/config.json", "new config")
	write("hytale-network.properties", "port=5521")
	write("Server/HytaleServer.jar", "updated server JAR")
	if _, err := m.Restore(context.Background(), world, target, ScopeWorld); err != nil {
		t.Fatal(err)
	}
	read("Server/universe/region", "saved world")
	read("Server/config.json", "new config")
	read("Server/HytaleServer.jar", "updated server JAR")
	write("Server/universe/region", "current world")
	if _, err := m.Restore(context.Background(), settings, target, ScopeConfig); err != nil {
		t.Fatal(err)
	}
	read("Server/config.json", "saved config")
	read("hytale-network.properties", "port=5520")
	read("Server/universe/region", "current world")
	read("Server/HytaleServer.jar", "updated server JAR")
	read("Assets.zip", "assets")

	write("universe/region", "legacy world")
	old, err := m.Create(target, TypeWorld, "offline", "manual", 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "universe"), filepath.Join(root, "previous-world")); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Restore(context.Background(), old, target, ScopeWorld); err != nil {
		t.Fatal(err)
	}
	read("Server/universe/region", "legacy world")
	read("previous-world/region", "legacy world")
	read("Server/HytaleServer.jar", "updated server JAR")
	if _, err := os.Stat(filepath.Join(root, "universe")); !os.IsNotExist(err) {
		t.Fatalf("restore recreated the old layout: %v", err)
	}
}

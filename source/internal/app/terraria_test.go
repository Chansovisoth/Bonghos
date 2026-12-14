package app

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/playit"
)

func TestTerrariaCatalogAndDefaults(t *testing.T) {
	catalog, err := terrariaCatalog(strings.NewReader(`["terraria-server-1462.zip","terraria-server-1449.zip"]`))
	if err != nil || catalog.Latest != "1.4.6.2" || catalog.Versions[0].url != terrariaAPI+"download/pc-dedicated-server/terraria-server-1462.zip" {
		t.Fatalf("PC catalog %+v %v", catalog, err)
	}
	for _, bad := range []string{`[]`, `["../terraria-server-1462.zip"]`, `["https://example.com/terraria-server-1462.zip"]`} {
		if _, err := terrariaCatalog(strings.NewReader(bad)); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	setup := officialSetup{ServerType: game.Terraria, DisplayName: "Friends"}
	if err := setup.defaults(); err != nil || setup.Port != 7777 || setup.MaxPlayers != 8 || setup.Difficulty != "0" || setup.WorldSize != "1" {
		t.Fatalf("bad defaults %+v %v", setup, err)
	}
	if !newerTerrariaVersion("1.4.6.2", "1.4.6.10") || newerTerrariaVersion("1.4.6.2", "1.4.6.2") || newerTerrariaVersion("1.4.6.2", "1.4.5.8") {
		t.Fatal("wrong version ordering")
	}
}

func TestTerrariaLinkedWorldBeforeFirstStart(t *testing.T) {
	env := newTestEnv(t)
	c := updateOwner(t, env)
	inst, root, _ := updateFixture(t, env, game.Terraria)
	check := func(world, size string) {
		t.Helper()
		var config struct {
			Properties map[string]string `json:"properties"`
		}
		code, body := c.do("GET", fmt.Sprintf("/api/servers/%d/configuration", inst.ID), nil, &config)
		if code != 200 || config.Properties["world"] != world || config.Properties["autocreate"] != size {
			t.Fatalf("linked world %d %s", code, body)
		}
	}
	check("", "1")
	writeUpdateFixture(t, root, map[string]string{"Worlds/Old World.wld": "old"})
	check("Worlds/Old World.wld", "")
	var preview files.ArchivePreview
	code, body := c.do("GET", fmt.Sprintf("/api/servers/%d/world.zip?preview=true", inst.ID), nil, &preview)
	if code != 200 || len(preview.Entries) != 1 || preview.Entries[0].Path != "Worlds/Old World.wld" {
		t.Fatalf("world preview for linked server %d %s", code, body)
	}
	if _, err := os.Stat(filepath.Join(root, "serverconfig.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("configuration preview modified the linked directory")
	}
}

func TestTerrariaSettingsWorldAndRoutes(t *testing.T) {
	env := newTestEnv(t)
	c := updateOwner(t, env)
	a := env.app
	inst, root, _ := updateFixture(t, env, game.Terraria)
	prefix := fmt.Sprintf("/api/servers/%d", inst.ID)
	writeUpdateFixture(t, root, map[string]string{"serverconfig.txt": "# server\nworld=Saves/Worlds/Island.wld\nautocreate=1\nport=7777\ncustom=x\n", "banlist.txt": "example\n"})
	if slices.Contains(a.Backups.AvailableTypes(inst), backup.TypeWorld) {
		t.Fatal("world option before generation")
	}
	save := func(props map[string]string, want int) {
		t.Helper()
		if code, body := c.do("POST", prefix+"/configuration/property", map[string]any{"properties": props}, nil); code != want {
			t.Fatalf("save %d %s", code, body)
		}
	}
	save(map[string]string{"port": "7778", "maxplayers": "10", "motd": "Test", "difficulty": "2"}, 200)
	save(map[string]string{"port": "7779", "maxplayers": "256"}, 400)
	data, err := os.ReadFile(filepath.Join(root, "serverconfig.txt"))
	if err != nil || !strings.Contains(string(data), "# server") || !strings.Contains(string(data), "custom=x") {
		t.Fatal("config comments or existing directives lost")
	}
	port, err := a.playitListenerPort(inst.ID)
	if err != nil || port != 7778 || a.playitServerType(inst.ID) != playit.Terraria || playit.Terraria.Protocol() != "tcp" {
		t.Fatalf("listener %d %v", port, err)
	}
	if err := a.Playit.SaveTarget("test", 0, playit.TunnelTarget{ServerID: inst.ID, TunnelID: "terraria", Port: port, TunnelType: playit.Terraria}); err != nil {
		t.Fatal(err)
	}
	if err := a.Playit.SetForwardingPaused("terraria", false); err != nil {
		t.Fatal(err)
	}
	if err := a.Playit.CheckForwardingRange(0, port, port, playit.Java); !errors.Is(err, playit.ErrReservedPort) {
		t.Fatalf("TCP conflict missing: %v", err)
	}
	if err := a.Playit.CheckForwardingRange(0, port, port, playit.Hytale); err != nil {
		t.Fatalf("UDP conflicted with TCP: %v", err)
	}

	world := "Saves/Worlds/Island.wld"
	writeUpdateFixture(t, root, map[string]string{world: "world", world + ".bak2": "previous", "Saves/Worlds/readme.txt": "stay"})
	if !slices.Contains(a.Backups.AvailableTypes(inst), backup.TypeWorld) {
		t.Fatal("missing world option")
	}
	status, body := c.do("GET", prefix+"/world.zip", nil, nil)
	if status != 200 {
		t.Fatalf("download %d %s", status, body)
	}
	archive, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
	if err != nil || len(archive.File) != 1 || archive.File[0].Name != "Island.wld" {
		t.Fatalf("bad world archive %v", err)
	}
	rec, err := a.Backups.Create(inst, backup.TypeWorld, "offline", "manual", 1, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	writeUpdateFixture(t, root, map[string]string{world: "changed", world + ".bak2": "changed", "Saves/Worlds/readme.txt": "new"})
	if _, err := a.Backups.Restore(context.Background(), rec, inst, backup.ScopeWorld); err != nil {
		t.Fatal(err)
	}
	assertUpdatedFile(t, root, world, "world")
	assertUpdatedFile(t, root, world+".bak2", "previous")
	assertUpdatedFile(t, root, "Saves/Worlds/readme.txt", "new")
	r := a.RunnerFor(inst.ID)
	r.handleConsoleLine("Mira has joined.", true)
	r.handleConsoleLine("<Mira> Fake has joined.", true)
	r.handleConsoleLine("History has joined.", false)
	r.handleConsoleLine("Mira has left.", false)
	var online int
	if err := a.DB.QueryRow("SELECT count(*) FROM players WHERE instance_id=? AND is_online=1", inst.ID).Scan(&online); err != nil || online != 1 {
		t.Fatalf("online=%d %v", online, err)
	}
	r.handleConsoleLine(": Mira has left.", true)
	if err := a.DB.QueryRow("SELECT count(*) FROM players WHERE instance_id=? AND is_online=1", inst.ID).Scan(&online); err != nil || online != 0 {
		t.Fatalf("online=%d %v", online, err)
	}
}

func TestTerrariaConfigBackupKeepsCustomBanlist(t *testing.T) {
	env := newTestEnv(t)
	client := updateOwner(t, env)
	a := env.app
	inst, root, _ := updateFixture(t, env, game.Terraria)
	prefix := fmt.Sprintf("/api/servers/%d", inst.ID)
	banlist := "access/local/bans.txt"
	settings := "world=Worlds/world.wld\nautocreate=1\nbanlist=" + banlist + "\n"
	writeUpdateFixture(t, root, map[string]string{
		"serverconfig.txt": settings, banlist: "saved bans", "server-icon.png": "icon",
		"access/notes.txt": "keep", "changelog.txt": "Version 1.4.6.2 Changes",
		"banlist.txt": "unused default ban list",
	})
	if _, err := a.DB.Exec("INSERT INTO server_connections(instance_id, public_address) VALUES (?,?)", inst.ID, "terraria.example:7777"); err != nil {
		t.Fatal(err)
	}
	var overview struct {
		PublicAddress string `json:"public_address"`
	}
	if status, body := client.do("GET", prefix+"/overview", nil, &overview); status != 200 || overview.PublicAddress != "terraria.example:7777" {
		t.Fatalf("overview %d %s", status, body)
	}
	var preview files.ArchivePreview
	if status, body := client.do("GET", prefix+"/backups/preview?type=configuration", nil, &preview); status != 200 {
		t.Fatalf("config preview %d %s", status, body)
	}
	if len(preview.Entries) != 3 {
		t.Fatalf("unexpected files in config preview: %+v", preview.Entries)
	}
	for _, want := range []string{"serverconfig.txt", banlist, "server-icon.png"} {
		if !slices.ContainsFunc(preview.Entries, func(entry files.ArchiveEntry) bool { return entry.Path == want }) {
			t.Fatalf("missing %q in config preview: %+v", want, preview.Entries)
		}
	}
	rec, err := a.Backups.Create(inst, backup.TypeConfig, "offline", "manual", 1, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rec.ArchivePath, "backups/terraria/vanilla/") {
		t.Fatalf("backup path %q", rec.ArchivePath)
	}
	if err := os.RemoveAll(filepath.Join(root, "access", "local")); err != nil {
		t.Fatal(err)
	}
	writeUpdateFixture(t, root, map[string]string{"serverconfig.txt": "port=7778\n", "server-icon.png": "new icon"})
	if _, err := a.Backups.Restore(context.Background(), rec, inst, backup.ScopeConfig); err != nil {
		t.Fatal(err)
	}
	assertUpdatedFile(t, root, banlist, "saved bans")
	assertUpdatedFile(t, root, "serverconfig.txt", settings)
	assertUpdatedFile(t, root, "server-icon.png", "icon")
	assertUpdatedFile(t, root, "access/notes.txt", "keep")
}

func TestTerrariaWorldBackupRetainsRollbacksWithoutPrimary(t *testing.T) {
	env := newTestEnv(t)
	inst, root, _ := updateFixture(t, env, game.Terraria)
	copyName := "Worlds/Island.wld.bak2"
	writeUpdateFixture(t, root, map[string]string{
		"serverconfig.txt": "world=Worlds/Island.wld\n",
		copyName:           "rollback", "Worlds/Island.wld.bak.tmp": "temporary",
	})
	preview, err := env.app.Backups.Preview(inst, backup.TypeWorld)
	if err != nil || len(preview.Entries) != 1 || preview.Entries[0].Path != copyName {
		t.Fatalf("world backup preview = %+v, %v", preview, err)
	}
	rec, err := env.app.RunBackup(context.Background(), inst, backup.TypeWorld, "offline", "manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, copyName), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Backups.Restore(context.Background(), rec, inst, backup.ScopeWorld); err != nil {
		t.Fatal(err)
	}
	assertUpdatedFile(t, root, copyName, "rollback")
	assertUpdatedFile(t, root, "Worlds/Island.wld.bak.tmp", "temporary")
}

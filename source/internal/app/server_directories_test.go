package app

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

func TestLinkMixedServerDirectory(t *testing.T) {
	env := newTestEnv(t)
	root := t.TempDir()
	file := func(name string, data []byte) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var bundle bytes.Buffer
	jar := zip.NewWriter(&bundle)
	for _, name := range []string{"net/minecraft/bundler/Main.class", "META-INF/versions.list", "META-INF/versions/test/server.jar"} {
		if _, err := jar.Create(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := jar.Close(); err != nil {
		t.Fatal(err)
	}
	file("vanilla/server.jar", bundle.Bytes())
	file("modded/libraries/net/neoforged/neoforge/version/unix_args.txt", nil)
	file("bedrock/bedrock_server", nil)
	file("hytale/Server/HytaleServer.jar", nil)
	file("hytale/Assets.zip", nil)
	file("terraria/Linux/TerrariaServer.bin.x86_64", nil)
	file("ambiguous/bedrock_server", nil)
	file("ambiguous/server.jar", bundle.Bytes())
	file("unknown/server.jar", []byte("unrecognized jar"))
	if err := os.Symlink(filepath.Join(root, "bedrock"), filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}

	const password = "correct horse battery"
	secret := env.createUser("owner", password, authorization.RoleOwner)
	c := env.newClient()
	c.mustLogin("owner", password, secret)
	request := func(method, path string, body, out any, want int) {
		t.Helper()
		if code, response := c.do(method, path, body, out); code != want {
			t.Fatalf("%s %s: %d, want %d: %s", method, path, code, want, response)
		}
	}
	const dirs = "/api/server-directories"
	var linked directoryDiscovery
	request("POST", dirs, map[string]string{"path": root}, &linked, http.StatusOK)
	if linked.Added != 5 || len(linked.Candidates) != 2 || linked.Candidates[0].Folder != "ambiguous" || linked.Candidates[0].ServerType != "" {
		t.Fatalf("wrong discovery: %+v", linked)
	}
	var listing struct {
		Servers []*instance.Instance `json:"servers"`
	}
	request("GET", "/api/servers", nil, &listing, http.StatusOK)
	wantTypes := map[string]string{"vanilla": game.VanillaJava, "modded": game.ModdedJava, "bedrock": game.Bedrock, "hytale": game.Hytale, "terraria": game.Terraria}
	if len(listing.Servers) != len(wantTypes) {
		t.Fatalf("wrong number of listed servers: %d", len(listing.Servers))
	}
	for _, server := range listing.Servers {
		if server.ServerType != wantTypes[server.DisplayName] || server.ServerDirectoryID != linked.ID {
			t.Fatalf("wrong server game or directory: %+v", server)
		}
	}
	dir := fmt.Sprintf("%s/%d", dirs, linked.ID)
	request("POST", dir+"/projects", map[string]any{"folder": "unknown", "confirm_new": true}, nil, http.StatusBadRequest)
	var manual instance.Instance
	request("POST", dir+"/projects", map[string]any{"folder": "unknown", "confirm_new": true, "server_type": game.VanillaJava}, &manual, http.StatusOK)
	request("PATCH", fmt.Sprintf("/api/servers/%d/game", manual.ID), map[string]string{"server_type": game.ModdedJava}, nil, http.StatusOK)
	request("DELETE", dir, nil, nil, http.StatusOK)
	request("GET", "/api/servers", nil, &listing, http.StatusOK)
	if len(listing.Servers) != 0 {
		t.Fatal("unlinked servers remained visible")
	}
	var directoryListing struct {
		Directories []linkedDirectory `json:"directories"`
	}
	request("GET", "/api/servers", nil, &directoryListing, http.StatusOK)
	if len(directoryListing.Directories) != 1 || directoryListing.Directories[0].Linked {
		t.Fatalf("unlinked directory notice missing before dismissal: %+v", directoryListing.Directories)
	}
	request("POST", dir+"/dismiss", nil, nil, http.StatusOK)
	request("GET", "/api/servers", nil, &directoryListing, http.StatusOK)
	if len(directoryListing.Directories) != 0 {
		t.Fatalf("dismissed notice remained visible: %+v", directoryListing.Directories)
	}
	var directoryRecords int
	if err := env.app.DB.QueryRow("SELECT COUNT(*) FROM server_directories WHERE id=?", linked.ID).Scan(&directoryRecords); err != nil {
		t.Fatal(err)
	}
	if directoryRecords != 1 {
		t.Fatal("dismissing the notice deleted the directory record")
	}
	request("POST", dirs, map[string]string{"path": root}, &linked, http.StatusOK)
	if linked.Added != 0 {
		t.Fatalf("relink registered duplicate servers: %+v", linked)
	}
	project, err := env.app.Instances.ByID(manual.ID)
	if err != nil || project.ServerType != game.ModdedJava {
		t.Fatalf("relink failed to preserve the project's game and ID: %+v, %v", project, err)
	}

	request("GET", "/api/servers", nil, &listing, http.StatusOK)
	if len(listing.Servers) != len(wantTypes)+1 {
		t.Fatalf("expected the five discovered servers and the manually linked server")
	}
	for _, server := range listing.Servers {
		if server.ID == manual.ID {
			continue
		}
		request("DELETE", fmt.Sprintf("/api/servers/%d", server.ID), nil, nil, http.StatusOK)
		if _, err := os.Stat(server.ServerDirectory); err != nil {
			t.Fatalf("linked folder for %s should still exist: %v", server.ServerType, err)
		}
	}
	for range 2 {
		var scan directoryDiscovery
		request("POST", dir+"/discover", nil, &scan, http.StatusOK)
		if scan.Added != 0 {
			t.Fatalf("automatic discovery recreated %d removed servers", scan.Added)
		}
	}
	request("GET", "/api/servers", nil, &listing, http.StatusOK)
	if len(listing.Servers) != 1 || listing.Servers[0].ID != manual.ID {
		t.Fatalf("removed projects returned: %+v", listing.Servers)
	}
	var review directoryDiscovery
	request("GET", dir+"/projects", nil, &review, http.StatusOK)
	available := make(map[string]string)
	for _, folder := range review.Candidates {
		available[folder.Folder] = folder.ServerType
	}
	for folder, profile := range wantTypes {
		if available[folder] != profile {
			t.Errorf("%s folder should still be available for manual linking", folder)
		}
	}
	var restored instance.Instance
	request("POST", dir+"/projects", map[string]any{
		"folder": "hytale", "confirm_new": true, "server_type": game.Hytale,
	}, &restored, http.StatusOK)
	request("DELETE", fmt.Sprintf("/api/servers/%d?delete_files=true", restored.ID), nil, nil, http.StatusConflict)
	if _, err := env.app.Instances.ByID(restored.ID); err != nil {
		t.Fatalf("request to erase linked files removed the project: %v", err)
	}
}

func TestDeleteManagedServerRequiresStoppedSupervisor(t *testing.T) {
	env := newTestEnv(t)
	const password = "correct horse battery"
	secret := env.createUser("owner", password, authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", password, secret)
	for _, profile := range []string{game.Hytale, game.VanillaJava, game.ModdedJava, game.Bedrock, game.Terraria} {
		t.Run(profile, func(t *testing.T) {
			inst := &instance.Instance{Slug: profile, DisplayName: profile, ServerType: profile, SourceType: "existing-directory"}
			if err := env.app.Instances.Create(inst); err != nil {
				t.Fatal(err)
			}
			dir := inst.AbsoluteDir(env.home)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "save.txt"), []byte("example save"), 0o600); err != nil {
				t.Fatal(err)
			}
			release, err := operations.RuntimeLock(env.home, inst.ID, ".supervisor.lock")
			if err != nil {
				t.Fatal(err)
			}
			path := fmt.Sprintf("/api/servers/%d?delete_files=true", inst.ID)
			status, body := client.do("DELETE", path, nil, nil)
			release()
			if status != http.StatusConflict || !strings.Contains(body, "stop the server first") {
				t.Fatalf("delete during supervisor activity = %d %s", status, body)
			}
			if _, err := os.Stat(filepath.Join(dir, "save.txt")); err != nil {
				t.Fatal(err)
			}
			var result struct {
				FilesDeleted bool `json:"files_deleted"`
			}
			if status, body := client.do("DELETE", path, nil, &result); status != http.StatusOK || !result.FilesDeleted {
				t.Fatalf("delete after stop = %d %s", status, body)
			}
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Fatalf("managed folder remains after confirmed deletion: %v", err)
			}
		})
	}
}

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/scheduler"
)

func createScopedFixture(t *testing.T, a *App, slug string) *instance.Instance {
	t.Helper()
	inst := &instance.Instance{Slug: slug, DisplayName: slug, SourceType: "existing-directory"}
	if err := a.Instances.Create(inst); err != nil {
		t.Fatal(err)
	}
	dir := inst.AbsoluteDir(a.Home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "same.txt"), []byte(slug), 0o600); err != nil {
		t.Fatal(err)
	}
	return inst
}

func TestScopedRoutesAndStreamsKeepServerIdentity(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	c := env.newClient()
	c.mustLogin("owner", "correct horse battery", secret)
	a := createScopedFixture(t, env.app, "moon")
	b := createScopedFixture(t, env.app, "lake")
	if err := env.app.Instances.SetActive(a.ID); err != nil {
		t.Fatal(err)
	}
	prefix := func(s *instance.Instance) string { return fmt.Sprintf("/api/servers/%d", s.ID) }
	for _, test := range []struct{ url, want string }{
		{"/api/files/content?path=same.txt", "moon"},
		{prefix(b) + "/files/content?path=same.txt", "lake"},
	} {
		status, body := c.do(http.MethodGet, test.url, nil, nil)
		if status != 200 || !strings.Contains(string(body), test.want) {
			t.Fatalf("%s: %d %s", test.url, status, body)
		}
	}
	s := &scheduler.Schedule{InstanceID: b.ID, Name: "Lake schedule", Enabled: true, Timezone: "UTC",
		ScheduleType: "daily", ScheduleExpression: "23:59", Action: "start_server"}
	if err := env.app.Sched.Create(s); err != nil {
		t.Fatal(err)
	}
	wrong := fmt.Sprintf("%s/schedules/%d/history", prefix(a), s.ID)
	if code, body := c.do(http.MethodGet, wrong, nil, nil); code != 404 {
		t.Fatalf("wrong server schedule: %d %s", code, body)
	}
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	open := func(inst *instance.Instance) *websocket.Conn {
		t.Helper()
		req, _ := http.NewRequest("GET", env.server.URL, nil)
		headers := http.Header{}
		for _, cookie := range c.http.Jar.Cookies(req.URL) {
			headers.Add("Cookie", cookie.String())
		}
		conn, _, err := websocket.DefaultDialer.DialContext(ctx, "ws"+strings.TrimPrefix(env.server.URL, "http")+prefix(inst)+"/ws", headers)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		if err := conn.WriteJSON(map[string]string{"action": "subscribe", "topic": "console"}); err != nil {
			t.Fatal(err)
		}
		if err := conn.SetReadDeadline(time.Now().Add(4 * time.Second)); err != nil {
			t.Fatal(err)
		}
		return conn
	}
	ac, bc := open(a), open(b)
	for env.app.Hub.ServerSubscriberCount(a.ID, "console") != 1 || env.app.Hub.ServerSubscriberCount(b.ID, "console") != 1 {
		select {
		case <-ctx.Done():
			t.Fatal("subscription was not registered")
		case <-time.After(10 * time.Millisecond):
		}
	}
	env.app.broadcastServer(a.ID, "console", "line", "moon output")
	env.app.broadcastServer(b.ID, "console", "line", "lake output")
	for _, it := range []struct {
		conn *websocket.Conn
		inst *instance.Instance
	}{{ac, a}, {bc, b}} {
		var event struct {
			ID   int64  `json:"server_id"`
			Data string `json:"data"`
		}
		if err := it.conn.ReadJSON(&event); err != nil || event.ID != it.inst.ID || event.Data != it.inst.Slug+" output" {
			t.Fatalf("%s stream: %#v (%v)", it.inst.Slug, event, err)
		}
	}
	if code, body := c.do(http.MethodPost, prefix(b)+"/select", json.RawMessage("{}"), nil); code != 200 {
		t.Fatalf("select: %d %s", code, body)
	}
	code, body := c.do(http.MethodGet, "/api/files/content?path=same.txt", nil, nil)
	if code != 200 || !strings.Contains(string(body), "lake") {
		t.Fatalf("legacy default: %d %s", code, body)
	}
}

func TestServerIdentityIsNeverReused(t *testing.T) {
	a, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	before := createScopedFixture(t, a, "first")
	if err := a.Instances.Delete(before.ID); err != nil {
		t.Fatal(err)
	}
	after := createScopedFixture(t, a, "second")
	if before.ID >= after.ID {
		t.Fatalf("server IDs reused: %d, %d", before.ID, after.ID)
	}
}

func TestLinkedStorageWaitsForExpectedMount(t *testing.T) {
	a, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	inst := createScopedFixture(t, a, "linked")
	inst.ExternalDirectory = true
	inst.ServerDirectory = t.TempDir()
	if err := a.Instances.SetDirectory(inst); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(a.Home, "system", "runtime", fmt.Sprintf("%d.mount", inst.ID))
	if err := os.WriteFile(marker, []byte("missing mount"), 0o600); err != nil {
		t.Fatal(err)
	}
	if a.status(inst.ID)["state"] != "waiting for storage" {
		t.Fatalf("storage state: %#v", a.status(inst.ID))
	}
	if err := a.recordMount(inst); err != nil {
		t.Fatal(err)
	}
	if err := a.checkStorage(inst); err != nil {
		t.Fatal(err)
	}
	if a.status(inst.ID)["state"] != "stopped" {
		t.Fatalf("storage returned but state is %#v", a.status(inst.ID))
	}
}

func TestStoppedServerPlayerActionsSaveAccessLists(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)
	server := createScopedFixture(t, env.app, "player-access")
	dir := server.AbsoluteDir(env.app.Home)
	if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte("online-mode=false\nop-permission-level=2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/servers/%d/players/action", server.ID)
	for _, tc := range []struct{ action, file string }{
		{"ban", "banned-players.json"}, {"whitelist_add", "whitelist.json"}, {"op", "ops.json"},
	} {
		for range 2 {
			status, body := client.do(http.MethodPost, path, map[string]string{"action": tc.action, "username": "NewMiner", "reason": "Precaution"}, nil)
			if status != 200 || !strings.Contains(body, `"saved_for_next_start":true`) {
				t.Fatalf("%s: %d %s", tc.action, status, body)
			}
		}
		data, err := os.ReadFile(filepath.Join(dir, tc.file))
		if err != nil {
			t.Fatal(err)
		}
		var entries []struct {
			Name, UUID, Reason, Expires string
			Level                       int
		}
		if err := json.Unmarshal(data, &entries); err != nil || len(entries) != 1 {
			t.Fatalf("%s: %s (%v)", tc.file, data, err)
		}
		entry := entries[0]
		if entry.Name != "NewMiner" || entry.UUID != "ed711c1a-dd74-3c36-bc71-193d8421b64e" ||
			(tc.action == "op" && entry.Level != 2) ||
			(tc.action == "ban" && (entry.Reason != "Precaution" || entry.Expires != "forever")) {
			t.Fatalf("%s: unexpected entry %+v", tc.file, entry)
		}
	}
}

func TestBackupDownloadServesStoredArchiveForOwningServer(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)
	source := createScopedFixture(t, env.app, "download-source")
	sibling := createScopedFixture(t, env.app, "download-sibling")
	if err := os.WriteFile(filepath.Join(source.AbsoluteDir(env.app.Home), "server.properties"), []byte("level-name=world\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []backup.Type{backup.TypeFull, backup.TypeWorld, backup.TypeConfig} {
		record, err := env.app.RunBackup(context.Background(), source, kind, "offline", "manual", 0)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join(env.app.Home, record.ArchivePath))
		if err != nil {
			t.Fatal(err)
		}
		path := fmt.Sprintf("/api/servers/%d/backups/%s/download", source.ID, record.BackupID)
		// client.do trims whitespace for text assertions. Compare archive bytes
		// as received, since a compressed payload can start or end with whitespace.
		resp, err := client.http.Get(env.server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		archive, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK || !bytes.Equal(archive, want) {
			t.Fatalf("%s download: status %d, received %d bytes, want %d", kind, resp.StatusCode, len(archive), len(want))
		}
		var preview files.ArchivePreview
		status, body := client.do(http.MethodGet, path+"?preview=true", nil, &preview)
		if status != http.StatusOK || preview.Root != record.BackupID || len(preview.Entries) == 0 {
			t.Fatalf("%s preview: %d %s", kind, status, body)
		}
		for _, entry := range preview.Entries {
			if entry.IsDir == nil || *entry.IsDir {
				t.Fatalf("%s preview entry %q must be a file", kind, entry.Path)
			}
		}
		otherPath := fmt.Sprintf("/api/servers/%d/backups/%s/download", sibling.ID, record.BackupID)
		if status, _ := client.do(http.MethodGet, otherPath, nil, nil); status != http.StatusNotFound {
			t.Fatalf("%s wrong-server download: status %d", kind, status)
		}
		if status, _ := client.do(http.MethodGet, otherPath+"?preview=true", nil, nil); status != http.StatusNotFound {
			t.Fatalf("%s wrong-server preview: status %d", kind, status)
		}
		if _, err := env.app.DB.Exec("UPDATE backups SET included_paths=? WHERE backup_id=?", `["server.properties"]`, record.BackupID); err != nil {
			t.Fatal(err)
		}
		var legacy files.ArchivePreview
		status, body = client.do(http.MethodGet, path+"?preview=true", nil, &legacy)
		if status != http.StatusOK || len(legacy.Entries) != 1 || legacy.Entries[0].Path != "server.properties" || legacy.Entries[0].IsDir != nil {
			t.Fatalf("%s legacy preview: %d %s", kind, status, body)
		}
	}
}

func TestBackupRetentionAndRestoreAsNewStayScoped(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	c := env.newClient()
	c.mustLogin("owner", "correct horse battery", secret)
	source := createScopedFixture(t, env.app, "original")
	sibling := createScopedFixture(t, env.app, "other")
	ctx := context.Background()
	old, err := env.app.RunBackup(ctx, source, backup.TypeFull, "offline", "manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.app.Backups.SetProtected(old.BackupID, true); err != nil {
		t.Fatal(err)
	}
	prefix := fmt.Sprintf("/api/servers/%d/backups", source.ID)
	if code, body := c.do(http.MethodPatch, prefix+"/retention", map[string]int{"max_count": 1}, nil); code != 200 {
		t.Fatalf("set retention: %d %s", code, body)
	}
	other, err := env.app.RunBackup(ctx, sibling, backup.TypeFull, "offline", "manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.RunBackup(ctx, source, backup.TypeFull, "offline", "manual", 0); err != nil {
		t.Fatal(err)
	}
	remaining, err := env.app.Backups.List(source.ID)
	if err != nil || len(remaining) != 1 || remaining[0].BackupID != old.BackupID {
		t.Fatalf("retention: %+v %v", remaining, err)
	}
	if _, err := env.app.Backups.Get(other.BackupID); err != nil {
		t.Fatalf("sibling backup lost: %v", err)
	}
	status, body := c.do(http.MethodPost, prefix+"/"+old.BackupID+"/restore-as-new", map[string]string{"display_name": "Cloned world"}, nil)
	if status != 201 {
		t.Fatalf("restore as new: %d %s", status, body)
	}
	var clone instance.Instance
	if err := json.Unmarshal([]byte(body), &clone); err != nil {
		t.Fatal(err)
	}
	if clone.ID == source.ID || clone.AutostartEnabled || clone.ServerDirectory == source.ServerDirectory {
		t.Fatalf("invalid cloned server: %+v", clone)
	}
	data, err := os.ReadFile(filepath.Join(clone.AbsoluteDir(env.app.Home), "same.txt"))
	if err != nil || string(data) != "original" {
		t.Fatalf("clone content: %q %v", data, err)
	}
}

func TestHytaleConfigurationUsesServerScopedActiveLayout(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)
	inst := &instance.Instance{
		Slug: "nested-hytale", DisplayName: "Hytale", ServerType: game.Hytale, SourceType: "existing-directory",
	}
	if err := env.app.Instances.Create(inst); err != nil {
		t.Fatal(err)
	}
	root := inst.AbsoluteDir(env.home)
	if err := os.MkdirAll(filepath.Join(root, "Server"), 0o700); err != nil {
		t.Fatal(err)
	}
	for path, value := range map[string]string{"Server/HytaleServer.jar": "fixture", "Server/config.json": "nested hytale config", "Assets.zip": "fixture"} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	other := createScopedFixture(t, env.app, "other")
	addr := fmt.Sprintf("/api/servers/%d", inst.ID)
	configPath := struct {
		Path  string   `json:"configuration_path"`
		Files []string `json:"configuration_files"`
	}{}
	if code, body := client.do(http.MethodGet, addr+"/configuration", nil, &configPath); code != 200 || configPath.Path != "Server/config.json" {
		t.Fatalf("configuration route: %d %s", code, body)
	}
	if len(configPath.Files) != 1 || configPath.Files[0] != "Server/config.json" {
		t.Fatalf("configuration shortcuts must point to existing server files: %v", configPath.Files)
	}
	if code, body := client.do(http.MethodGet, addr+"/files/content?path="+configPath.Path, nil, nil); code != 200 || !strings.Contains(body, "nested hytale config") {
		t.Fatalf("config editor read: %d %s", code, body)
	}
	wrong := fmt.Sprintf("/api/servers/%d/files/content?path=%s", other.ID, configPath.Path)
	if code, _ := client.do(http.MethodGet, wrong, nil, nil); code == 200 {
		t.Fatal("another server returned the Hytale configuration")
	}
}

func TestHytaleDiscoveryConfiguration(t *testing.T) {
	env := newTestEnv(t)
	client := updateOwner(t, env)
	inst, root, _ := updateFixture(t, env, game.Hytale)
	other := createScopedFixture(t, env.app, "other")
	if err := env.app.Instances.SetActive(other.ID); err != nil {
		t.Fatal(err)
	}
	const module = "mods/Hytale_DiscoveryModule/DiscoveryModule.json"
	writeUpdateFixture(t, root, map[string]string{"Server/HytaleServer.jar": "test", "Server/config.json": "{}"})
	path := fmt.Sprintf("/api/servers/%d/configuration?view=", inst.ID)
	check := func(view, want string) {
		t.Helper()
		code, body := client.do(http.MethodGet, path+view, nil, nil)
		var result map[string]json.RawMessage
		if code != 200 || json.Unmarshal([]byte(body), &result) != nil || string(result["discovery_configured"]) != want {
			t.Fatalf("%s: expected discovery_configured=%s (status %d)", view, want, code)
		}
		if strings.Contains(body, "private-test-token") || (view == "discovery" && len(result) != 2) {
			t.Fatal("unexpected data in discovery response")
		}
	}
	check("discovery", "false")
	writeUpdateFixture(t, root, map[string]string{"Server/" + module: `{"DiscoveryToken":"private-test-token"}`})
	check("summary", "true")
	check("discovery", "true")
	writeUpdateFixture(t, root, map[string]string{"Server/" + module: `{"DiscoveryToken":null}`})
	check("discovery", "false")
	writeUpdateFixture(t, root, map[string]string{"Server/" + module: `{"DiscoveryToken":`})
	check("discovery", "null")
	writeUpdateFixture(t, root, map[string]string{"config.json": "{}", module: `{"DiscoveryToken":"private-test-token"}`})
	check("discovery", "true")
	if code, _ := client.do(http.MethodGet, fmt.Sprintf("/api/servers/%d/configuration?view=discovery", other.ID), nil, nil); code != 400 {
		t.Fatalf("unexpected non-Hytale discovery status %d", code)
	}
}

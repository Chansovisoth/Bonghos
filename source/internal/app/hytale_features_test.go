package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/playit"
)

func TestPanelExitPreservesServicePlayitSocket(t *testing.T) {
	a := &App{Home: t.TempDir()}
	socket := playit.AgentSocketPath(a.Home)
	if err := os.MkdirAll(filepath.Dir(socket), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(socket, []byte("systemd"), 0600); err != nil {
		t.Fatal(err)
	}
	a.stopForegroundPlayit()
	if _, err := os.Stat(socket); err != nil {
		t.Fatal(err)
	}
}

func TestPlayitHytaleTargets(t *testing.T) {
	testGameTunnel(t, game.Hytale, playit.Hytale, 5520, playit.Java, map[string]string{"Server/HytaleServer.jar": "jar", "Assets.zip": "assets", "hytale-network.properties": "port=5520\nbind-address=0.0.0.0\n"})
}

func TestPlayitTerrariaTargets(t *testing.T) {
	testGameTunnel(t, game.Terraria, playit.Terraria, 7777, playit.Hytale, map[string]string{"serverconfig.txt": "port=7777\nworld=Island.wld\nautocreate=1\n"})
}

func testGameTunnel(t *testing.T, serverType string, kind playit.TunnelType, port int, otherProtocol playit.TunnelType, fixtures map[string]string) {
	env := newTestEnv(t)
	owner := updateOwner(t, env)
	inst, dir, _ := updateFixture(t, env, serverType)
	writeUpdateFixture(t, dir, fixtures)
	java := env.newServerProject(t, "java")
	store := env.app.Playit
	if _, err := store.BeginClaim(playit.AccountModeGuest, "0123456789", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CompleteVerifiedClaim("agent-secret", "agent-id", 0); err != nil {
		t.Fatal(err)
	}
	env.app.PlayitStatus = func(context.Context) playit.AgentStatus { return playit.AgentStatus{Phase: "stopped"} }
	var changed atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any
		switch r.URL.Path {
		case "/tunnels/create":
			var req map[string]any
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req["tunnel_type"] != string(kind) || req["port_type"] != kind.Protocol() || req["enabled"] != false {
				t.Errorf("invalid game request: %v", req)
			}
			data = map[string]string{"id": "test-route"}
		case "/tunnels/list":
			data = map[string]any{"tunnels": []any{map[string]any{"id": "test-route", "active": false}}}
		case "/v1/agents/rundata":
			data = map[string]any{"agent_id": "agent-id", "permissions": map[string]bool{"is_self_managed": true}, "tunnels": []any{}}
		case "/v1/tunnels/config":
			var req struct {
				Config struct {
					Fields []struct{ Name, Value string }
				} `json:"new_config"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Config.Fields) != 2 || req.Config.Fields[1].Value != strconv.Itoa(port) {
				t.Errorf("invalid game origin: %v", req)
			}
			changed.Add(1)
		case "/tunnels/enable":
			changed.Add(1)
		default:
			t.Errorf("unexpected Playit request %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": data})
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}
	var draft playit.NamedTunnel
	if code, body := owner.do("POST", "/api/playit/named-tunnels?scope=host", map[string]string{"name": "Friends", "tunnel_type": string(kind)}, &draft); code != 201 || draft.TunnelType != kind || !draft.Reserved {
		t.Fatalf("draft %d %s", code, body)
	}
	target := func(req map[string]any, want int) {
		t.Helper()
		if code, body := owner.do("PUT", "/api/playit/tunnel/target?scope=host", req, nil); code != want {
			t.Fatalf("target %d %s", code, body)
		}
	}
	target(map[string]any{"named_tunnel_id": draft.ID, "server_id": java.ID}, 409)
	if changed.Load() != 0 {
		t.Fatal("mutated incompatible tunnel")
	}
	target(map[string]any{"named_tunnel_id": draft.ID, "server_id": inst.ID}, 200)
	route, err := store.ForServer(inst.ID).Config()
	if err != nil || route.TunnelID != "test-route" || route.LocalPort != port || !route.ForwardingPaused {
		t.Fatalf("expected paused server route, got port %d paused %t, %v", route.LocalPort, route.ForwardingPaused, err)
	}
	if err := store.CheckTargetPort("agent-id", "new", 0, port, otherProtocol); err != nil {
		t.Fatal(err)
	}
	if err := store.CheckTargetPort("agent-id", "new", 0, port, kind); !errors.Is(err, playit.ErrReservedPort) {
		t.Fatal("game duplicate allowed")
	}
	target(map[string]any{"tunnel_id": "test-route", "local_port": port}, 200)
	got, err := store.FindTarget("agent-id", "test-route")
	if err != nil || got.ServerID != 0 || got.TunnelType != kind || got.Port != port {
		t.Fatalf("port route %+v %v", got, err)
	}
	target(map[string]any{"tunnel_id": "test-route", "server_id": inst.ID}, 200)
	if _, err := store.BeginClaim(playit.AccountModeAccount, "1234567890", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CompleteVerifiedClaim("account-secret", "second-agent", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LogoutAccount(0); err != nil {
		t.Fatal(err)
	}
	got, err = store.FindTarget("agent-id", "test-route")
	if err != nil || got.ServerID != inst.ID || got.TunnelType != kind || got.Port != port {
		t.Fatalf("restored guest target %+v %v", got, err)
	}
}

func TestHytaleNativeUpdateRetainsPreviousBuild(t *testing.T) {
	root := t.TempDir()
	jar := func(v string) string {
		return updateZip(t, "META-INF/MANIFEST.MF", "Implementation-Version: "+v+"\n\n")
	}
	writeUpdateFixture(t, root, map[string]string{"Server/HytaleServer.jar": jar("0.7.7"), "Assets.zip": "old", "start.sh": "launcher", "Server/universe/worlds/a": "keep", "updater/staging/Server/HytaleServer.jar": jar("0.8.1"), "updater/staging/Assets.zip": "new"})
	if applied, err := game.ApplyHytaleUpdate(root, true); err != nil || !applied {
		t.Fatalf("apply: %t %v", applied, err)
	}
	if got := game.HytaleRollbackVersion(root); got != "0.7.7" {
		t.Fatalf("rollback version %q", got)
	}
	if err := game.RollbackHytale(root, "0.7.7"); err != nil {
		t.Fatal(err)
	}
	assertUpdatedFile(t, root, "Assets.zip", "old")
	assertUpdatedFile(t, root, "Server/universe/worlds/a", "keep")
}

func TestHytaleSnapshotRoundTrip(t *testing.T) {
	for _, kind := range []backup.Type{backup.TypeWorld, backup.TypeFull} {
		t.Run(string(kind), func(t *testing.T) {
			env := newTestEnv(t)
			inst, root, _ := updateFixture(t, env, game.Hytale)
			writeUpdateFixture(t, root, map[string]string{"Server/HytaleServer.jar": "jar", "Assets.zip": "assets", "Server/universe/worlds/default/chunk": "live", "Server/universe/unflushed": "not saved"})
			m := *env.app.Backups
			m.HytaleSnapshot = t.TempDir()
			writeUpdateFixture(t, m.HytaleSnapshot, map[string]string{"worlds/default/chunk": "snapshot", "players/example.json": "player"})
			rec, err := m.Create(inst, kind, "online", "manual", 0, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := env.app.Backups.Restore(t.Context(), rec, inst, backup.ScopeWorld); err != nil {
				t.Fatal(err)
			}
			assertUpdatedFile(t, root, "Server/universe/worlds/default/chunk", "snapshot")
			assertUpdatedFile(t, root, "Server/universe/players/example.json", "player")
			if _, err := os.Stat(filepath.Join(root, "Server/universe/unflushed")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("copied live data")
			}
		})
	}
}

func TestHytaleLayoutAndRollback(t *testing.T) {
	env := newTestEnv(t)
	owner := updateOwner(t, env)
	inst, dir, _ := updateFixture(t, env, game.Hytale)
	jar := func(v string) string {
		return updateZip(t, "META-INF/MANIFEST.MF", "Implementation-Version: "+v+"\n\n")
	}
	writeUpdateFixture(t, dir, map[string]string{"HytaleServer.jar": jar("0.8.1"), "Assets.zip": "current", "start.sh": "launcher", "universe/worlds/a": "keep", "auth.enc": "credentials", "mods/Test.jar": "mod", "updater/backup/Server/HytaleServer.jar": jar("0.7.7"), "updater/backup/Assets.zip": "previous"})
	for _, action := range []string{"repair-layout", "rollback"} {
		var op struct {
			ID string `json:"operation_id"`
		}
		if code, body := owner.do("POST", fmt.Sprintf("/api/servers/%d/hytale-update/%s", inst.ID, action), map[string]any{"confirm": true, "version": "0.7.7"}, &op); code != 202 {
			t.Fatalf("%s %d %s", action, code, body)
		}
		waitServerUpdate(t, env, op.ID)
		assertUpdatedFile(t, dir, "Server/universe/worlds/a", "keep")
		assertUpdatedFile(t, dir, "Server/auth.enc", "credentials")
		assertUpdatedFile(t, dir, "Server/mods/Test.jar", "mod")
	}
	assertUpdatedFile(t, dir, "Assets.zip", "previous")
	if game.HytaleVersion(dir) != "0.7.7" {
		t.Fatal("version did not roll back")
	}
}

func TestHytaleModUploadAndDuplicate(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	writeUpdateFixture(t, src, map[string]string{"Server/auth.enc": "credentials", "Server/mods/Hytale_DiscoveryModule/config.json": "token", "Server/mods/Test.jar": "old", "Server/universe/worlds/a": "world", "updater/backup/Assets.zip": "old"})
	m := files.Manager{Root: src, MaxUploadFile: 3}
	if _, err := m.SaveUpload("Server/mods/Test.jar", strings.NewReader("oversize")); err == nil {
		t.Fatal("oversized mod accepted")
	}
	assertUpdatedFile(t, src, "Server/mods/Test.jar", "old")
	if err := files.CopyTreeFiltered(src, dst, nil, excludeHytaleIdentity); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"Server/auth.enc", "Server/mods/Hytale_DiscoveryModule", "updater"} {
		if _, err := os.Stat(filepath.Join(dst, path)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("copied %s", path)
		}
	}
	assertUpdatedFile(t, dst, "Server/mods/Test.jar", "old")
	assertUpdatedFile(t, dst, "Server/universe/worlds/a", "world")
}

func TestHytalePromptSplit(t *testing.T) {
	var got hytaleDevicePrompt
	p := hytalePrompt{ready: func(prompt hytaleDevicePrompt) { got = prompt }}
	for _, b := range []string{"Please visit the following URL to authenticate:\r\nhttps://accounts.hytale.com/device\r\nAuthorization co", "de: Abcd", "1234\r\n", "other"} {
		_, _ = p.Write([]byte(b))
	}
	if got != (hytaleDevicePrompt{Code: "Abcd1234", URL: "https://accounts.hytale.com/device"}) || p.pending != "" {
		t.Fatal("invalid device prompt")
	}
}

func TestHytaleVerificationURL(t *testing.T) {
	for _, raw := range []string{
		"https://accounts.hytale.com/device?user_code=Other",
		"https://accounts.hytale.com/device?user_code=Abcd1234&user_code=Abcd1234",
		"https://accounts.hytale.com.example.org/device",
		"https://accounts.hytale.com@example.org/device",
		"http://accounts.hytale.com/device",
	} {
		if hytaleVerificationURL(raw, "Abcd1234") != "" {
			t.Fatalf("accepted %q", raw)
		}
	}
}

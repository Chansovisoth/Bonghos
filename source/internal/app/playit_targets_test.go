package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/playit"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

func TestPlayitTunnelTargetsAndSharedPortHandoff(t *testing.T) {
	env := newTestEnv(t)
	first := env.newServerProject(t, "playit-first")
	second := env.newServerProject(t, "playit-second")
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	for _, dir := range []string{first.AbsoluteDir(env.home), second.AbsoluteDir(env.home)} {
		if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte(fmt.Sprintf("server-port=%d\n", port)), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	const secret = "correct horse battery"
	totp := env.createUser("owner", secret, authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", secret, totp)
	if _, err := env.app.Playit.BeginClaim(playit.AccountModeGuest, "0123456789", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.CompleteVerifiedClaim("agent-secret", "agent-id", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.SetPreference(true, playit.AccountModeGuest, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	env.app.PlayitStatus = func(context.Context) playit.AgentStatus {
		return playit.AgentStatus{Running: true, Phase: "running", AgentID: "agent-id"}
	}
	const tunnelID = "same-tunnel"
	const public = "203.0.113.42:32001"
	var active, failPause atomic.Bool
	var disableCalls, enableCalls atomic.Int32
	active.Store(true)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any
		switch r.URL.Path {
		case "/tunnels/enable":
			var req struct {
				ID      string `json:"tunnel_id"`
				Enabled bool   `json:"enabled"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID != tunnelID {
				t.Errorf("invalid enable request: %+v, %v", req, err)
			}
			if req.Enabled {
				enableCalls.Add(1)
			} else {
				disableCalls.Add(1)
				if failPause.Load() {
					http.Error(w, "unavailable", http.StatusServiceUnavailable)
					return
				}
			}
			active.Store(req.Enabled)
		case "/tunnels/list":
			data = map[string]any{"tunnels": []map[string]any{
				{"id": tunnelID, "name": "Shared tunnel", "active": active.Load(), "alloc": map[string]any{
					"status": "allocated", "data": map[string]any{"tunnel_ip": "203.0.113.42", "port_start": 32001},
				}},
			}}
		case "/v1/tunnels/config":
			var req struct {
				ID     string `json:"tunnel_id"`
				Config struct {
					Fields []struct{ Name, Value string }
				} `json:"new_config"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID != tunnelID || active.Load() ||
				len(req.Config.Fields) != 2 || req.Config.Fields[0].Value != "127.0.0.1" || req.Config.Fields[1].Value != strconv.Itoa(port) {
				t.Errorf("invalid origin update: %+v, %v", req, err)
			}
		case "/v1/agents/rundata":
			data = map[string]any{"agent_id": "agent-id", "permissions": map[string]bool{"is_self_managed": true}, "tunnels": []any{managedTunnelJSON(tunnelID, public, port)}}
		default:
			t.Errorf("unexpected provider request: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": data})
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}

	store := env.app.Playit.ForServer(first.ID)
	if err := store.SaveTunnel(tunnelID, public, port); err != nil {
		t.Fatal(err)
	}
	profile, err := game.Lookup(first.ServerType)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.app.checkPorts(second, profile, nil); !errors.Is(err, playit.ErrReservedPort) {
		t.Fatalf("active server route did not reserve the port: %v", err)
	}
	failPause.Store(true)
	if err := env.app.releaseStoppedPlayitPorts(context.Background(), second, profile); err == nil {
		t.Fatal("handed off port after provider failure")
	}
	if err := env.app.checkPorts(second, profile, nil); !errors.Is(err, playit.ErrReservedPort) {
		t.Fatalf("failed pause removed the reservation: %v", err)
	}
	failPause.Store(false)
	if err := env.app.releaseStoppedPlayitPorts(context.Background(), second, profile); err != nil || active.Load() {
		t.Fatalf("could not pause the stopped owner's tunnel: %v", err)
	}
	if err := env.app.checkPorts(second, profile, nil); err != nil {
		t.Fatalf("paused route blocked the next server: %v", err)
	}

	const path = "/api/playit/tunnel/target?scope=host"
	if status, body := owner.do(http.MethodPut, path, map[string]any{"tunnel_id": tunnelID, "local_port": port}, nil); status != http.StatusOK || !active.Load() {
		t.Fatalf("switch to local port: %d %s", status, body)
	}
	var host playitPayload
	if status, body := owner.do(http.MethodGet, "/api/playit?scope=host", nil, &host); status != http.StatusOK ||
		len(host.Connections) != 1 || host.Connections[0].TargetMode != "port" ||
		host.Connections[0].TunnelID != tunnelID || host.Connections[0].PublicAddress != public {
		t.Fatalf("local port assignment did not retain allocation: %d %s", status, body)
	}
	if err := env.app.checkPorts(second, profile, nil); err != nil {
		t.Fatalf("port target blocked the next server: %v", err)
	}
	if status, body := owner.do(http.MethodPut, path, map[string]any{"tunnel_id": tunnelID, "server_id": first.ID}, nil); status != http.StatusOK || active.Load() {
		t.Fatalf("switch to stopped game server: %d %s", status, body)
	}

	pgid, err := syscall.Getpgid(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	statePath := config.SupervisorState(env.home, first.ID)
	if err := os.MkdirAll(filepath.Dir(statePath), 0o700); err != nil {
		t.Fatal(err)
	}
	state, err := json.Marshal(supervisor.PersistedState{
		InstanceID: first.ID, State: supervisor.StateRunning, ScriptPID: os.Getpid(), PGID: pgid,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, state, 0o600); err != nil {
		t.Fatal(err)
	}
	if changed, err := env.app.syncPlayitTarget(context.Background(), first.ID); err != nil || !changed || !active.Load() {
		t.Fatalf("assigned server startup did not resume forwarding: changed=%t err=%v", changed, err)
	}
	if row, err := store.Config(); err != nil || row.TunnelID != tunnelID || row.PublicAddress != public || row.ForwardingPaused {
		t.Fatalf("unexpected resumed assignment: %+v %v", row, err)
	}
	if got := enableCalls.Load(); got != 2 {
		t.Fatalf("enable called %d times, want 2", got)
	}
	if got := disableCalls.Load(); got != 4 {
		t.Fatalf("disable called %d times, want 4", got)
	}
}

func TestPlayitDashboardTunnelsAreReadOnly(t *testing.T) {
	env := newTestEnv(t)
	server := env.newServerProject(t, "playit-dashboard")
	owner := updateOwner(t, env)
	if _, err := env.app.Playit.BeginClaim(playit.AccountModeAccount, "0123456789", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.CompleteVerifiedClaim("agent-secret", "agent-id", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.SetPreference(false, playit.AccountModeAccount, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	store := env.app.Playit.ForServer(server.ID)
	if err := store.SaveTunnel("saved", "old.example:25565", 25565); err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/agents/rundata" {
			t.Errorf("unexpected provider operation: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		tunnel := managedTunnelJSON("new", "hytale.example:32001", 5520)
		tunnel["tunnel_type"] = "hytale"
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{
			"agent_id": "agent-id", "permissions": map[string]bool{"is_self_managed": false},
			"tunnels": []any{tunnel, managedTunnelJSON("saved", "fresh.example:25566", 25566)},
		}})
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}
	var host playitPayload
	if status, body := owner.do(http.MethodGet, "/api/playit?scope=host", nil, &host); status != http.StatusOK {
		t.Fatalf("read: %d %s", status, body)
	}
	if host.CanManageTunnels || len(host.Connections) != 0 || len(host.Tunnels) != 2 || host.Tunnels[0].Assignable || host.Tunnels[0].LocalPort != 5520 || host.Tunnels[1].PublicAddress != "fresh.example:25566" || host.Tunnels[1].LocalPort != 25566 {
		t.Fatalf("wrong dashboard view: %+v", host.Tunnels)
	}
	for _, req := range []struct {
		method, path string
		body         map[string]any
	}{
		{"PUT", "/tunnel/target?scope=host", map[string]any{"tunnel_id": "new", "local_port": 5521}},
		{"PUT", "/tunnel/target?scope=host", map[string]any{"tunnel_id": "saved", "server_id": server.ID}},
		{"POST", "/named-tunnels?scope=host", map[string]any{"name": "new tunnel", "tunnel_type": "hytale"}},
		{"DELETE", "/tunnel?server_id=" + itoa(server.ID), nil},
	} {
		if status, body := owner.do(req.method, "/api/playit"+req.path, req.body, nil); status != http.StatusForbidden {
			t.Fatalf("%s: %d %s", req.path, status, body)
		}
	}
	if row, err := store.Config(); err != nil || row.TunnelID != "saved" || row.LocalPort != 25565 || row.ForwardingPaused {
		t.Fatalf("changed saved assignment: %+v %v", row, err)
	}
}

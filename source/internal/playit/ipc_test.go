package playit

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"testing"
)

func ipcStatusForTest(t *testing.T, version int, lifecycle any) AgentStatus {
	t.Helper()
	client, server := net.Pipe()
	t.Cleanup(func() { _ = client.Close() })
	go func() {
		defer server.Close()
		encoder := json.NewEncoder(server)
		decoder := json.NewDecoder(server)
		_ = encoder.Encode(map[string]any{
			"message_kind": "hello",
			"data":         map[string]any{"protocol": map[string]any{"ipc_version": version, "capabilities": []string{}}},
		})
		var request map[string]any
		if err := decoder.Decode(&request); err != nil || request["ipc_version"] != float64(version) {
			t.Errorf("invalid get_state request: %v %v", request, err)
			return
		}
		_ = encoder.Encode(map[string]any{
			"message_kind": "response",
			"data": map[string]any{
				"ipc_version": version,
				"request_id":  1,
				"response":    map[string]any{"type": "state", "data": lifecycle},
			},
		})
	}()
	status, err := queryAgentStatus(client)
	if err != nil {
		t.Fatal(err)
	}
	return status
}

func TestIPCRequiresRunningLifecycle(t *testing.T) {
	starting := ipcStatusForTest(t, 2, map[string]any{"state": "starting"})
	if starting.Running || starting.Phase != "starting" {
		t.Fatalf("starting status = %+v", starting)
	}
	running := ipcStatusForTest(t, 2, map[string]any{"state": "running", "data": map[string]any{
		"version": "1.0.10", "agent_id": "agent-id",
	}})
	if !running.Running || running.AgentID != "agent-id" || running.Version != "1.0.10" {
		t.Fatalf("running status = %+v", running)
	}
}

func TestIPCReportsSafeLifecycleError(t *testing.T) {
	status := ipcStatusForTest(t, 2, map[string]any{"state": "has_invalid_secret", "data": map[string]any{
		"code": "invalid_secret", "message": "Agent secret was rejected", "retryable": false,
	}})
	if status.Running || status.Phase != "has_invalid_secret" || status.Error != "The Playit agent rejected its credential; relink the agent" {
		t.Fatalf("error status = %+v", status)
	}
}

func TestIPCPlayitTwo(t *testing.T) {
	status := ipcStatusForTest(t, 3, map[string]any{"state": "running", "data": map[string]any{
		"version": "2.0.2", "agent_id": "agent-id", "tunnels": []any{}, "pending_tunnels": []any{}, "notices": []any{},
	}})
	if !status.Running || status.AgentID != "agent-id" || status.Version != "2.0.2" {
		t.Fatalf("running status = %+v", status)
	}
}

func TestIPCRejectsUnknownOrMismatchedVersion(t *testing.T) {
	for _, version := range []string{"3", "4"} {
		buf := bytes.NewBufferString(`{"message_kind":"hello","data":{"protocol":{"ipc_version":` + version + `}}}
{"message_kind":"response","data":{"ipc_version":2,"request_id":1,"response":{"type":"state","data":{"state":"running"}}}}`)
		if status, err := queryAgentStatus(buf); !errors.Is(err, errUnsupportedIPC) || status.Running {
			t.Fatalf("wrong protocol accepted: %+v %v", status, err)
		}
	}
}

func TestAgentSocketPathWindowsNamedPipe(t *testing.T) {
	home := `C:\BonghosPlayitTest\home`
	path := agentSocketPath(home, "windows")
	if len(path) < len(`\\.\pipe\bonghos-playit-`) || path[:len(`\\.\pipe\bonghos-playit-`)] != `\\.\pipe\bonghos-playit-` {
		t.Fatalf("windows socket path = %q, want named pipe", path)
	}
	if again := agentSocketPath(home, "windows"); again != path {
		t.Fatalf("windows socket path not stable: %q vs %q", path, again)
	}
	if other := agentSocketPath(`C:\Other\home`, "windows"); other == path {
		t.Fatalf("different homes share pipe %q", path)
	}
	if unix := agentSocketPath("/srv/bonghos", "linux"); unix != "/srv/bonghos/system/runtime/playit/playitd.sock" {
		t.Fatalf("unix socket path = %q", unix)
	}
}

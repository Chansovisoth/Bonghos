package app

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/runtime/console"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

func TestHytaleRestartReloadsSavedNetworkSettings(t *testing.T) {
	t.Setenv("BONGHOS_NO_SYSTEMD", "1")
	env := newTestEnv(t)
	client := updateOwner(t, env)
	inst, root, _ := updateFixture(t, env, game.Hytale)
	profile, _ := game.Lookup(game.Hytale)
	reservePort := func() (net.PacketConn, int) {
		t.Helper()
		listener, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = listener.Close() })
		return listener, listener.LocalAddr().(*net.UDPAddr).Port
	}
	original, originalPort := reservePort()
	conflict, newPort := reservePort()
	_ = original.Close()

	settings := func(port int) string { return fmt.Sprintf("port=%d\nbind-address=127.0.0.1\n", port) }
	writeUpdateFixture(t, root, map[string]string{
		"Assets.zip": "fixture", "Server/HytaleServer.jar": "fixture",
		"hytale-network.properties": settings(originalPort),
	})
	inst.JavaSelection = filepath.Join(t.TempDir(), "java")
	t.Setenv("PATH", filepath.Dir(inst.JavaSelection)+":"+os.Getenv("PATH"))
	const launcher = `#!/bin/sh
for argument in "$@"; do bind="$argument"; done
printf 'Fixture bound %s\n' "$bind"
echo 'Hytale Server Booted!'
IFS= read -r line
[ "$line" = stop ]
`
	if err := os.WriteFile(inst.JavaSelection, []byte(launcher), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := env.app.Instances.Update(inst); err != nil {
		t.Fatal(err)
	}
	sup := supervisor.New(supervisor.Config{
		Home: env.home, ServerDir: root, InstanceID: inst.ID, RuntimeID: inst.ID,
		Profile: profile, RestartPolicy: "on-failure", RestartDelaySeconds: 1, GracefulStopSeconds: 1,
		PrepareLaunch: func(ctx context.Context) (game.Launch, func(), error) {
			return PrepareSupervisorLaunch(ctx, env.home, env.app.DB, inst, profile)
		},
	})
	socket := &console.Server{Home: env.home, ServerID: inst.ID, Sup: sup}
	if err := socket.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(socket.Close)
	done := make(chan error, 1)
	go func() { done <- sup.Run(t.Context()) }()
	t.Cleanup(func() {
		_ = sup.Stop(true)
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(4 * time.Second):
			t.Error("test supervisor did not stop")
		}
	})
	wait := func(port int, previous string) supervisor.PersistedState {
		t.Helper()
		bind := fmt.Sprintf("Fixture bound 127.0.0.1:%d", port)
		for deadline := time.Now().Add(7 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			state, ps := env.app.RunnerFor(inst.ID).State()
			if state == "running" && ps.StartedAt != previous && len(ps.Endpoints) == 1 && ps.Endpoints[0].Port == port {
				history, _, unsubscribe := sup.Subscribe()
				unsubscribe()
				for _, line := range history {
					if line == bind {
						return *ps
					}
				}
			}
		}
		t.Fatalf("server did not launch with UDP %d: %+v", port, sup.Snapshot())
		return supervisor.PersistedState{}
	}
	first := wait(originalPort, "")
	prefix := fmt.Sprintf("/api/servers/%d", inst.ID)
	savePort := func(port int) {
		t.Helper()
		status, body := client.do(http.MethodPost, prefix+"/files/content",
			map[string]string{"path": "hytale-network.properties", "content": settings(port)}, nil)
		if status != http.StatusOK {
			t.Fatalf("save port: %d %s", status, body)
		}
	}
	savePort(newPort)
	if status, body := client.do(http.MethodPost, prefix+"/restart", nil, nil); status != http.StatusConflict || !strings.Contains(body, "address already in use") {
		t.Fatalf("occupied-port restart: %d %s", status, body)
	}
	if snapshot := sup.Snapshot(); snapshot.State != supervisor.StateRunning || snapshot.ScriptPID != first.ScriptPID {
		t.Fatalf("a port conflict interrupted the running server: %+v", snapshot)
	}

	_ = conflict.Close()
	if status, body := client.do(http.MethodPost, prefix+"/restart", nil, nil); status != http.StatusOK {
		t.Fatalf("restart with saved port: %d %s", status, body)
	}
	second := wait(newPort, first.StartedAt)
	savePort(originalPort)
	if err := sup.SendCommand("crash"); err != nil {
		t.Fatal(err)
	}
	wait(originalPort, second.StartedAt)
}

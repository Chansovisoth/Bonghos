package app

import (
	"bufio"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/runtime/console"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

type validationGame struct {
	kind    string
	ready   string
	join    string
	leave   string
	command string
}

var validationGames = []validationGame{
	{game.VanillaJava, "[12:00:00] [Server thread/INFO]: Done (1s)!", "[12:00:01] [Server thread/INFO]: Example joined the game", "[12:00:02] [Server thread/INFO]: Example left the game", "list"},
	{game.ModdedJava, "[21Dec2026 12:00:00.000] [Server thread/INFO] [net.minecraft.server.MinecraftServer/]: Done (1s)!", "[21Dec2026 12:00:01.001] [Server thread/INFO] [net.minecraft.server.MinecraftServer/]: Example joined the game", "[21Dec2026 12:00:02.001] [Server thread/INFO] [net.minecraft.server.MinecraftServer/]: Example left the game", "list"},
	{game.Terraria, ": Server started", ": Example has joined.", ": Example has left.", "playing"},
	{game.Hytale, "[2020/12/10 20:30:01   INFO] [HytaleServer] Hytale Server Booted", hytaleJoin, hytaleLeave, "who"},
}

func TestConsolePlayersGameFixture(t *testing.T) {
	kind := os.Getenv("BONGHOS_VALIDATION_GAME")
	if kind == "" {
		t.Skip("child fixture")
	}
	for _, item := range validationGames {
		if item.kind != kind {
			continue
		}
		fmt.Println(item.ready)
		scan := bufio.NewScanner(os.Stdin)
		for scan.Scan() {
			switch scan.Text() {
			case item.command:
				fmt.Println(item.join)
			case "test-leave":
				fmt.Println(item.leave)
			case "stop", "exit":
				return
			}
		}
		return
	}
	t.Fatalf("unknown fixture %q", kind)
}

func TestConsolePlayersIntegration(t *testing.T) {
	for _, item := range validationGames {
		t.Run(item.kind, func(t *testing.T) {
			env := newTestEnv(t)
			client := updateOwner(t, env)
			inst, root, _ := updateFixture(t, env, item.kind)
			profile, err := game.Lookup(item.kind)
			if err != nil {
				t.Fatal(err)
			}
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			s := supervisor.New(supervisor.Config{
				Home: env.home, ServerDir: root, InstanceID: inst.ID, RuntimeID: inst.ID,
				Profile: profile, RestartPolicy: "never", GracefulStopSeconds: 2,
				Launch: game.Launch{Args: []string{executable, "-test.run=^TestConsolePlayersGameFixture$"}, Env: []string{"BONGHOS_VALIDATION_GAME=" + item.kind}},
			})
			// A stale legacy supervisor marker may coexist with a new scoped pipe.
			if err = config.AtomicWrite(config.SupervisorState(env.home, 0), []byte(fmt.Sprintf("{\"instance_id\":%d}", inst.ID)), 0600); err != nil {
				t.Fatal(err)
			}
			if err = os.MkdirAll(filepath.Dir(config.SupervisorSocket(env.home, inst.ID)), 0700); err != nil {
				t.Fatal(err)
			}
			transport := &console.Server{Home: env.home, ServerID: inst.ID, Sup: s}
			if err = transport.Start(); err != nil {
				t.Fatal(err)
			}
			defer transport.Close()
			exited := make(chan error, 1)
			go func() { exited <- s.Run(t.Context()) }()
			t.Cleanup(func() {
				select {
				case err := <-exited:
					if err != nil {
						t.Error(err)
					}
					return
				default:
				}
				_ = s.ForceStop()
				select {
				case <-exited:
				case <-time.After(5 * time.Second):
					t.Error("fixture did not exit")
				}
			})
			runner := env.app.RunnerFor(inst.ID)
			deadline := time.Now().Add(10 * time.Second)
			for {
				if state, _ := runner.State(); state == "running" {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("failed to reach running state: %+v", s.Snapshot())
				}
				time.Sleep(40 * time.Millisecond)
			}
			runner.attachConsole()
			scope := "/api/servers/" + strconv.FormatInt(inst.ID, 10)
			send := func(cmd string) {
				t.Helper()
				if status, body := client.do(http.MethodPost, scope+"/command", map[string]string{"command": cmd}, nil); status != 200 {
					t.Fatalf("console command %q: %d %s", cmd, status, body)
				}
			}
			verify := func(online bool) {
				t.Helper()
				for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); time.Sleep(40 * time.Millisecond) {
					var out struct {
						Players []struct {
							Username string
							Online   bool
						}
					}
					if status, body := client.do(http.MethodGet, scope+"/players", nil, &out); status != 200 {
						t.Fatalf("players: %d %s", status, body)
					}
					for _, item := range out.Players {
						if item.Username == "Example" && item.Online == online {
							return
						}
					}
				}
				t.Fatalf("players API did not show fixture online=%t", online)
			}
			command := item.command
			if item.kind == game.Terraria {
				command = "/" + command
			}
			send(command)
			verify(true)
			send("test-leave")
			verify(false)
		})
	}
}

package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/runtime/console"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

const (
	hytaleUserID = "12345678-abcd-1234-abcd-0123456789ab"
	hytaleJoin   = "[2020/12/10 20:30:48   INFO] [World|default] Player 'Example' joined world 'default' at location ( 6.0 1.0 3.0) (" + hytaleUserID + ")"
	hytaleLeave  = "[2020/12/10 20:34:48   INFO] [Universe|P] Removing player 'Example' (" + hytaleUserID + ")"
)

func TestHytalePlayersScopedHistoryAndAccess(t *testing.T) {
	env := newTestEnv(t)
	c := updateOwner(t, env)
	other := createScopedFixture(t, env.app, "other")
	inst, root, _ := updateFixture(t, env, game.Hytale)
	if err := env.app.Instances.SetActive(other.ID); err != nil {
		t.Fatal(err)
	}
	writeUpdateFixture(t, root, map[string]string{
		"Server/HytaleServer.jar":           "fixture",
		"Server/config.json":                `{"MaxPlayers":73}`,
		"Server/logs/2020-12-10_server.log": strings.Join([]string{hytaleJoin, strings.ReplaceAll(hytaleJoin, "20:30", "20:32"), hytaleLeave, hytaleLeave}, "\n"),
		"Server/permissions.json":           `{"users":{"` + hytaleUserID + `":{"groups":["Other"],"permissions":["custom.permission"]}},"custom":9007199254740993}`,
	})
	path := fmt.Sprintf("/api/servers/%d/players", inst.ID)
	type player struct {
		game.HytaleAccess
		Username, UUID string
		Online, Hytale bool
		First          string `json:"first_seen_at"`
		Last           string `json:"last_seen_at"`
		Seconds        int    `json:"observed_playtime_seconds"`
	}
	list := func() []player {
		t.Helper()
		var result struct{ Players []player }
		if status, body := c.do("GET", path, nil, &result); status != 200 {
			t.Fatalf("list %d %s", status, body)
		}
		return result.Players
	}
	act := func(action, name string, want int) {
		t.Helper()
		status, body := c.do("POST", path+"/action", map[string]string{"action": action, "username": name, "reason": "Rule violation"}, nil)
		if status != want || (want == 200 && !strings.Contains(body, `"saved_for_next_start":true`)) {
			t.Fatalf("%s: %d %s", action, status, body)
		}
	}
	if status, body := c.do("GET", fmt.Sprintf("/api/servers/%d/overview", inst.ID), nil, nil); status != 200 || !strings.Contains(body, `"max_players":"73"`) || !strings.Contains(body, `"player_management":true`) {
		t.Fatal(status, body)
	}
	for range 2 {
		players := list()
		if len(players) != 1 {
			t.Fatalf("history: %+v", players)
		}
		p := players[0]
		if p.Username != "Example" || p.UUID != hytaleUserID || p.Online || !p.Hytale || p.First != "2020-12-10T20:30:48Z" || p.Last != "2020-12-10T20:34:48Z" || p.Seconds != 240 {
			t.Fatalf("player: %+v", p)
		}
		// Simulate a new panel reading the same logs.
		(&Runner{app: env.app, id: inst.ID}).loadHytaleHistory(root)
	}
	for _, action := range []string{"op", "ban", "whitelist_add"} {
		act(action, "eXample", 200)
	}
	if p := list()[0]; !p.OP || !p.Whitelisted || !p.Banned {
		t.Fatalf("missing access: %+v", p)
	}
	for _, action := range []string{"deop", "pardon", "whitelist_remove"} {
		act(action, hytaleUserID, 200)
	}
	if p := list()[0]; p.OP || p.Whitelisted || p.Banned {
		t.Fatalf("failed revoke: %+v", p)
	}
	data, _ := os.ReadFile(filepath.Join(root, "Server", "permissions.json"))
	for _, value := range []string{"Other", "custom.permission", "9007199254740993"} {
		if !strings.Contains(string(data), value) {
			t.Fatalf("lost %s: %s", value, data)
		}
	}
	act("kick", hytaleUserID, 409)
	act("op", "NewUser", 400)
	const unseen = "10000000-abcd-1234-abcd-0123456789ab"
	act("whitelist_add", unseen, 200)
	if players := list(); len(players) != 2 || players[1].UUID != unseen || !players[1].Whitelisted || players[1].First != "" {
		t.Fatalf("unseen: %+v", players)
	}
	act("whitelist_remove", unseen, 200)
	if len(list()) != 1 {
		t.Fatal("unseen player still listed")
	}
	env.app.RunnerFor(inst.ID).recordHytaleJoin("Renamed", hytaleUserID, time.Now().UTC())
	if players := list(); len(players) != 1 || players[0].Username != "Renamed" || !players[0].Online || players[0].First != "2020-12-10T20:30:48Z" {
		t.Fatalf("lost history after rename: %+v", players)
	}
	if _, body := c.do("GET", "/api/players", nil, nil); strings.Contains(body, hytaleUserID) {
		t.Fatal("history leaked to another server")
	}
	for _, name := range []string{"ops.json", "whitelist.json", "banned-players.json", "permissions.json", "bans.json"} {
		if _, err := os.Stat(filepath.Join(other.AbsoluteDir(env.home), name)); err == nil {
			t.Fatal("wrote to active server", name)
		}
	}
}

func TestHytalePlayersRunningCommands(t *testing.T) {
	env := newTestEnv(t)
	c := updateOwner(t, env)
	inst, root, _ := updateFixture(t, env, game.Hytale)
	writeUpdateFixture(t, root, map[string]string{"logs/history_server.log": hytaleJoin + "\n" + hytaleLeave})
	profile, _ := game.Lookup(game.Hytale)
	// Use the real supervisor and socket protocol with a stand-in server
	// that writes the exact commands it received to the fixture directory.
	sup := supervisor.New(supervisor.Config{Home: env.home, InstanceID: inst.ID, RuntimeID: inst.ID,
		Profile: profile, ServerDir: root, RestartPolicy: "never", GracefulStopSeconds: 1,
		Launch: game.Launch{Dir: root, Args: []string{"/bin/sh", "-c", `
			echo "Hytale Server Booted!"
			while IFS= read -r cmd; do
				[ "$cmd" = stop ] && exit 0
				printf '%s\n' "$cmd" >> received
			done
		`}},
	})
	socket := &console.Server{Home: env.home, ServerID: inst.ID, Sup: sup}
	if err := socket.Start(); err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- sup.Run(ctx) }()
	defer func() {
		_ = sup.Stop(true)
		cancel()
		select {
		case <-done:
		case <-time.After(4 * time.Second):
			t.Error("fixture did not stop")
		}
	}()
	wait := func(check func() bool) {
		t.Helper()
		for until := time.Now().Add(4 * time.Second); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
			if check() {
				return
			}
		}
		t.Fatal("timed out waiting for Hytale fixture")
	}
	wait(func() bool { state, _ := env.app.RunnerFor(inst.ID).State(); return state == "running" })
	path := fmt.Sprintf("/api/servers/%d/players/action", inst.ID)
	for _, tc := range []struct{ action, target string }{
		{"kick", hytaleUserID}, {"ban", "NewUser"}, {"pardon", hytaleUserID}, {"op", "Example"}, {"deop", hytaleUserID},
		{"whitelist_add", "NewUser"}, {"whitelist_remove", hytaleUserID},
	} {
		code, body := c.do("POST", path, map[string]string{"action": tc.action, "username": tc.target, "reason": "Rule violation"}, nil)
		if code != 200 || !strings.Contains(body, `"saved_for_next_start":false`) {
			t.Fatal(tc, code, body)
		}
	}
	var commands string
	wait(func() bool {
		b, _ := os.ReadFile(filepath.Join(root, "received"))
		commands = string(b)
		return strings.Count(commands, "\n") >= 7
	})
	want := strings.Join([]string{"kick " + hytaleUserID, "ban NewUser Rule violation", "unban " + hytaleUserID,
		"op add " + hytaleUserID, "op remove " + hytaleUserID, "whitelist add NewUser", "whitelist remove " + hytaleUserID, ""}, "\n")
	if commands != want {
		t.Fatalf("received %q, want %q", commands, want)
	}
	for _, file := range []string{"permissions.json", "bans.json"} {
		if _, err := os.Stat(filepath.Join(root, file)); !os.IsNotExist(err) {
			t.Fatal("wrote access file on running server", file)
		}
	}
}

func TestHytalePlayersReconnect(t *testing.T) {
	env := newTestEnv(t)
	inst, root, _ := updateFixture(t, env, game.Hytale)
	r := env.app.RunnerFor(inst.ID)
	run := func(day int) {
		ps := fmt.Sprintf(`{"instance_id":%d,"state":"running","script_pid":%d,"pgid":%d,"started_at":"2020-12-%02dT19:00:00Z"}`, inst.ID, os.Getpid(), syscall.Getpgrp(), day)
		if err := config.AtomicWrite(config.SupervisorState(env.home, inst.ID), []byte(ps), 0600); err != nil {
			t.Fatal(err)
		}
	}
	online := func(want bool) string {
		t.Helper()
		var id, started string
		var actual bool
		if err := env.app.DB.QueryRow("SELECT uuid,is_online,coalesce(current_session_started_at,'') FROM players WHERE username='Example' AND instance_id=?", inst.ID).Scan(&id, &actual, &started); err != nil || id != hytaleUserID || actual != want {
			t.Fatalf("id %q online %v, want %v: %v", id, actual, want, err)
		}
		return started
	}
	run(10)
	// An ongoing session can predate the console's 500-line buffer.
	writeUpdateFixture(t, root, map[string]string{"logs/2020-12-10_server.log": hytaleJoin})
	r.recoverHytaleSessions(root)
	if online(true) != "2020-12-10T20:30:48Z" {
		t.Fatal("lost join outside the replay buffer")
	}
	writeUpdateFixture(t, root, map[string]string{"logs/2020-12-10_server.log": hytaleJoin + "\n" + hytaleLeave})
	(&Runner{app: env.app, id: inst.ID}).recoverHytaleSessions(root)
	online(false)
	var duration int
	if err := env.app.DB.QueryRow("SELECT observed_playtime_seconds FROM players WHERE instance_id=?", inst.ID).Scan(&duration); err != nil || duration != 240 {
		t.Fatalf("replayed duration = %d, %v", duration, err)
	}
	r.handleHytalePlayerLine(hytaleJoin, false)
	r.recoverHytaleSessions(root)
	started := online(true)
	r.handleHytalePlayerLine(hytaleJoin, true)
	r.recoverHytaleSessions(root)
	if online(true) != started {
		t.Fatal("replay reset session")
	}
	r.handleHytalePlayerLine(hytaleLeave, true)
	online(false)
	r.handleHytalePlayerLine(hytaleJoin, true)
	online(true)
	run(11)
	r.recoverHytaleSessions(root)
	online(false)
}

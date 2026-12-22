package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/bot"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
)

func TestBotRoutesFourServersAndSharedOperations(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)
	config, err := env.app.Bots.Create(bot.CreateInput{
		Name: "Community alerts", Provider: bot.ProviderDiscord, Token: "discord_bot_token_for_route_test",
		Enabled: true, NotifyServerStarted: true, NotifyServerStopped: true, NotifyPlayerJoined: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	prefix := fmt.Sprintf("/api/bots/%d/routes", config.ID)
	const operations = "123456789012345685"
	games := []string{game.VanillaJava, game.Bedrock, game.Hytale, game.Terraria}
	names := []string{"Survival", "Bedrock", "Hytale", "Terraria"}
	ids, channels := make([]int64, len(games)), make([]string, len(games))
	connect := func(channel, name string) {
		t.Helper()
		err := env.app.Bots.SetDiscordDestination(config.ID, bot.Destination{
			ID: channel, Name: name, Type: "channel", GuildID: "223456789012345678", GuildName: "Community",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for i, name := range names {
		server := env.newServerProject(t, strings.ToLower(name))
		server.DisplayName = name
		if _, err := env.app.DB.Exec("UPDATE instances SET server_type=? WHERE id=?", games[i], server.ID); err != nil {
			t.Fatal(err)
		}
		if err := env.app.Instances.Update(server); err != nil {
			t.Fatal(err)
		}
		ids[i], channels[i] = server.ID, fmt.Sprintf("12345678901234568%d", i)
		connect(channels[i], strings.ToLower(name))
	}
	connect(operations, "operations")
	if err := env.app.Instances.SetActive(ids[1]); err != nil {
		t.Fatal(err)
	}
	if targets, err := env.app.Bots.TargetsFor(bot.EventServerStarted, ids[1]); err != nil || len(targets) != 0 {
		t.Fatalf("registered but unassigned destination received targets: %+v, %v", targets, err)
	}
	if code, body := client.do(http.MethodPost, prefix, map[string]any{"destination_id": channels[0], "server_id": ids[0]}, nil); code != http.StatusBadRequest {
		t.Fatalf("unapproved route accepted: %d %s", code, body)
	}
	for _, dest := range append(channels, operations) {
		approval := fmt.Sprintf("/api/bots/%d/destinations/%s/approve", config.ID, dest)
		if code, body := client.do(http.MethodPost, approval, map[string]int64{"thread_id": 0}, nil); code != http.StatusOK {
			t.Fatalf("approve destination: %d %s", code, body)
		}
	}
	create := func(destination string, serverID int64) bot.Route {
		t.Helper()
		var route bot.Route
		code, body := client.do(http.MethodPost, prefix, map[string]any{"destination_id": destination, "server_id": serverID}, &route)
		if code != http.StatusCreated || route.ID == 0 {
			t.Fatalf("create route: %d %s", code, body)
		}
		return route
	}
	patch := func(route bot.Route, values map[string]any, status int) {
		t.Helper()
		if got, body := client.do(http.MethodPatch, fmt.Sprintf("%s/%d", prefix, route.ID), values, nil); got != status {
			t.Fatalf("patch route: got %d want %d: %s", got, status, body)
		}
	}
	for i, channel := range channels {
		route := create(channel, ids[i])
		if games[i] == game.Bedrock {
			if route.NotifyPlayerJoined {
				t.Fatalf("unsupported event enabled on %s", games[i])
			}
			patch(route, map[string]any{"notify_player_joined": true}, http.StatusBadRequest)
		} else if !route.NotifyPlayerJoined {
			t.Fatalf("expected join support for %s", games[i])
		}
	}
	javaOps, terrariaOps := create(operations, ids[0]), create(operations, ids[3])
	patch(javaOps, map[string]any{"notify_server_stopped": false}, http.StatusOK)
	patch(terrariaOps, map[string]any{"notify_server_started": false}, http.StatusOK)
	if code, body := client.do(http.MethodPost, prefix, map[string]any{"destination_id": operations, "server_id": ids[0]}, nil); code != http.StatusConflict {
		t.Fatalf("duplicate route: %d %s", code, body)
	}

	type delivery struct{ path, message string }
	deliveries := make(chan delivery, 16)
	var status atomic.Int64
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Content string `json:"content"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		deliveries <- delivery{r.URL.Path, request.Content}
		switch status.Load() {
		case 429:
			w.WriteHeader(http.StatusTooManyRequests)
		case 403:
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"code":50001}`))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer provider.Close()
	env.app.BotNotify.Sender.DiscordBaseURL = provider.URL
	env.app.BotNotify.Sender.DiscordFallbackBaseURL = ""

	expected := make(map[string]string)
	for i, id := range ids {
		expected["/channels/"+channels[i]+"/messages"] = names[i]
		env.app.notifyBotEvent(bot.EventServerStarted, id, "")
	}
	expected["/channels/"+operations+"/messages"] = names[0]
	for range 5 {
		select {
		case message := <-deliveries:
			if name := expected[message.path]; name == "" || !strings.Contains(message.message, name+" is fully started") {
				t.Fatalf("unexpected delivery: %+v", message)
			}
			delete(expected, message.path)
		case <-time.After(2 * time.Second):
			t.Fatalf("missing deliveries: %v", expected)
		}
	}
	targets, err := env.app.Bots.TargetsFor(bot.EventServerStopped, ids[3])
	if err != nil || len(targets) != 2 || targets[1].DestinationID != operations {
		t.Fatalf("Terraria stop targets = %+v, %v", targets, err)
	}
	targets, err = env.app.Bots.TargetsFor(bot.EventServerStopped, ids[0])
	if err != nil || len(targets) != 1 || targets[0].DestinationID != channels[0] {
		t.Fatalf("Java stop targets = %+v, %v", targets, err)
	}
	env.app.RunnerFor(ids[0]).handleConsoleLine("[12:00:00] [Server thread/INFO]: Alex joined the game", false)
	select {
	case message := <-deliveries:
		t.Fatalf("unexpected duplicate or replay delivery: %+v", message)
	case <-time.After(100 * time.Millisecond):
	}

	patch(terrariaOps, map[string]any{"notify_server_stopped": false}, http.StatusOK)
	testPath := fmt.Sprintf("%s/%d/test", prefix, terrariaOps.ID)
	for _, check := range []struct{ provider, api int }{{0, 200}, {429, 502}, {403, 409}} {
		status.Store(int64(check.provider))
		if code, body := client.do(http.MethodPost, testPath, nil, nil); code != check.api {
			t.Fatalf("test response: %d %s, want %d", code, body, check.api)
		}
		select {
		case message := <-deliveries:
			if message.path != "/channels/"+operations+"/messages" || !strings.Contains(message.message, "Game server: Terraria") {
				t.Fatalf("incorrect test delivery: %+v", message)
			}
		default:
			t.Fatal("test did not reach its destination")
		}
	}
	if code, body := client.do(http.MethodPost, testPath, nil, nil); code != http.StatusConflict {
		t.Fatalf("test disconnected route: %d %s", code, body)
	}
	select {
	case message := <-deliveries:
		t.Fatalf("disconnected test contacted provider: %+v", message)
	default:
	}

	connect(operations, "renamed-operations")
	current, err := env.app.Bots.ByID(config.ID)
	if err != nil || len(current.Routes) != 6 || len(current.Destinations) != 5 ||
		current.Destinations[4].Name != "renamed-operations" || !current.Destinations[4].Connected ||
		current.Routes[5].ID != terrariaOps.ID || current.Routes[5].NotifyServerStopped {
		t.Fatalf("reconnection changed route or destination settings: %+v, %v", current, err)
	}
}

func TestHytalePlayerNotifications(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)
	srv := env.newServerProject(t, "hytale")
	other := env.newServerProject(t, "other")
	if err := env.app.Instances.SetActive(other.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.DB.Exec("UPDATE instances SET server_type=?,display_name='Hytale Friends' WHERE id=?", game.Hytale, srv.ID); err != nil {
		t.Fatal(err)
	}
	startRun := func(day int) {
		t.Helper()
		state := fmt.Sprintf(`{"instance_id":%d,"state":"running","started_at":"2026-12-%02dT10:00:00Z"}`, srv.ID, day)
		if err := config.AtomicWrite(config.SupervisorState(env.app.Home, srv.ID), []byte(state), 0600); err != nil {
			t.Fatal(err)
		}
	}
	startRun(10)
	const channel = "123456789012345685"
	const chat = "-1004444444444"
	for _, target := range []struct {
		provider, token, dest string
		thread                int64
	}{
		{bot.ProviderDiscord, "discord_bot_token_for_route_test", channel, 0},
		{bot.ProviderTelegram, "123456789:telegram_topic_route_test", chat, 23},
	} {
		b, err := env.app.Bots.Create(bot.CreateInput{Name: target.provider, Provider: target.provider, Token: target.token, Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		if target.provider == bot.ProviderDiscord {
			err = env.app.Bots.SetDiscordDestination(b.ID, bot.Destination{ID: channel, Name: "staff", Type: "channel", GuildID: "223456789012345678", GuildName: "Community"})
		} else {
			err = env.app.Bots.SetTelegramDestination(b.ID, bot.Destination{ID: chat, Name: "Community", ThreadID: target.thread})
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := env.app.Bots.ApproveDestination(b.ID, target.dest, target.thread); err != nil {
			t.Fatal(err)
		}
		route, err := env.app.Bots.CreateRoute(b.ID, target.dest, target.thread, srv.ID)
		if err != nil {
			t.Fatal(err)
		}
		path := fmt.Sprintf("/api/bots/%d/routes/%d", b.ID, route.ID)
		values := map[string]bool{"notify_player_joined": true, "notify_player_left": true}
		if code, body := client.do(http.MethodPatch, path, values, nil); code != 200 {
			t.Fatalf("enable events: %d %s", code, body)
		}
	}

	deliveries := make(chan string, 32)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var message struct {
			Content string
			Text    string
			Chat    string `json:"chat_id"`
			Thread  int64  `json:"message_thread_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
			t.Error(err)
		}
		switch {
		case r.URL.Path == "/channels/"+channel+"/messages":
			deliveries <- "discord:" + message.Content
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(r.URL.Path, "/sendMessage") && message.Chat == chat && message.Thread == 23:
			deliveries <- "telegram:" + message.Text
			_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
		default:
			t.Error("unexpected destination")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer provider.Close()
	sender := env.app.BotNotify.Sender
	sender.DiscordBaseURL, sender.DiscordFallbackBaseURL, sender.TelegramBaseURL = provider.URL, "", provider.URL
	expect := func(action string) {
		t.Helper()
		remaining := map[string]bool{"telegram": true, "discord": true}
		for len(remaining) > 0 {
			select {
			case msg := <-deliveries:
				key, text, _ := strings.Cut(msg, ":")
				if !remaining[key] || !strings.Contains(text, "Example "+action+" Hytale Friends.") {
					t.Fatalf("unexpected %s delivery: %s", action, msg)
				}
				delete(remaining, key)
			case <-time.After(2 * time.Second):
				t.Fatalf("missing %s for %v", action, remaining)
			}
		}
	}
	// Sanitized Hytale console output. World changes do not end the session.
	const prefix = "[2026/12/10 20:30:48   INFO]                  "
	const uuid = " (00000000-0000-0000-0000-000000000001)"
	const join = prefix + "[World|default] Player 'Example' joined world 'default' at location ( 6.825E+2  1.220E+2  3.945E+2)" + uuid
	const leave = prefix + "[Universe|P] Removing player 'Example'" + uuid
	line := env.app.RunnerFor(srv.ID).handleConsoleLine
	line(prefix+"[Universe|P] Adding player 'Example'"+uuid, true)
	line(prefix+"[Chat] "+join, true)
	line(leave, true)
	line(join, false)
	line(leave, false)
	line(join, true)
	expect("joined")
	line(join, false)
	line(strings.ReplaceAll(join, "default", "instance"), true)
	line(prefix+"[PlayerSystems] Removing player 'Example' from world 'instance'"+uuid, true)
	line(leave, true)
	expect("left")
	line(leave, true)
	line(join, false)
	line(leave, true)
	expect("left")
	line(join, true)
	expect("joined")
	startRun(11)
	line(leave, true)
	line(join, true)
	expect("joined")
	select {
	case msg := <-deliveries:
		t.Fatalf("duplicate or replay delivery: %s", msg)
	case <-time.After(100 * time.Millisecond):
	}
}

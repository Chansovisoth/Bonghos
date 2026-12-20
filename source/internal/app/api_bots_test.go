package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/bot"
)

func TestBotAPIEncryptsTokenAndSupportsToggles(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)

	const token = "123456789:telegram_api_secret_token"
	var created bot.Config
	status, body := client.do(http.MethodPost, "/api/bots", map[string]any{
		"name": "Server alerts", "provider": "telegram", "token": token,
		"destination_id": "-1001234567890", "enabled": true,
		"notify_server_started": true, "notify_server_stopped": true,
		"notify_player_joined": true, "notify_player_left": true,
	}, &created)
	if status != http.StatusCreated {
		t.Fatalf("create bot: %d %s", status, body)
	}
	if !created.TokenConfigured || strings.Contains(body, token) {
		t.Fatalf("token was not safely redacted: %s", body)
	}

	var encrypted []byte
	if err := env.app.DB.QueryRow(`SELECT token_enc FROM notification_bots WHERE id=?`, created.ID).Scan(&encrypted); err != nil {
		t.Fatal(err)
	}
	if string(encrypted) == token || strings.Contains(string(encrypted), "api_secret") {
		t.Fatal("database stored plaintext bot token")
	}
	status, body = client.do(http.MethodPatch, "/api/bots/"+itoa(created.ID), map[string]any{
		"provider": "discord",
	}, nil)
	if status != http.StatusBadRequest || !strings.Contains(body, "cannot be changed") {
		t.Fatalf("change provider: %d %s", status, body)
	}

	var updated bot.Config
	status, body = client.do(http.MethodPatch, "/api/bots/"+itoa(created.ID), map[string]any{
		"enabled": false, "notify_player_joined": false,
	}, &updated)
	if status != http.StatusOK || updated.Enabled || updated.NotifyPlayerJoined {
		t.Fatalf("patch bot: %d %s %+v", status, body, updated)
	}
	status, body = client.do(http.MethodPost, "/api/bots/"+itoa(created.ID)+"/test", map[string]any{}, nil)
	if status != http.StatusConflict || !strings.Contains(body, "disabled") {
		t.Fatalf("test disabled bot: %d %s", status, body)
	}

	var listed []*bot.Config
	status, body = client.do(http.MethodGet, "/api/bots", nil, &listed)
	if status != http.StatusOK || len(listed) != 1 || strings.Contains(body, token) {
		t.Fatalf("list bots: %d %s", status, body)
	}
	status, body = client.do(http.MethodPatch, "/api/bots/"+itoa(created.ID)+"/destinations/"+created.DestinationID+"/events",
		map[string]any{"notify_player_joined": true}, nil)
	if status != http.StatusOK {
		t.Fatalf("update destination notifications: %d %s", status, body)
	}
	status, body = client.do(http.MethodGet, "/api/bots", nil, &listed)
	if status != http.StatusOK || len(listed) != 1 || len(listed[0].Destinations) != 1 ||
		listed[0].NotifyPlayerJoined || listed[0].Destinations[0].NotifyPlayerJoined == nil || !*listed[0].Destinations[0].NotifyPlayerJoined {
		t.Fatalf("list destination notifications: %d %s", status, body)
	}

	status, body = client.do(http.MethodDelete, "/api/bots/"+itoa(created.ID), nil, nil)
	if status != http.StatusOK {
		t.Fatalf("delete bot: %d %s", status, body)
	}
}

func TestBotAPIEmptyListReturnsJSONArray(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)

	var listed []*bot.Config
	status, body := client.do(http.MethodGet, "/api/bots", nil, &listed)
	if status != http.StatusOK {
		t.Fatalf("list empty bots: %d %s", status, body)
	}
	if strings.TrimSpace(body) != "[]" {
		t.Fatalf("empty bot list JSON = %q, want []", body)
	}
	if listed == nil || len(listed) != 0 {
		t.Fatalf("decoded empty bot list = %#v, want non-nil empty slice", listed)
	}
}

func TestTelegramBotCanBeCreatedBeforeHereCommand(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)

	var created bot.Config
	status, body := client.do(http.MethodPost, "/api/bots", map[string]any{
		"name": "Telegram commands", "provider": "telegram",
		"token": "123456789:telegram_command_secret",
	}, &created)
	if status != http.StatusCreated || len(created.Destinations) != 0 || created.DestinationID != "" {
		t.Fatalf("create destination-free Telegram bot: %d %s %+v", status, body, created)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/getMe") {
			_, _ = w.Write([]byte(`{"ok":true,"result":{"username":"bonghos_test_bot"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":[]}`))
	}))
	defer provider.Close()
	env.app.BotNotify.Sender.TelegramBaseURL = provider.URL
	var discovery bot.TelegramDiscovery
	status, body = client.do(http.MethodPost, "/api/bots/"+itoa(created.ID)+"/telegram/discover", map[string]any{}, &discovery)
	if status != http.StatusOK || discovery.BotUsername != "bonghos_test_bot" {
		t.Fatalf("discover destination-free Telegram bot: %d %s %+v", status, body, discovery)
	}
}

func TestDiscordBotCanBeCreatedBeforeSlashCommand(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)

	var created bot.Config
	status, body := client.do(http.MethodPost, "/api/bots", map[string]any{
		"name": "Discord commands", "provider": "discord",
		"token": "discord_bot_token_for_command_setup", "enabled": true,
		"dns_server": "1.1.1.1",
	}, &created)
	if status != http.StatusCreated || len(created.Destinations) != 0 || created.DestinationID != "" || created.DNSServer != "1.1.1.1" {
		t.Fatalf("create destination-free Discord bot: %d %s %+v", status, body, created)
	}
	status, body = client.do(http.MethodPost, "/api/bots/"+itoa(created.ID)+"/test", map[string]any{}, nil)
	if status != http.StatusConflict || !strings.Contains(body, "no destinations") {
		t.Fatalf("test destination-free Discord bot: %d %s", status, body)
	}
	status, body = client.do(http.MethodPatch, "/api/bots/"+itoa(created.ID), map[string]any{"dns_server": ""}, &created)
	if status != http.StatusOK || created.DNSServer != "" {
		t.Fatalf("clear DNS server: %d %s %+v", status, body, created)
	}
	status, body = client.do(http.MethodPatch, "/api/bots/"+itoa(created.ID), map[string]any{"dns_server": "resolver.example"}, nil)
	if status != http.StatusBadRequest || !strings.Contains(body, "IP address") {
		t.Fatalf("invalid DNS server: %d %s", status, body)
	}
}

func TestBotInviteEndpointResolvesProviderLinkServerSide(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"result":{"username":"bonghos_test_bot"}}`))
	}))
	defer provider.Close()
	env.app.BotNotify.Sender.TelegramBaseURL = provider.URL
	const token = "123456789:telegram_invite_secret"
	var created bot.Config
	status, body := client.do(http.MethodPost, "/api/bots", map[string]any{
		"name": "Invite bot", "provider": "telegram", "token": token, "dns_server": "1.1.1.1",
	}, &created)
	if status != http.StatusCreated || created.DNSServer != "1.1.1.1" {
		t.Fatalf("create bot: %d %s", status, body)
	}
	var invite map[string]string
	status, body = client.do(http.MethodGet, "/api/bots/"+itoa(created.ID)+"/invite", nil, &invite)
	if status != http.StatusOK || invite["url"] != "https://t.me/bonghos_test_bot?startgroup" || strings.Contains(body, token) {
		t.Fatalf("invite response: %d %s", status, body)
	}
}

func TestBotAPIRejectsRolesWithoutBotPermission(t *testing.T) {
	for _, role := range []authorization.Role{
		authorization.RoleMember,
		authorization.RoleViewer,
	} {
		t.Run(string(role), func(t *testing.T) {
			env := newTestEnv(t)
			username := string(role)
			secret := env.createUser(username, "correct horse battery", role)
			client := env.newClient()
			client.mustLogin(username, "correct horse battery", secret)
			if status, _ := client.do(http.MethodGet, "/api/bots", nil, nil); status != http.StatusForbidden {
				t.Fatalf("%s GET /api/bots = %d, want 403", role, status)
			}
			if status, _ := client.do(http.MethodPost, "/api/bots/telegram/discover", map[string]any{"token": "not-used"}, nil); status != http.StatusForbidden {
				t.Fatalf("%s POST /api/bots/telegram/discover = %d, want 403", role, status)
			}
			if status, _ := client.do(http.MethodGet, "/api/bots/1/telegram/destinations/-1001/photo", nil, nil); status != http.StatusForbidden {
				t.Fatalf("%s GET Telegram group photo = %d, want 403", role, status)
			}
			if status, _ := client.do(http.MethodGet, "/api/bots/1/invite", nil, nil); status != http.StatusForbidden {
				t.Fatalf("%s GET bot invite = %d, want 403", role, status)
			}
		})
	}
}

func TestAdminCanAddEditListAndRemoveBots(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("admin", "correct horse battery", authorization.RoleAdmin)
	client := env.newClient()
	client.mustLogin("admin", "correct horse battery", secret)

	const token = "123456789:admin_bot_management_secret"
	var created bot.Config
	status, body := client.do(http.MethodPost, "/api/bots", map[string]any{
		"name": "Admin alerts", "provider": "telegram", "token": token,
	}, &created)
	if status != http.StatusCreated || created.Name != "Admin alerts" || strings.Contains(body, token) {
		t.Fatalf("admin create bot: %d %s %+v", status, body, created)
	}

	var updated bot.Config
	status, body = client.do(http.MethodPatch, "/api/bots/"+itoa(created.ID), map[string]any{
		"name": "Admin edited alerts", "enabled": false,
	}, &updated)
	if status != http.StatusOK || updated.Name != "Admin edited alerts" || updated.Enabled {
		t.Fatalf("admin edit bot: %d %s %+v", status, body, updated)
	}

	var listed []*bot.Config
	status, body = client.do(http.MethodGet, "/api/bots", nil, &listed)
	if status != http.StatusOK || len(listed) != 1 || listed[0].ID != created.ID {
		t.Fatalf("admin list bots: %d %s %+v", status, body, listed)
	}

	status, body = client.do(http.MethodDelete, "/api/bots/"+itoa(created.ID), nil, nil)
	if status != http.StatusOK {
		t.Fatalf("admin remove bot: %d %s", status, body)
	}
}

func TestTelegramBotDiscoveryAndMultipleDestinations(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)

	sent := 0
	updatesCalls := 0
	photo := []byte("\x89PNG\r\n\x1a\nprofile")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/getMe"):
			_, _ = w.Write([]byte(`{"ok":true,"result":{"username":"bonghos_test_bot"}}`))
		case strings.HasSuffix(r.URL.Path, "/getUpdates"):
			updatesCalls++
			if updatesCalls == 1 {
				_, _ = w.Write([]byte(`{"ok":true,"result":[
					{"message":{"message_id":42,"message_thread_id":42,"is_topic_message":true,"chat":{"id":-1001111111111,"type":"supergroup","title":"Projects","is_forum":true},"forum_topic_created":{"name":"Alerts"}}},
					{"message":{"message_id":43,"message_thread_id":42,"is_topic_message":true,"chat":{"id":-1001111111111,"type":"supergroup","title":"Projects","is_forum":true},"reply_to_message":{"forum_topic_created":{"name":"Alerts"}}}},
					{"message":{"message_id":45,"message_thread_id":45,"is_topic_message":true,"chat":{"id":-1001111111111,"type":"supergroup","title":"Projects","is_forum":true},"reply_to_message":{"forum_topic_created":{"name":"Alerts"}}}},
					{"my_chat_member":{"chat":{"id":-1002222222222,"type":"group","title":"Staff"}}}
				]}`))
			} else {
				_, _ = w.Write([]byte(`{"ok":true,"result":[
					{"message":{"message_id":44,"message_thread_id":42,"is_topic_message":true,"chat":{"id":-1001111111111,"type":"supergroup","title":"Projects","is_forum":true},"reply_to_message":{"forum_topic_created":{"name":"Alerts"}}}}
				]}`))
			}
		case strings.HasSuffix(r.URL.Path, "/getChat"):
			_, _ = w.Write([]byte(`{"ok":true,"result":{"id":-1001111111111,"type":"supergroup","title":"Projects","photo":{"small_file_id":"group-photo"}}}`))
		case strings.HasSuffix(r.URL.Path, "/getFile"):
			_, _ = w.Write([]byte(`{"ok":true,"result":{"file_path":"photos/group.png"}}`))
		case strings.HasPrefix(r.URL.Path, "/file/bot"):
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(photo)
		case strings.HasSuffix(r.URL.Path, "/sendMessage"):
			sent++
			_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	env.app.BotNotify.Sender.TelegramBaseURL = server.URL
	env.app.BotNotify.Sender.TelegramFileBaseURL = server.URL

	const token = "123456789:telegram_discovery_secret"
	var discovery bot.TelegramDiscovery
	status, body := client.do(http.MethodPost, "/api/bots/telegram/discover", map[string]any{"token": token}, &discovery)
	if status != http.StatusOK || len(discovery.Groups) != 2 || strings.Contains(body, token) {
		t.Fatalf("discover groups: %d %s %+v", status, body, discovery)
	}

	var created bot.Config
	status, body = client.do(http.MethodPost, "/api/bots", map[string]any{
		"name": "Telegram groups", "provider": "telegram", "token": token,
		"destinations":            discovery.Groups[:1],
		"discovered_destinations": discovery.Groups,
	}, &created)
	if status != http.StatusCreated || len(created.Destinations) != 1 || len(created.DiscoveredDestinations) != 2 || strings.Contains(body, token) {
		t.Fatalf("create multi-group bot: %d %s %+v", status, body, created)
	}
	for _, group := range created.DiscoveredDestinations {
		if group.DiscoveredAt == "" {
			t.Fatalf("created discovery has no stable timestamp: %+v", created.DiscoveredDestinations)
		}
	}
	var refreshed bot.TelegramDiscovery
	status, body = client.do(http.MethodPost, "/api/bots/"+itoa(created.ID)+"/telegram/discover", map[string]any{}, &refreshed)
	if status != http.StatusOK || len(refreshed.Groups) != 2 {
		t.Fatalf("persisted discovery refresh: %d %s %+v", status, body, refreshed)
	}
	for _, group := range refreshed.Groups {
		if group.ID == "-1001111111111" && len(group.Topics) != 1 {
			t.Fatalf("duplicate topic was persisted: %+v", group.Topics)
		}
	}
	if created.Destinations[0].PhotoFileID == "" {
		t.Fatalf("saved group photo metadata = %+v", created.Destinations)
	}
	// Older saved bots have no photo metadata. The image endpoint resolves the
	// current group photo directly so they do not need to be re-saved first.
	if _, err := env.app.DB.Exec(`UPDATE notification_bot_destinations SET photo_file_id='' WHERE bot_id=?`, created.ID); err != nil {
		t.Fatal(err)
	}
	status, body = client.do(http.MethodGet, "/api/bots/"+itoa(created.ID)+"/telegram/destinations/"+created.Destinations[0].ID+"/photo", nil, nil)
	if status != http.StatusOK || body != strings.TrimSpace(string(photo)) || strings.Contains(body, token) {
		t.Fatalf("group photo: %d %q", status, body)
	}

	status, body = client.do(http.MethodPost, "/api/bots/"+itoa(created.ID)+"/test", map[string]any{}, nil)
	if status != http.StatusOK || sent != 1 {
		t.Fatalf("test multi-group bot: %d %s, sent=%d", status, body, sent)
	}
}

func TestBotNotificationsIncludeServerAndPlayerNames(t *testing.T) {
	env := newTestEnv(t)
	instance := env.newServerProject(t, "named-pack")
	instance.DisplayName = "Named Pack"
	if err := env.app.Instances.Update(instance); err != nil {
		t.Fatal(err)
	}
	if err := env.app.Instances.SetActive(instance.ID); err != nil {
		t.Fatal(err)
	}
	_, err := env.app.Bots.Create(bot.CreateInput{
		ServerID: instance.ID,
		Name:     "Telegram", Provider: bot.ProviderTelegram,
		Token: "123456789:telegram_event_secret", DestinationID: "-1001234567890",
		Enabled: true, NotifyServerStarted: true, NotifyServerStopped: true,
		NotifyPlayerJoined: true, NotifyPlayerLeft: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	messages := make(chan string, 5)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		messages <- payload.Text
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	env.app.BotNotify.Sender.TelegramBaseURL = server.URL

	env.app.handleConsoleLine(`[12:00:00] [Server thread/INFO]: Done (1.25s)! For help, type "help"`, true)
	env.app.handleConsoleLine(`[12:01:00] [Server thread/INFO]: Steve joined the game`, true)
	env.app.handleConsoleLine(`[12:02:00] [Server thread/INFO]: Steve left the game`, true)
	env.app.observeBotLifecycle(instance.ID, "stopping")
	env.app.observeBotLifecycle(instance.ID, "stopped")

	var received []string
	deadline := time.After(3 * time.Second)
	for len(received) < 4 {
		select {
		case message := <-messages:
			received = append(received, message)
		case <-deadline:
			t.Fatalf("received %d notifications: %v", len(received), received)
		}
	}
	joined := strings.Join(received, "\n")
	for _, expected := range []string{"Server started", "Named Pack", "Steve joined", "Steve left", "Server stopping", "shutting down"} {
		if !strings.Contains(joined, expected) {
			t.Fatalf("notifications missing %q: %v", expected, received)
		}
	}
	select {
	case duplicate := <-messages:
		t.Fatalf("duplicate stop notification after process exit: %q", duplicate)
	case <-time.After(150 * time.Millisecond):
	}
}

func TestBotServerAssignmentDoesNotFollowActiveProject(t *testing.T) {
	env := newTestEnv(t)
	alpha := env.newServerProject(t, "alpha")
	bravo := env.newServerProject(t, "bravo")
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)
	var options struct {
		MaxBots int                  `json:"max_bots"`
		Servers []struct{ ID int64 } `json:"servers"`
	}
	if code, body := client.do(http.MethodGet, "/api/bots/options", nil, &options); code != 200 || options.MaxBots != bot.MaxBots || len(options.Servers) != 2 {
		t.Fatalf("bot options: %d %s", code, body)
	}

	created := func(serverID int64, name, destination string) bot.Config {
		t.Helper()
		var cfg bot.Config
		code, body := client.do(http.MethodPost, "/api/bots", map[string]any{
			"server_id": serverID, "name": name, "provider": "telegram",
			"token": "123456789:fixture_notification_secret", "destination_id": destination,
		}, &cfg)
		if code != http.StatusCreated || cfg.ServerID != serverID {
			t.Fatalf("create bot: %d %s", code, body)
		}
		return cfg
	}
	first := created(alpha.ID, "Alpha notifications", "-1001111111111")
	second := created(bravo.ID, "Bravo notifications", "-1002222222222")
	if err := env.app.Instances.SetActive(bravo.ID); err != nil {
		t.Fatal(err)
	}
	messages := make(chan string, 4)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			ChatID string `json:"chat_id"`
			Text   string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		messages <- payload.ChatID + " " + payload.Text
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer provider.Close()
	env.app.BotNotify.Sender.TelegramBaseURL = provider.URL

	env.app.RunnerFor(alpha.ID).handleConsoleLine("[12:01:00] [Server thread/INFO]: Alex joined the game", true)
	env.app.RunnerFor(bravo.ID).handleConsoleLine("[12:02:00] [Server thread/INFO]: Steve joined the game", true)
	want := map[string]string{"Alex": "-1001111111111", "Steve": "-1002222222222"}
	for i := 0; i < 2; i++ {
		select {
		case message := <-messages:
			found := false
			for player, chat := range want {
				if strings.Contains(message, player+" joined") && strings.HasPrefix(message, chat+" ") {
					delete(want, player)
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("incorrectly routed notification: %q", message)
			}
		case <-time.After(time.Second):
			t.Fatalf("missing notifications: %v", want)
		}
	}
	if code, body := client.do(http.MethodPatch, "/api/bots/"+itoa(first.ID), map[string]any{"server_id": 99999}, nil); code != http.StatusBadRequest {
		t.Fatalf("invalid assignment: %d %s", code, body)
	}
	var updated bot.Config
	if code, body := client.do(http.MethodPatch, "/api/bots/"+itoa(first.ID), map[string]any{"server_id": bravo.ID}, &updated); code != http.StatusOK || updated.ServerID != bravo.ID {
		t.Fatalf("reassign bot: %d %s", code, body)
	}
	if targets, err := env.app.Bots.TargetsFor(bot.EventPlayerJoined, alpha.ID); err != nil || len(targets) != 0 {
		t.Fatalf("old server still has targets: %v %v", targets, err)
	}
	if err := env.app.Instances.Delete(bravo.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{first.ID, second.ID} {
		cfg, err := env.app.Bots.ByID(id)
		if err != nil || cfg.ServerID != 0 || !cfg.TokenConfigured {
			t.Fatalf("deleted server assignment %d: %+v %v", id, cfg, err)
		}
	}
}

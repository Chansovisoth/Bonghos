package bot

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/database"
	"github.com/Chansovisoth/Bonghos/internal/instance"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "bonghos.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	projects := &instance.Store{DB: db}
	project := &instance.Instance{Slug: "test", DisplayName: "Test", SourceType: "existing-directory"}
	if err := projects.Create(project); err != nil {
		t.Fatal(err)
	}
	if err := projects.SetActive(project.ID); err != nil {
		t.Fatal(err)
	}
	return &Store{DB: db, SecretKey: []byte("01234567890123456789012345678901")}
}

func TestStoreEncryptsAndRedactsTokens(t *testing.T) {
	store := testStore(t)
	const token = "123456789:telegram_test_token_secret"
	config, err := store.Create(CreateInput{
		Name: "Alerts", Provider: ProviderTelegram, Token: token, DestinationID: "-1001234567890",
		Enabled: true, NotifyServerStarted: true, NotifyPlayerJoined: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !config.TokenConfigured {
		t.Fatal("token should be reported as configured")
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), token) || strings.Contains(string(encoded), "token_secret") {
		t.Fatalf("public config exposed token: %s", encoded)
	}
	var encrypted []byte
	if err := store.DB.QueryRow(`SELECT token_enc FROM notification_bots WHERE id=?`, config.ID).Scan(&encrypted); err != nil {
		t.Fatal(err)
	}
	if string(encrypted) == token || strings.Contains(string(encrypted), "token_secret") {
		t.Fatal("database contains plaintext bot token")
	}
	target, err := store.Target(config.ID)
	if err != nil {
		t.Fatal(err)
	}
	if target.Token != token {
		t.Fatalf("decrypted token = %q", target.Token)
	}
}

func TestDestinationOverridesPreserveOtherDestinationsAndSurviveEdits(t *testing.T) {
	store := testStore(t)
	first := Destination{ID: "123456789012345678", Name: "staff", GuildID: "223456789012345678", GuildName: "Community"}
	second := Destination{ID: "123456789012345679", Name: "alerts", GuildID: first.GuildID, GuildName: first.GuildName}
	config, err := store.Create(CreateInput{
		ServerID: 1,
		Name:     "Discord alerts", Provider: ProviderDiscord, Token: "discord_bot_token_for_override_test",
		Enabled: true, NotifyServerStarted: true, Destinations: []Destination{first, second},
	})
	if err != nil {
		t.Fatal(err)
	}
	addedAt := config.Destinations[0].AddedAt
	if addedAt == "" || len(config.DiscoveredDestinations) != 1 || config.DiscoveredDestinations[0].ID != first.GuildID {
		t.Fatalf("unexpected destination metadata: %+v, %+v", config.Destinations, config.DiscoveredDestinations)
	}
	off, on := false, true
	if err := store.PatchDestinationEvents(config.ID, first.ID, DestinationEvents{NotifyServerStarted: &off}); err != nil {
		t.Fatal(err)
	}
	if err := store.PatchDestinationEvents(config.ID, first.ID, DestinationEvents{NotifyPlayerJoined: &on}); err != nil {
		t.Fatal(err)
	}
	reordered := []Destination{second, first}
	config, err = store.Patch(config.ID, Patch{Destinations: &reordered})
	if err != nil {
		t.Fatal(err)
	}
	if config.Destinations[1].AddedAt != addedAt {
		t.Fatal("reordering reset the channel timestamp")
	}
	for event, want := range map[string]string{EventServerStarted: second.ID, EventPlayerJoined: first.ID} {
		targets, err := store.TargetsFor(event, config.ServerID)
		if err != nil || len(targets) != 1 || targets[0].DestinationID != want {
			t.Fatalf("%s targets = %+v, err = %v, want %s", event, targets, err, want)
		}
	}
}

func TestStoreListEmptyReturnsNonNilSlice(t *testing.T) {
	configs, err := testStore(t).List()
	if err != nil {
		t.Fatal(err)
	}
	if configs == nil || len(configs) != 0 {
		t.Fatalf("empty list = %#v, want non-nil empty slice", configs)
	}
}

func TestStorePatchAndEventFiltering(t *testing.T) {
	store := testStore(t)
	config, err := store.Create(CreateInput{
		ServerID: 1,
		Name:     "Discord staff", Provider: ProviderDiscord,
		Token: "discord_bot_token_that_is_long_enough", DNSServer: "1.1.1.1",
		DestinationID: "123456789012345678",
		Enabled:       true, NotifyServerStarted: true, NotifyServerStopped: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if config.DNSServer != "1.1.1.1" {
		t.Fatalf("DNS server = %q", config.DNSServer)
	}
	credential, err := store.Credential(config.ID)
	if err != nil || credential.DNSServer != "1.1.1.1" {
		t.Fatalf("credential = %+v, %v", credential, err)
	}
	enabled := false
	stopped := true
	updated, err := store.Patch(config.ID, Patch{Enabled: &enabled, NotifyServerStopped: &stopped})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Enabled || !updated.NotifyServerStopped {
		t.Fatalf("updated config = %+v", updated)
	}
	targets, err := store.TargetsFor(EventServerStopped, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 0 {
		t.Fatalf("disabled bot returned %d targets", len(targets))
	}
	enabled = true
	if _, err := store.Patch(config.ID, Patch{Enabled: &enabled}); err != nil {
		t.Fatal(err)
	}
	targets, err = store.TargetsFor(EventServerStopped, 1)
	if err != nil || len(targets) != 1 {
		t.Fatalf("targets=%+v err=%v", targets, err)
	}
	if targets[0].DNSServer != "1.1.1.1" {
		t.Fatalf("event target DNS server = %q", targets[0].DNSServer)
	}
	states, err := store.DiscordCommandBots()
	if err != nil || len(states) != 1 || states[0].DNSServer != "1.1.1.1" {
		t.Fatalf("Discord command states = %+v, %v", states, err)
	}
	if err := store.Delete(config.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ByID(config.ID); err != ErrNotFound {
		t.Fatalf("ByID after delete = %v", err)
	}
}

func TestStoreValidatesOptionalDNSForBothProviders(t *testing.T) {
	for _, test := range []struct {
		name     string
		provider string
		server   string
	}{
		{name: "Discord hostname", provider: ProviderDiscord, server: "resolver.example"},
		{name: "Discord wrong port", provider: ProviderDiscord, server: "1.1.1.1:853"},
		{name: "Telegram hostname", provider: ProviderTelegram, server: "resolver.example"},
		{name: "Telegram wrong port", provider: ProviderTelegram, server: "1.1.1.1:853"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := testStore(t).Create(CreateInput{
				Name: "DNS validation", Provider: test.provider,
				Token: "123456789:notification_bot_token_secret", DNSServer: test.server,
			})
			if err == nil || !strings.Contains(err.Error(), "DNS") {
				t.Fatalf("DNS validation error = %v", err)
			}
		})
	}
	store := testStore(t)
	config, err := store.Create(CreateInput{
		Name: "Telegram DNS", Provider: ProviderTelegram,
		Token: "123456789:telegram_dns_token_secret", DNSServer: "1.1.1.1",
	})
	if err != nil || config.DNSServer != "1.1.1.1" {
		t.Fatalf("Telegram DNS config = %+v, %v", config, err)
	}
	states, err := store.TelegramCommandBots()
	if err != nil || len(states) != 1 || states[0].DNSServer != "1.1.1.1" {
		t.Fatalf("Telegram command states = %+v, %v", states, err)
	}
}

func TestStoreRejectsProviderChange(t *testing.T) {
	store := testStore(t)
	config, err := store.Create(CreateInput{
		Name: "Alerts", Provider: ProviderTelegram,
		Token: "123456789:telegram_test_token_secret", DestinationID: "-1001234567890",
		Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	discord := ProviderDiscord
	if _, err := store.Patch(config.ID, Patch{Provider: &discord}); err == nil || !strings.Contains(err.Error(), "cannot be changed") {
		t.Fatalf("provider change error = %v", err)
	}
}

func TestStoreTelegramSupportsMultipleDestinations(t *testing.T) {
	store := testStore(t)
	destinations := []Destination{
		{ID: "-1001111111111", Name: "Alpha", Type: "supergroup", ThreadID: 42, ThreadName: "Announcements"},
		{ID: "-1002222222222", Name: "Beta", Type: "supergroup"},
		{ID: "-1003333333333", Name: "Gamma", Type: "group"},
	}
	config, err := store.Create(CreateInput{
		ServerID: 1,
		Name:     "Telegram groups", Provider: ProviderTelegram,
		Token: "123456789:telegram_multi_group_secret", Destinations: destinations,
		Enabled: true, NotifyServerStarted: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Destinations) != 3 || config.DestinationID != destinations[0].ID {
		t.Fatalf("config destinations = %+v, legacy destination = %q", config.Destinations, config.DestinationID)
	}
	targets, err := store.TargetsFor(EventServerStarted, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 3 {
		t.Fatalf("event targets = %d, want 3", len(targets))
	}
	for index, target := range targets {
		if target.DestinationID != destinations[index].ID {
			t.Fatalf("target %d destination = %q, want %q", index, target.DestinationID, destinations[index].ID)
		}
	}
	if targets[0].ThreadID != 42 {
		t.Fatalf("first target thread = %d, want 42", targets[0].ThreadID)
	}

	four := append(append([]Destination{}, destinations...), Destination{ID: "-1004444444444", Name: "Delta"})
	if _, err := store.Patch(config.ID, Patch{Destinations: &four}); err != nil {
		t.Fatalf("four-destination patch error = %v", err)
	}
}

func TestStorePersistsTelegramPhotoFileIDWithoutInlinePhoto(t *testing.T) {
	store := testStore(t)
	config, err := store.Create(CreateInput{
		Name: "Telegram photos", Provider: ProviderTelegram,
		Token: "123456789:telegram_photo_store_secret",
		Destinations: []Destination{{
			ID: "-1001111111111", Name: "Projects", Type: "supergroup",
			PhotoFileID: "telegram-small-photo", PhotoDataURL: "data:image/png;base64,should-not-persist",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Destinations) != 1 || config.Destinations[0].PhotoFileID != "telegram-small-photo" {
		t.Fatalf("saved destinations = %+v", config.Destinations)
	}
	if config.Destinations[0].PhotoDataURL != "" {
		t.Fatal("inline discovery photo was persisted")
	}
	target, fileID, err := store.TelegramPhotoTarget(config.ID, "-1001111111111")
	if err != nil {
		t.Fatal(err)
	}
	if target.Token != "123456789:telegram_photo_store_secret" || fileID != "telegram-small-photo" {
		t.Fatalf("photo target = %+v, file ID = %q", target, fileID)
	}
}

func TestStoreRetainsDiscoveredTelegramGroupsAndDeduplicatesTopics(t *testing.T) {
	store := testStore(t)
	config, err := store.Create(CreateInput{
		Name: "Telegram discovery", Provider: ProviderTelegram,
		Token:        "123456789:telegram_discovery_store_secret",
		Destinations: []Destination{{ID: "-1001111111111", Name: "Selected"}},
		DiscoveredDestinations: []Destination{
			{ID: "-1001111111111", Name: "Selected", Forum: true, Topics: []Topic{{ID: 42, Name: "Alerts"}, {ID: 43, Name: "Alerts"}}},
			{ID: "-1002222222222", Name: "Not selected"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Destinations) != 1 || len(config.DiscoveredDestinations) != 2 {
		t.Fatalf("selected=%+v discovered=%+v", config.Destinations, config.DiscoveredDestinations)
	}
	var topicCount int
	for _, destination := range config.DiscoveredDestinations {
		topicCount += len(destination.Topics)
	}
	if topicCount != 1 {
		t.Fatalf("deduplicated discoveries = %+v", config.DiscoveredDestinations)
	}
	for _, destination := range config.DiscoveredDestinations {
		if destination.DiscoveredAt == "" {
			t.Fatalf("discovery timestamp was not returned: %+v", config.DiscoveredDestinations)
		}
		if len(destination.Topics) == 1 && destination.Topics[0].ID != 43 {
			t.Fatalf("newest same-named topic was not retained: %+v", destination.Topics)
		}
	}
	const originalDiscovery = "2026-08-01T02:03:00Z"
	if _, err := store.DB.Exec(`UPDATE notification_bot_discoveries SET discovered_at=?
		WHERE bot_id=? AND destination_id=?`, originalDiscovery, config.ID, "-1001111111111"); err != nil {
		t.Fatal(err)
	}
	merged, err := store.MergeDiscovered(config.ID, []Destination{
		{ID: "-1001111111111", Name: "Selected", Forum: true, Topics: []Topic{{ID: 42, Name: "Alerts"}}},
		{ID: "-1003333333333", Name: "New group"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(merged) != 3 {
		t.Fatalf("merged discoveries = %+v", merged)
	}
	for _, destination := range merged {
		if destination.ID == "-1001111111111" && destination.DiscoveredAt != originalDiscovery {
			t.Fatalf("first discovery timestamp changed: %+v", destination)
		}
	}
}

func TestStoreEnforcesExpandedBotLimits(t *testing.T) {
	store := testStore(t)
	for _, provider := range []string{ProviderTelegram, ProviderDiscord} {
		for n := 0; n < MaxPerProvider; n++ {
			if _, err := store.Create(CreateInput{
				Name: fmt.Sprintf("%s %d", provider, n), Provider: provider,
				Token: "123456789:bot_limit_fixture_token",
			}); err != nil {
				t.Fatalf("create %s bot %d: %v", provider, n, err)
			}
		}
		if _, err := store.Create(CreateInput{Name: "Overflow", Provider: provider, Token: "123456789:bot_limit_fixture_token"}); err == nil {
			t.Fatalf("exceeded the %s limit", provider)
		}
	}
	if configs, err := store.List(); err != nil || len(configs) != MaxBots {
		t.Fatalf("connected %d bots: %v", len(configs), err)
	}
}

func TestStoreDiscordSupportsTokenFirstAndFourCommandDestinations(t *testing.T) {
	store := testStore(t)
	config, err := store.Create(CreateInput{
		Name: "Discord", Provider: ProviderDiscord,
		Token: "discord_bot_token_that_is_long_enough",
	})
	if err != nil || len(config.Destinations) != 0 {
		t.Fatalf("token-first Discord create = %+v, %v", config, err)
	}
	for index, id := range []string{"123456789012345678", "223456789012345678", "323456789012345678"} {
		if err := store.SetDiscordDestination(config.ID, Destination{
			ID: id, Name: fmt.Sprintf("Channel %d", index+1), Type: "channel",
			GuildID: "523456789012345678", GuildName: "Bonghos Lab", GuildIcon: "guild-icon-hash",
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SetDiscordDestination(config.ID, Destination{
		ID: "123456789012345678", Name: "Updated first channel", Type: "channel",
		GuildID: "523456789012345678", GuildName: "Bonghos Lab", GuildIcon: "guild-icon-hash",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetDiscordDestination(config.ID, Destination{ID: "423456789012345678", Name: "Fourth", GuildID: "523456789012345678"}); err != nil {
		t.Fatalf("fourth Discord destination error = %v", err)
	}
	updated, err := store.ByID(config.ID)
	if err != nil || len(updated.Destinations) != 4 {
		t.Fatalf("Discord destinations = %+v, %v", updated.Destinations, err)
	}
	if updated.Destinations[0].ID != "123456789012345678" || updated.Destinations[0].Name != "Updated first channel" {
		t.Fatalf("updated first destination changed order: %+v", updated.Destinations)
	}
	if updated.Destinations[0].GuildName != "Bonghos Lab" || updated.Destinations[0].GuildIcon != "guild-icon-hash" {
		t.Fatalf("Discord server metadata = %+v", updated.Destinations[0])
	}
	if err := store.DisconnectDiscordDestination(config.ID, "223456789012345678"); err != nil {
		t.Fatal(err)
	}
	if err := store.ForgetDiscovered(config.ID, "523456789012345678"); err != nil {
		t.Fatal(err)
	}
	updated, err = store.ByID(config.ID)
	if err != nil || len(updated.Destinations) != 4 || len(updated.DiscoveredDestinations) != 1 || updated.DiscoveredDestinations[0].Connected {
		t.Fatalf("departed Discord server did not retain disconnected destinations: %+v, %v", updated, err)
	}
	for _, destination := range updated.Destinations {
		if destination.Connected {
			t.Fatalf("departed destination is still connected: %+v", destination)
		}
	}
}

func TestTelegramTopicRoutesKeepIndependentConnectionState(t *testing.T) {
	store := testStore(t)
	config, err := store.Create(CreateInput{
		Name: "Telegram routes", Provider: ProviderTelegram, Token: "123456789:telegram_topic_route_test",
		Enabled: true, NotifyServerStarted: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	const chat = "-1004444444444"
	for _, topic := range []int64{23, 91} {
		if err := store.SetTelegramDestination(config.ID, Destination{ID: chat, Name: "Community", ThreadID: topic}); err != nil {
			t.Fatal(err)
		}
		if err := store.ApproveDestination(config.ID, chat, topic); err != nil {
			t.Fatal(err)
		}
		if _, err := store.CreateRoute(config.ID, chat, topic, 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.renameDestination(config.ID, chat, 91, "", "Renamed topic"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetTelegramDestination(config.ID, Destination{ID: chat, Name: "Community", ThreadID: 91}); err != nil {
		t.Fatal(err)
	}
	renamed, err := store.TelegramDestination(config.ID, chat, 91)
	if err != nil || renamed.ThreadName != "Renamed topic" {
		t.Fatalf("reconnecting a topic reset its name: %+v, %v", renamed, err)
	}
	if err := store.DisconnectTelegramDestination(config.ID, chat, 23); err != nil {
		t.Fatal(err)
	}
	targets, err := store.TargetsFor(EventServerStarted, 1)
	if err != nil || len(targets) != 1 || targets[0].ThreadID != 91 {
		t.Fatalf("topic-specific disconnect changed a sibling topic: %+v, %v", targets, err)
	}
	updated, err := store.ByID(config.ID)
	if err != nil || len(updated.Routes) != 2 {
		t.Fatalf("disconnect lost route settings: %+v, %v", updated, err)
	}
}

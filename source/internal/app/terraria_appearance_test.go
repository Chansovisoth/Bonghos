package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/game"
)

func TestTerrariaAppearanceMergeAndPlayersAPI(t *testing.T) {
	env := newTestEnv(t)
	c := updateOwner(t, env)
	inst, root, _ := updateFixture(t, env, game.Terraria)
	path := fmt.Sprintf("/api/servers/%d/players", inst.ID)

	// A tracked player plus a plugin-only player.
	if _, err := env.app.DB.Exec(`INSERT INTO players
		(instance_id, username, first_seen_at, last_seen_at, is_online)
		VALUES (?, 'Guide', '2026-12-28T00:00:00Z', '2026-12-28T00:00:00Z', 1)`, inst.ID); err != nil {
		t.Fatal(err)
	}
	writeUpdateFixture(t, root, map[string]string{
		game.TerrariaAppearanceFile: `{"version":1,"updated_at":"2026-12-28T01:00:00Z","players":[
			{"name":"guide","updated_at":"2026-12-28T01:00:00Z","appearance":{
				"hair":42,"skin_variant":5,"male":true,
				"colors":{"hair":"#d75a37","skin":"#ff7d5a"},
				"armor":[735,736,737],"dye":[0,0,0],"misc_equip":[5130]}},
			{"name":"Dryad","updated_at":"2026-12-28T01:00:00Z","appearance":{"hair":9}}
		]}`,
	})

	type player struct {
		Username   string                   `json:"username"`
		Online     bool                     `json:"online"`
		Terraria   bool                     `json:"terraria"`
		Appearance *game.TerrariaAppearance `json:"appearance"`
		At         string                   `json:"appearance_updated_at"`
	}
	list := func() []player {
		t.Helper()
		var result struct{ Players []player }
		if status, body := c.do("GET", path, nil, &result); status != 200 {
			t.Fatalf("list %d %s", status, body)
		}
		return result.Players
	}

	players := list()
	if len(players) != 2 {
		t.Fatalf("players %+v", players)
	}
	guide, dryad := players[0], players[1]
	if guide.Username != "Guide" || !guide.Online || guide.Appearance == nil ||
		guide.Appearance.Hair != 42 || guide.Appearance.Colors.Hair != "#d75a37" ||
		len(guide.Appearance.Armor) != 3 || guide.Appearance.Armor[0] != 735 ||
		guide.At != "2026-12-28T01:00:00Z" {
		t.Fatalf("tracked player appearance: %+v", guide)
	}
	if dryad.Username != "Dryad" || dryad.Online || !dryad.Terraria ||
		dryad.Appearance == nil || dryad.Appearance.Hair != 9 {
		t.Fatalf("plugin-only player: %+v", dryad)
	}

	// An older plugin file (restored folder) must not rewind the look, and
	// removing the file keeps the stored last-seen appearance.
	writeUpdateFixture(t, root, map[string]string{
		game.TerrariaAppearanceFile: `{"version":1,"players":[
			{"name":"Guide","updated_at":"2026-12-27T01:00:00Z","appearance":{"hair":1}}]}`,
	})
	if players = list(); players[0].Appearance == nil || players[0].Appearance.Hair != 42 {
		t.Fatalf("older file rewound appearance: %+v", players[0])
	}
	writeUpdateFixture(t, root, map[string]string{game.TerrariaAppearanceFile: `broken`})
	var result struct {
		Players []player
		Warning string `json:"appearance_warning"`
	}
	if status, body := c.do("GET", path, nil, &result); status != 200 ||
		!strings.Contains(result.Warning, game.TerrariaAppearanceFile) ||
		len(result.Players) != 2 || result.Players[0].Appearance == nil {
		t.Fatalf("broken file must warn, not hide players: %d %s", status, body)
	}
}

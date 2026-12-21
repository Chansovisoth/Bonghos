package app

import (
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/game"
)

func TestPlayerPresenceFromReplayedConsole(t *testing.T) {
	for _, tc := range []struct {
		kind  string
		lines []string
	}{
		{game.VanillaJava, []string{"[12:00:00] [Server thread/INFO]: Alex left the game", "[12:00:01] [Server thread/INFO]: Mira joined the game"}},
		{game.ModdedJava, []string{"[21Dec2026 12:00:00.420] [Server thread/INFO] [net.minecraft.server.MinecraftServer/]: Alex left the game", "[21Dec2026 12:00:01.420] [Server thread/INFO] [net.minecraft.server.MinecraftServer/]: Mira joined the game"}},
		{game.Terraria, []string{":  Alex has left.", ":  Mira has joined."}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			env := newTestEnv(t)
			inst, _, _ := updateFixture(t, env, tc.kind)
			r := env.app.RunnerFor(inst.ID)
			p, _ := game.Lookup(tc.kind)
			for _, name := range []string{"Alex", "Unchanged"} {
				env.app.recordPlayerJoin(inst.ID, name)
			}
			r.recoverPlayerPresence(p, tc.lines)
			for name, want := range map[string]bool{"Alex": false, "Mira": true, "Unchanged": true} {
				var online bool
				if err := env.app.DB.QueryRow("SELECT is_online FROM players WHERE instance_id=? AND username=?", inst.ID, name).Scan(&online); err != nil || online != want {
					t.Errorf("%s online = %t, want %t, error %v", name, online, want, err)
				}
			}
		})
	}
}

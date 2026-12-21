package game

import "testing"

func TestStructuredProperties(t *testing.T) {
	for _, c := range []struct {
		id, key, v string
		owner, ok  bool
	}{
		{ModdedJava, "motd", "Welcome!", false, true}, {VanillaJava, "white-list", "true", false, true},
		{Bedrock, "max-players", "20", false, true}, {Bedrock, "server-udp-ports", "19132", true, true},
		{Bedrock, "level-name", "My World", true, true}, {Bedrock, "level-name", "..", true, false},
		{Bedrock, "level-name", "test", false, false}, {VanillaJava, "online-mode", "false", false, false},
		{VanillaJava, "enable-rcon", "true", true, false}, {VanillaJava, "server-port", "65536", true, false},
		{Bedrock, "gamemode", "spectator", true, false}, {Bedrock, "motd", "test", true, false},
		{Hytale, "motd", "test", true, false}, {Terraria, "motd", "test", true, false},
	} {
		if (ValidateEditorProperty(c.id, c.key, c.v, c.owner) == nil) != c.ok {
			t.Error(c)
		}
	}
}

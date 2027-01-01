package minecraft

import "testing"

func TestParsePlayerListJavaAndBedrock(t *testing.T) {
	c, names, ok := ParsePlayerList("[12:00:00] [Server thread/INFO]: There are 2 of a max of 20 players online: Alice, Bob")
	if !ok || c != 2 || len(names) != 2 {
		t.Fatalf("%d %v %v", c, names, ok)
	}
	c, names, ok = ParsePlayerList("[2026-12-31 06:00:00:000 INFO] There are 0/10 players online:")
	if !ok || c != 0 || len(names) != 0 {
		t.Fatalf("bedrock zero %d %v %v", c, names, ok)
	}
	c, names, ok = ParsePlayerList("[2026-12-31 06:00:00:000 INFO] There are 1/10 players online: Steve Jobs")
	if !ok || c != 1 || len(names) != 1 {
		t.Fatalf("bedrock one %d %v %v", c, names, ok)
	}
	// Minecraft 26.x command feedback carries a "System chat: " prefix.
	c, names, ok = ParsePlayerList("[12:23:23] [Server thread/INFO]: System chat: There are 0 of a max of 5 players online: ")
	if !ok || c != 0 || len(names) != 0 {
		t.Fatalf("system chat list: c=%d names=%v ok=%v", c, names, ok)
	}
	c, names, ok = ParsePlayerList("[12:23:23] [Server thread/INFO]: System chat: There are 2 of a max of 5 players online: Alice, Bob")
	if !ok || c != 2 || len(names) != 2 {
		t.Fatalf("system chat nonzero list: c=%d names=%v ok=%v", c, names, ok)
	}
	if ev := ParseLogLine("[12:23:23] [Server thread/INFO]: System chat: Alice joined the game"); ev != nil {
		t.Fatalf("system chat forged a join event: %+v", ev)
	}
	if ev := ParseLogLine("[12:23:23] [Server thread/INFO]: System chat: Done (1.0s)! For help"); ev != nil {
		t.Fatalf("system chat forged a done event: %+v", ev)
	}
	if _, _, ok = ParsePlayerList("There are players online maybe"); ok {
		t.Fatal("garbage accepted")
	}
	if _, _, ok = ParsePlayerList("<Steve> There are 0/10 players online:"); ok {
		t.Fatal("chat accepted")
	}
}

func TestParsePlayerListStrictAndBedrockEvents(t *testing.T) {
	for _, line := range []string{
		"[2026-12-31 06:00:00:000 INFO] There are 0/10 players online: Steve",
		"[2026-12-31 06:00:00:000 INFO] There are 99999999999999999999/10 players online:",
		"[2026-12-31 06:00:00:000 INFO] There are 2/1 players online: A, B",
		"[INFO] There are 0/10 players online:",
		"[2026-12-31 06:00:00:000 INFO] <Steve> There are 0/10 players online:",
	} {
		if _, _, ok := ParsePlayerList(line); ok {
			t.Fatalf("malformed list accepted as known: %q", line)
		}
	}
	name, joined, ok := BedrockPlayerEvent("[2026-12-31 06:00:00:000 INFO] Player connected: Steve Jobs, xuid: 2533274790391234")
	if !ok || !joined || name != "Steve Jobs" {
		t.Fatalf("connected: %q %v %v", name, joined, ok)
	}
	name, joined, ok = BedrockPlayerEvent("[2026-12-31 06:00:00:000 INFO] Player disconnected: Steve Jobs, xuid: 2533274790391234")
	if !ok || joined || name != "Steve Jobs" {
		t.Fatalf("disconnected: %q %v %v", name, joined, ok)
	}
	if _, _, ok = BedrockPlayerEvent("[2026-12-31 06:00:00:000 INFO] <Steve> Player connected: Steve, xuid: 1"); ok {
		t.Fatal("chat forged a Bedrock join")
	}
}

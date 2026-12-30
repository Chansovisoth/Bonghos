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
	if _, _, ok = ParsePlayerList("There are players online maybe"); ok {
		t.Fatal("garbage accepted")
	}
	if _, _, ok = ParsePlayerList("<Steve> There are 0/10 players online:"); ok {
		t.Fatal("chat accepted")
	}
}

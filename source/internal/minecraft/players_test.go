package minecraft

import "testing"

func TestJavaConsoleChatIsNotAPlayerListOrSaveResponse(t *testing.T) {
	if event := ParseLogLine("[12:00:00] [Server thread/INFO]: <Steve> There are 0 of a max of 20 players online:"); event != nil {
		t.Fatalf("chat updated player presence: %+v", event)
	}
	if body := JavaServerMessage("[12:00:00] [Server thread/INFO]: <Steve> Saved the game"); body == "Saved the game" {
		t.Fatal("chat was mistaken for a save acknowledgement")
	}
	if body := JavaServerMessage("[12:00:00] [Server thread/INFO] [minecraft/MinecraftServer]: Saved the game"); body != "Saved the game" {
		t.Fatalf("Forge save body: %q", body)
	}
}

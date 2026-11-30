package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/game"
)

func TestModdedImportSettingsPreservePackValues(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.properties")
	if err := os.WriteFile(path, []byte("# pack\nmotd=Pack MOTD\nserver-port=25565\nmax-players=12\nlevel-name=custom\n"), 0600); err != nil {
		t.Fatal(err)
	}
	settings := moddedImportSettings{Port: "25570"}
	if err := settings.validate(game.ModdedJava); err != nil {
		t.Fatal(err)
	}
	if err := settings.apply(dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"# pack", "motd=Pack MOTD", "server-port=25570", "max-players=12", "level-name=custom"} {
		if !strings.Contains(string(data), expected) {
			t.Errorf("missing %q in %s", expected, data)
		}
	}
	if err := (moddedImportSettings{Port: "65536"}).validate(game.ModdedJava); err == nil {
		t.Fatal("accepted out-of-range port")
	}
	if err := (moddedImportSettings{MOTD: "bad\nserver-port=1"}).validate(game.ModdedJava); err == nil {
		t.Fatal("accepted multiline MOTD")
	}
}

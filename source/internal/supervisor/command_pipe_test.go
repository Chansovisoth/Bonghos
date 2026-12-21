package supervisor

import (
	"io"
	"os"
	"runtime"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/game"
)

func TestTerrariaConsolePipe(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	s := Supervisor{cfg: Config{Profile: game.Profile{ID: game.Terraria}}, state: StateStarting, tty: w}
	if s.SendCommand("playing") == nil {
		t.Fatal("accepted before readiness")
	}
	s.state = StateRunning
	for _, cmd := range []string{"/", "//exit", "/ say", "playing\r\nexit"} {
		if s.SendCommand(cmd) == nil {
			t.Fatalf("accepted %q", cmd)
		}
	}
	for _, cmd := range []string{"/playing", "save", "say hello /world"} {
		if err := s.SendCommand(cmd); err != nil {
			t.Fatal(err)
		}
	}
	w.Close()
	b, err := io.ReadAll(r)
	want := "playing\nsave\nsay hello /world\n"
	if runtime.GOOS == "windows" {
		want = "playing\r\nsave\r\nsay hello /world\r\n"
	}
	if err != nil || string(b) != want {
		t.Fatalf("got %q, %v", b, err)
	}
	if consoleLine("exit", "windows") != "exit\r\n" {
		t.Fatal("missing Windows line ending")
	}
}

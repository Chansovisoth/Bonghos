package supervisor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConsoleRequiresReadyState(t *testing.T) {
	out, err := os.Create(filepath.Join(t.TempDir(), "console"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	s := New(Config{})
	s.tty = out
	for _, state := range []State{StateStopped, StateStarting, StateStopping, StateCrashed, StateRestarting} {
		s.state = state
		if err := s.SendCommand("list"); err == nil {
			t.Errorf("accepted console input while %s", state)
		}
	}
	s.state = StateRunning
	if err := s.SendCommand("list\n"); err == nil {
		t.Fatal("accepted a control character")
	}
	if err := s.SendCommand("  list  "); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(out.Name()); err != nil || string(data) != "list\n" {
		t.Fatalf("unexpected writes %q: %v", data, err)
	}
}

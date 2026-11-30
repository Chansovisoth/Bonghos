package supervisor

import (
	"context"
	"path/filepath"

	"github.com/Chansovisoth/Bonghos/internal/game"
	"testing"
)

func TestNewAttemptDoesNotReplayPreviousFailure(t *testing.T) {
	dir := t.TempDir()
	s := New(Config{Home: dir, ServerDir: dir, Launch: game.Launch{Args: []string{filepath.Join(dir, "missing.sh")}}})
	s.broadcast("java.net.BindException: Address already in use")
	if err := s.startOnce(context.Background()); err == nil {
		t.Fatal("expected missing-script error")
	}
	history, _, cancel := s.Subscribe()
	defer cancel()
	if len(history) != 0 || s.historySize != 0 {
		t.Fatalf("previous run leaked into replay: %v", history)
	}
}

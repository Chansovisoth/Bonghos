package supervisor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
)

// The child reports readiness, waits for a command, then simulates a wrapper
// that exits nonzero even when the game was stopped intentionally.
func runRecoveryFixture(t *testing.T, policy string) (*Supervisor, <-chan struct{}) {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, config.DirRuntime), 0o700); err != nil {
		t.Fatal(err)
	}
	s := New(Config{
		Home: home, ServerDir: home, InstanceID: 1, RuntimeID: 1,
		RestartPolicy: policy, RestartDelaySeconds: 1, GracefulStopSeconds: 2,
		Launch: game.Launch{Args: []string{"/bin/sh", "-c",
			"echo 'Done (1s)!'; read -r cmd; if [ \"$cmd\" = clean ]; then exit 0; fi; exit 42"}},
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := s.Run(t.Context()); err != nil {
			t.Errorf("supervisor: %v", err)
		}
	}()
	t.Cleanup(func() {
		select {
		case <-done:
			return
		default:
			_ = s.ForceStop()
		}
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("fixture did not stop")
		}
	})
	waitForState(t, s, StateRunning)
	return s, done
}

func waitForState(t *testing.T, s *Supervisor, want State) {
	t.Helper()
	for until := time.Now().Add(4 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		if s.State() == want {
			return
		}
	}
	t.Fatalf("expected %s, got %+v", want, s.Snapshot())
}

func TestRecoveryRespectsStopIntent(t *testing.T) {
	for _, tc := range []struct {
		name  string
		stop  func(*Supervisor) error
		class string
	}{
		{"manual", func(s *Supervisor) error { return s.Stop(true) }, ClassCleanStop},
		{"force", (*Supervisor).ForceStop, ClassCleanStop},
		{"console", func(s *Supervisor) error { return s.SendCommand("/stop") }, ClassCleanStop},
		{"clean exit", func(s *Supervisor) error { return s.SendCommand("clean") }, ClassCleanStop},
		{"host shutdown", (*Supervisor).Shutdown, ClassHostShutdown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, done := runRecoveryFixture(t, "always")
			if err := tc.stop(s); err != nil {
				t.Fatal(err)
			}
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("supervisor restarted or failed to exit after stop")
			}
			ps, err := LoadServerState(s.cfg.Home, 1)
			if err != nil || ps.State != StateStopped || ps.LastClass != tc.class || ps.RestartCount != 0 {
				t.Fatalf("unexpected persisted state %+v, %v", ps, err)
			}
		})
	}
}

func TestRecoveryAfterCrash(t *testing.T) {
	for _, action := range []string{"recover", "stop during delay", "never", "manual restart"} {
		t.Run(action, func(t *testing.T) {
			policy := "on-failure"
			if action == "never" || action == "manual restart" {
				policy = "never"
			}
			s, done := runRecoveryFixture(t, policy)
			if action == "manual restart" {
				if err := s.Restart(); err != nil {
					t.Fatal(err)
				}
			} else if err := s.SendCommand("crash"); err != nil {
				t.Fatal(err)
			}
			if action == "never" {
				waitForState(t, s, StateCrashed)
				return
			}
			waitForState(t, s, StateRestarting)
			if action == "stop during delay" {
				if err := s.Stop(true); err != nil {
					t.Fatal(err)
				}
				select {
				case <-done:
				case <-time.After(2 * time.Second):
					t.Fatal("recovery was not cancelled")
				}
				if ps := s.Snapshot(); ps.State != StateStopped || ps.LastClass != ClassCleanStop {
					t.Fatalf("stop during recovery: %+v", ps)
				}
				return
			}
			waitForState(t, s, StateRunning)
			if ps := s.Snapshot(); ps.RestartCount != 1 {
				t.Fatalf("restart count: %d", ps.RestartCount)
			}
		})
	}
}

func TestRecoveryDoesNotRetryBlockedLaunch(t *testing.T) {
	home := t.TempDir()
	attempts := 0
	s := New(Config{Home: home, ServerDir: home, RestartPolicy: "on-failure", RestartDelaySeconds: 1,
		PrepareLaunch: func(context.Context) (game.Launch, func(), error) {
			attempts++
			return game.Launch{}, nil, errors.New("port is already in use")
		}})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := s.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if ps := s.Snapshot(); attempts != 1 || ps.State != StateStopped || ps.LastClass != ClassLaunchFailed || ps.RestartCount != 0 {
		t.Fatalf("attempts %d, state %+v", attempts, ps)
	}
}

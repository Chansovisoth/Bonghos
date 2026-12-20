package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/scheduler"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

func TestAutostartClaimsOnlyNewHostBoot(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, config.DirRuntime), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		bootID string
		want   bool
	}{
		{"original-boot", false},
		{"original-boot", false},
		{"after-reboot", true},
		{"after-reboot", false},
	} {
		if got, err := claimAutostartBoot(home, step.bootID); err != nil || got != step.want {
			t.Fatalf("claim %q = %t, %v, want %t", step.bootID, got, err, step.want)
		}
	}
}

func TestBootRecoveryRequiresAnInterruptedRunningGame(t *testing.T) {
	inst := instance.Instance{ID: 1, AutostartEnabled: true, RecoverAfterUncleanShutdown: true,
		LastStartedAt: "2026-12-10T12:00:00Z", LastStoppedAt: "2026-12-10T11:00:00Z"}
	if canResumeAtBoot(&inst, nil) {
		t.Fatal("a missing runtime record must not start a game")
	}
	for _, tc := range []struct {
		name  string
		state supervisor.State
		class string
		want  bool
	}{
		{"manual stop before reboot", supervisor.StateStopped, supervisor.ClassCleanStop, false},
		{"legacy stopped session", supervisor.StateStopped, "", false},
		{"stop in progress", supervisor.StateStopping, "", false},
		{"failed startup", supervisor.StateStopped, supervisor.ClassLaunchFailed, false},
		{"crash loop", supervisor.StateCrashed, supervisor.ClassCrash, false},
		{"restart delay", supervisor.StateRestarting, supervisor.ClassCrash, false},
		{"never ready", supervisor.StateStarting, "", false},
		{"host shutdown", supervisor.StateStopped, supervisor.ClassHostShutdown, true},
		{"power loss", supervisor.StateRunning, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ps := supervisor.PersistedState{InstanceID: inst.ID, StartedAt: inst.LastStartedAt, State: tc.state, LastClass: tc.class}
			if got := canResumeAtBoot(&inst, &ps); got != tc.want {
				t.Fatalf("resume = %t, want %t", got, tc.want)
			}
			stopped := inst
			stopped.LastStoppedAt = "2026-12-10T12:01:00Z"
			if canResumeAtBoot(&stopped, &ps) {
				t.Fatal("a newer stop must take priority over a stale process record")
			}
		})
	}
}

func TestQueuedAutostartRespectsChanges(t *testing.T) {
	for _, change := range []string{"disable autostart", "disable recovery", "manual stop", "console stop", "new run", "unchanged"} {
		t.Run(change, func(t *testing.T) {
			a, err := New(t.TempDir(), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			inst := &instance.Instance{Slug: "fixture", DisplayName: "Fixture", SourceType: "test",
				ServerDirectory: "servers/missing", AutostartEnabled: true}
			if err := a.Instances.Create(inst); err != nil {
				t.Fatal(err)
			}
			queued, err := a.Instances.ByID(inst.ID)
			if err != nil {
				t.Fatal(err)
			}
			const start = "2026-12-10T12:00:00Z"
			ps := supervisor.PersistedState{InstanceID: inst.ID, State: supervisor.StateRunning, StartedAt: start}
			switch change {
			case "disable autostart":
				inst.AutostartEnabled = false
			case "disable recovery":
				inst.RecoverAfterUncleanShutdown = false
			case "manual stop":
				a.Instances.TouchStopped(inst.ID)
			case "console stop":
				ps.State, ps.LastClass = supervisor.StateStopped, supervisor.ClassCleanStop
			case "new run":
				ps.StartedAt = "2026-12-10T12:01:00Z"
			}
			data, err := json.Marshal(ps)
			if err != nil {
				t.Fatal(err)
			}
			if err := config.AtomicWrite(config.SupervisorState(a.Home, inst.ID), data, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := a.Instances.Update(inst); err != nil {
				t.Fatal(err)
			}
			started, err := a.RunnerFor(inst.ID).startAtBoot(context.Background(), queued, start)
			if change == "unchanged" {
				if !errors.Is(err, errStorageUnavailable) {
					t.Fatalf("expected recovery to reach storage validation, got %v", err)
				}
			} else if started || err != nil {
				t.Fatalf("stale autostart reached launch validation: started=%t, err=%v", started, err)
			}
			if err := (&executor{app: a}).RestartServer(context.Background(), inst.ID); !errors.Is(err, scheduler.ErrServerOffline) {
				t.Fatalf("scheduled restart on a stopped server: %v", err)
			}
		})
	}
}

package app

import (
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/operations"
)

// A1: the Windows updater holds .lifecycle.lock while it health-checks
// the candidate panel. The candidate stop path must not need that lock,
// or rollback deadlocks against the updater itself.
func TestUpdateStopBypassesUpdaterLifecycleLock(t *testing.T) {
	env := newTestEnv(t)
	release, err := operations.RuntimeLock(env.app.Home, 0, ".lifecycle.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := env.app.RequestLifecycle("stop-web", nil, 0, "Windows", "local"); err == nil {
		t.Fatal("ordinary stop-web unexpectedly bypassed the lifecycle lock")
	}
	if err := env.app.RequestUpdateStop(); err != nil {
		t.Fatalf("update stop blocked by updater-held lock: %v", err)
	}
	event := <-env.app.Lifecycle
	if event.Action != "stop-web" {
		t.Fatalf("event = %q", event.Action)
	}
	if event.Release == nil {
		t.Fatal("update stop event has nil Release; panel loop calls it")
	}
	event.Release()
	// A second update stop while one is pending must not queue another.
	if err := env.app.RequestUpdateStop(); err != nil {
		t.Fatal(err)
	}
	if err := env.app.RequestUpdateStop(); err == nil {
		t.Fatal("second pending update stop accepted")
	}
	<-env.app.Lifecycle
}

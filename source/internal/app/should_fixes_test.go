package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/limits"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/runtime/console"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

func TestAdmissionNilConfigAndExactThreshold(t *testing.T) {
	e := newTestEnv(t)
	inst := &instance.Instance{Slug: "adm-edge", DisplayName: "adm-edge",
		ServerType: game.VanillaJava, SourceType: "existing-directory",
		ServerDirectory: instance.RelativeDirFor("adm-edge"), JVMXmx: "999M"}
	if err := e.app.Instances.Create(inst); err != nil {
		t.Fatal(err)
	}
	e.app.Cfg = nil
	// 999 MiB on a 1000 MiB host is 99.9%: warn (85) yes, confirm (100) no.
	// Percent display must not truncate the decision, and nil Cfg must
	// fall back to defaults instead of panicking.
	release, decision, err := e.app.reserveAdmission(inst, false, 1000<<20)
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	release()
	if !decision.OverWarn || decision.OverConfirm {
		t.Fatalf("99.9%% decision=%+v", decision)
	}
	if view := e.app.admissionSettingsView(); view.WarnPercent != 85 || view.ConfirmPercent != 100 {
		t.Fatalf("nil cfg settings=%+v", view)
	}
	// Exactly at confirm threshold requires confirmation even when the
	// floored percent would read 99 (1000 MiB estimate, 1001 MiB host is
	// below; use 999/999 = 100%).
	if _, decision, err = e.app.reserveAdmission(inst, false, 999<<20); err == nil || !decision.OverConfirm {
		t.Fatalf("100%% decision=%+v err=%v", decision, err)
	}
}

func TestIdleClaimRecheckAndAuditAfterStop(t *testing.T) {
	e := newTestEnv(t)
	inst := phase1Fixture(t, e, "bedrock-idle-edge", game.Bedrock,
		"server-name=Test\nlevel-name=Bedrock level\nallow-list=true\n", nil)
	settings := limits.Default()
	settings.IdleEnabled, settings.IdleMinutes = true, 10
	if err := limits.Save(e.app.DB, inst.ID, settings); err != nil {
		t.Fatal(err)
	}
	start := time.Now().Add(-11 * time.Minute)
	newDue := func() *limits.IdleTracker {
		tr := limits.NewIdleTracker(10)
		tr.Observe(true, 0, start)
		tr.Observe(true, 0, start.Add(10*time.Minute))
		return tr
	}
	// Join after due cancels the claim.
	tr := newDue()
	e.app.idleTrackers = map[int64]*limits.IdleTracker{inst.ID: tr}
	tr.Join()
	if _, ok := e.app.claimIdleStop(inst, tr, settings, "running", "run-1", "run-1", time.Now()); ok {
		t.Fatal("claimed after join")
	}
	// Replaced tracker cannot claim.
	stale := newDue()
	e.app.idleTrackers[inst.ID] = newDue()
	if _, ok := e.app.claimIdleStop(inst, stale, settings, "running", "run-1", "run-1", time.Now()); ok {
		t.Fatal("stale tracker claimed")
	}
	// Changed run cannot claim.
	tr = newDue()
	e.app.idleTrackers[inst.ID] = tr
	if _, ok := e.app.claimIdleStop(inst, tr, settings, "running", "run-2", "run-1", time.Now()); ok {
		t.Fatal("changed run claimed")
	}
	// Valid claim succeeds once only.
	if _, ok := e.app.claimIdleStop(inst, tr, settings, "running", "run-1", "run-1", time.Now()); !ok {
		t.Fatal("valid claim refused")
	}
	if _, ok := e.app.claimIdleStop(inst, tr, settings, "running", "run-1", "run-1", time.Now()); ok {
		t.Fatal("duplicate claim succeeded")
	}
	// Failed stop records failure, never idle_stopped.
	e.app.finishIdleStop(inst, 10, func() error { return errors.New("boom") })
	var stopped, failed int
	e.app.DB.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE action='idle_stopped'`).Scan(&stopped)
	e.app.DB.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE action='idle_stop_failed'`).Scan(&failed)
	if stopped != 0 || failed != 1 {
		t.Fatalf("audit stopped=%d failed=%d", stopped, failed)
	}
	e.app.finishIdleStop(inst, 10, func() error { return nil })
	e.app.DB.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE action='idle_stopped'`).Scan(&stopped)
	if stopped != 1 {
		t.Fatalf("audit stopped=%d after success", stopped)
	}
}

func TestIdleStatusConcurrentWithJoin(t *testing.T) {
	e := newTestEnv(t)
	inst := phase1Fixture(t, e, "bedrock-idle-race", game.Bedrock,
		"server-name=Test\nlevel-name=Bedrock level\nallow-list=true\n", nil)
	settings := limits.Default()
	settings.IdleEnabled, settings.IdleMinutes = true, 10
	if err := limits.Save(e.app.DB, inst.ID, settings); err != nil {
		t.Fatal(err)
	}
	e.app.idleTrackers = map[int64]*limits.IdleTracker{inst.ID: limits.NewIdleTracker(10)}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				_ = e.app.idleStatusFor(inst)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 200; j++ {
			e.app.idleJoin(inst.ID)
		}
	}()
	wg.Wait()
}

// A player-list reply that was requested before a join but lands
// after it is stale: its zero must not overwrite the join state
// (which would restart the countdown under a populated server and
// could revalidate a claimed stop the join had called off). The
// next poll, requested after the join, applies normally.
func TestIdleDelayedZeroDoesNotOverwriteJoin(t *testing.T) {
	e := newTestEnv(t)
	inst := phase1Fixture(t, e, "bedrock-idle-delayed-zero", game.Bedrock,
		"server-name=Test\nlevel-name=Bedrock level\nallow-list=true\n", nil)
	settings := limits.Default()
	settings.IdleEnabled, settings.IdleMinutes = true, 10
	if err := limits.Save(e.app.DB, inst.ID, settings); err != nil {
		t.Fatal(err)
	}
	e.app.idleTrackers = map[int64]*limits.IdleTracker{inst.ID: limits.NewIdleTracker(10)}
	// Poll starts, then a join is observed in the log while the
	// player-list request is still in flight.
	seq := e.app.rosterSequence(inst.ID)
	settingsSeq := e.app.idleSettingsSequence(inst.ID)
	e.app.idleJoin(inst.ID)
	// The delayed reply finally lands, still showing zero.
	_, stop, applied := e.app.applyIdleObservation(inst.ID, 10, true, 0, seq, settingsSeq, time.Now())
	if applied || stop {
		t.Fatalf("delayed zero applied=%v stop=%v, want discarded", applied, stop)
	}
	if status := e.app.idleStatusFor(inst); status.State != "players" || status.Players < 1 {
		t.Fatalf("join state overwritten by delayed zero: %+v", status)
	}
	// A fresh poll requested after the join applies: the player
	// has left, so a new countdown starts from this zero.
	seq = e.app.rosterSequence(inst.ID)
	settingsSeq = e.app.idleSettingsSequence(inst.ID)
	_, stop, applied = e.app.applyIdleObservation(inst.ID, 10, true, 0, seq, settingsSeq, time.Now())
	if !applied || stop {
		t.Fatalf("fresh zero applied=%v stop=%v, want counting", applied, stop)
	}
	if status := e.app.idleStatusFor(inst); status.State != "counting" || status.Players != 0 {
		t.Fatalf("fresh zero not counting: %+v", status)
	}
}

func TestBedrockUpdateKeepsCustomVanillaPrefixedPack(t *testing.T) {
	env := newTestEnv(t)
	inst, root, _ := bedrockFixture(t, env)
	writeUpdateFixture(t, root, map[string]string{
		"behavior_packs/vanilla_custom/manifest.json": `{"header":{"uuid":"mine"}}`,
		"resource_packs/vanilla_mine/manifest.json":   `{"header":{"uuid":"mine2"}}`,
	})
	src := bedrockPackDir(t, "#!/bin/sh\necho new-binary\n")
	candidate := filepath.Join(t.TempDir(), "candidate")
	if err := env.app.stageBedrockUpdate("test-op", root, src, candidate); err != nil {
		t.Fatal(err)
	}
	_ = inst
	for _, rel := range []string{
		"behavior_packs/vanilla_custom/manifest.json",
		"resource_packs/vanilla_mine/manifest.json",
		"behavior_packs/vanilla_1.26.99/manifest.json",
	} {
		if _, err := os.Stat(filepath.Join(candidate, rel)); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(candidate, "behavior_packs/vanilla_1.26.50")); !os.IsNotExist(err) {
		t.Error("stale shipped vanilla layer kept")
	}
}

func TestAdmissionOverflowSaturates(t *testing.T) {
	e := newTestEnv(t)
	inst := &instance.Instance{Slug: "adm-overflow", DisplayName: "adm-overflow",
		ServerType: game.VanillaJava, SourceType: "existing-directory",
		ServerDirectory: instance.RelativeDirFor("adm-overflow"), JVMXmx: "100000000G"}
	if err := e.app.Instances.Create(inst); err != nil {
		t.Fatal(err)
	}
	_, decision, err := e.app.reserveAdmission(inst, false, 10<<30)
	if err == nil || !decision.OverConfirm || decision.Percent < 100 {
		t.Fatalf("overflow decision=%+v err=%v", decision, err)
	}
}

func TestBedrockUpdateClearsShippedSystemLayersOnly(t *testing.T) {
	env := newTestEnv(t)
	_, root, _ := bedrockFixture(t, env)
	writeUpdateFixture(t, root, map[string]string{
		"behavior_packs/chemistry_1.26.50/manifest.json":    `{"header":{}}`,
		"behavior_packs/experimental_1.26.50/manifest.json": `{"header":{}}`,
		"behavior_packs/editor/manifest.json":               `{"header":{}}`,
		"behavior_packs/Vanilla_1.26.50/manifest.json":      `{"header":{}}`,
		"behavior_packs/chemistry_custom/manifest.json":     `{"header":{}}`,
		"behavior_packs/vanilla_notes.txt":                  "keep",
	})
	src := bedrockPackDir(t, "#!/bin/sh\necho new-binary\n")
	candidate := filepath.Join(t.TempDir(), "candidate")
	if err := env.app.stageBedrockUpdate("test-op2", root, src, candidate); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"behavior_packs/chemistry_custom/manifest.json", "behavior_packs/vanilla_notes.txt"} {
		if _, err := os.Stat(filepath.Join(candidate, rel)); err != nil {
			t.Errorf("custom entry deleted %s: %v", rel, err)
		}
	}
	for _, rel := range []string{"behavior_packs/chemistry_1.26.50", "behavior_packs/experimental_1.26.50", "behavior_packs/editor", "behavior_packs/Vanilla_1.26.50"} {
		if _, err := os.Stat(filepath.Join(candidate, rel)); !os.IsNotExist(err) {
			t.Errorf("stale shipped layer kept %s", rel)
		}
	}
	_ = strings.Contains
}

func TestRestartAdmissionOnlyOnChangedEstimateOrHost(t *testing.T) {
	e := newTestEnv(t)
	inst := &instance.Instance{Slug: "adm-restart", DisplayName: "adm-restart",
		ServerType: game.VanillaJava, SourceType: "existing-directory",
		ServerDirectory: instance.RelativeDirFor("adm-restart"), JVMXmx: "999M"}
	if err := e.app.Instances.Create(inst); err != nil {
		t.Fatal(err)
	}
	host := int64(999 << 20) // estimate is 100% of host: over confirm
	// No baseline: check runs and requires confirmation.
	if _, _, err := e.app.checkRestartAdmission(inst, false, host); err == nil {
		t.Fatal("restart without baseline or confirmation passed admission")
	}
	// A confirmed check whose restart then fails must not record
	// the baseline: the retry faces admission again, because the
	// changed configuration never started.
	release, _, err := e.app.checkRestartAdmission(inst, true, host)
	if err != nil {
		t.Fatal(err)
	}
	release() // restart failed here: commit never called
	if _, _, err := e.app.checkRestartAdmission(inst, false, host); err == nil {
		t.Fatal("retry after failed restart skipped admission")
	}
	// Persist the running state the successful restart produces, so
	// the baseline commit ties to this run's StartedAt.
	state := supervisor.PersistedState{
		InstanceID: inst.ID, State: supervisor.StateRunning,
		ScriptPID: os.Getpid(), ScriptIdentity: supervisor.ProcessIdentity(os.Getpid()),
		StartedAt: "2027-01-01T00:00:00Z",
	}
	data, _ := json.Marshal(state)
	statePath := config.SupervisorState(e.home, inst.ID)
	if err := os.MkdirAll(filepath.Dir(statePath), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o640); err != nil {
		t.Fatal(err)
	}
	// Confirmed check plus successful restart (commit) records it.
	release, commit, err := e.app.checkRestartAdmission(inst, true, host)
	if err != nil {
		t.Fatal(err)
	}
	commit()
	release()
	// Same estimate and host: no fresh confirmation needed.
	release, commit, err = e.app.checkRestartAdmission(inst, false, host)
	if err != nil {
		t.Fatalf("unchanged restart prompted: %v", err)
	}
	commit()
	release()
	// A baseline from a previous run must not skip the gate: an
	// automatic restart into a smaller heap, then restoring the
	// larger heap, faces admission again.
	state.StartedAt = "2027-01-02T00:00:00Z"
	data, _ = json.Marshal(state)
	if err := os.WriteFile(statePath, data, 0o640); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.app.checkRestartAdmission(inst, false, host); err == nil {
		t.Fatal("previous-run baseline skipped admission")
	}
	state.StartedAt = "2027-01-01T00:00:00Z"
	data, _ = json.Marshal(state)
	if err := os.WriteFile(statePath, data, 0o640); err != nil {
		t.Fatal(err)
	}
	// Changed host size re-runs the gate.
	if _, _, err := e.app.checkRestartAdmission(inst, false, host/2); err == nil {
		t.Fatal("changed host restart passed without confirmation")
	}
	// Changed estimate re-runs the gate.
	inst.JVMXmx = "1998M"
	if _, _, err := e.app.checkRestartAdmission(inst, false, host); err == nil {
		t.Fatal("changed estimate restart passed without confirmation")
	}
}

// The final player-list recheck can take seconds. Anything that
// changes during it (join, disable, minutes change, tracker
// replacement, restart) and any unknown player state (timeout,
// unparseable) must abort the idle stop instead of acting on the
// stale due decision.
func TestIdleConfirmRecheckRaces(t *testing.T) {
	e := newTestEnv(t)
	inst := phase1Fixture(t, e, "bedrock-idle-confirm", game.Bedrock,
		"server-name=Test\nlevel-name=Bedrock level\nallow-list=true\n", nil)
	settings := limits.Default()
	settings.IdleEnabled, settings.IdleMinutes = true, 10
	save := func(s limits.Settings) {
		t.Helper()
		if err := limits.Save(e.app.DB, inst.ID, s); err != nil {
			t.Fatal(err)
		}
	}
	save(settings)
	zeroLine := "[2026-12-31 06:00:00:000 INFO] There are 0/10 players online:"
	oneLine := "[2026-12-31 06:00:00:000 INFO] There are 1/10 players online: Steve"
	newDue := func() *limits.IdleTracker {
		tr := limits.NewIdleTracker(10)
		start := time.Now().Add(-11 * time.Minute)
		tr.Observe(true, 0, start)
		tr.Observe(true, 0, start.Add(10*time.Minute))
		e.app.idleTrackers = map[int64]*limits.IdleTracker{inst.ID: tr}
		return tr
	}
	running := func() (string, string) { return "running", "run-1" }
	reply := func(line string) func() (*console.Message, error) {
		return func() (*console.Message, error) { return &console.Message{Line: line}, nil }
	}

	cases := []struct {
		name  string
		fetch func(tr *limits.IdleTracker) func() (*console.Message, error)
		state func() (string, string)
	}{
		{"timeout aborts", func(*limits.IdleTracker) func() (*console.Message, error) {
			return func() (*console.Message, error) { return nil, fmt.Errorf("player_list: %w", errors.New("timed out")) }
		}, running},
		{"unparseable aborts", func(*limits.IdleTracker) func() (*console.Message, error) {
			return reply("There are players online maybe")
		}, running},
		{"player present aborts", func(*limits.IdleTracker) func() (*console.Message, error) {
			return reply(oneLine)
		}, running},
		{"join during recheck aborts", func(*limits.IdleTracker) func() (*console.Message, error) {
			return func() (*console.Message, error) {
				e.app.idleJoin(inst.ID)
				return &console.Message{Line: zeroLine}, nil
			}
		}, running},
		{"disable during recheck aborts", func(*limits.IdleTracker) func() (*console.Message, error) {
			return func() (*console.Message, error) {
				off := settings
				off.IdleEnabled = false
				save(off)
				e.app.idleMu.Lock()
				delete(e.app.idleTrackers, inst.ID)
				e.app.idleMu.Unlock()
				return &console.Message{Line: zeroLine}, nil
			}
		}, running},
		{"minutes change during recheck aborts", func(tr *limits.IdleTracker) func() (*console.Message, error) {
			return func() (*console.Message, error) {
				changed := settings
				changed.IdleMinutes = 30
				save(changed)
				e.app.idleMu.Lock()
				tr.SetMinutes(30)
				e.app.idleMu.Unlock()
				return &console.Message{Line: zeroLine}, nil
			}
		}, running},
		{"tracker replaced during recheck aborts", func(*limits.IdleTracker) func() (*console.Message, error) {
			return func() (*console.Message, error) {
				e.app.idleMu.Lock()
				e.app.idleTrackers[inst.ID] = limits.NewIdleTracker(10)
				e.app.idleMu.Unlock()
				return &console.Message{Line: zeroLine}, nil
			}
		}, running},
		{"restart during recheck aborts", func(*limits.IdleTracker) func() (*console.Message, error) {
			return reply(zeroLine)
		}, func() (string, string) { return "running", "run-2" }},
		{"stopped during recheck aborts", func(*limits.IdleTracker) func() (*console.Message, error) {
			return reply(zeroLine)
		}, func() (string, string) { return "stopped", "run-1" }},
	}
	for _, tc := range cases {
		save(settings)
		tr := newDue()
		if _, ok := e.app.confirmIdleStop(inst, tr, settings, "run-1", tc.fetch(tr), tc.state); ok {
			t.Errorf("%s: idle stop confirmed", tc.name)
		}
	}
	// Unknown state also resets the countdown, so the next poll
	// starts a fresh known-zero span instead of stopping late.
	save(settings)
	tr := newDue()
	_, _ = e.app.confirmIdleStop(inst, tr, settings, "run-1",
		func() (*console.Message, error) { return nil, errors.New("timed out") }, running)
	if tr.Due(time.Now()) {
		t.Error("tracker still due after unknown player state")
	}
	// Happy path: known zero, nothing changed, claims exactly once.
	tr = newDue()
	if _, ok := e.app.confirmIdleStop(inst, tr, settings, "run-1", reply(zeroLine), running); !ok {
		t.Fatal("valid idle stop not confirmed")
	}
	if _, ok := e.app.confirmIdleStop(inst, tr, settings, "run-1", reply(zeroLine), running); ok {
		t.Fatal("duplicate idle stop confirmed")
	}
}

// A claimed idle stop queues behind whatever lifecycle operation
// holds the server lock. If that operation is a restart, the run
// it creates must not be killed by the stale stop: run identity
// and idle state are revalidated once the lock is held. Disable,
// minutes change and a join during the queue wait abort the same
// way; disabling and re-enabling (or changing the minutes and
// changing them back) also aborts, because the settings change
// invalidates the claim even though the final settings match the
// claim's again and a poll has recreated a counting-zero tracker.
// A join still aborts after the player leaves and a new
// zero countdown starts, because the claim marker stays
// invalidated. An unchanged server (including a poll recreating a
// counting-zero tracker with no join in between) still stops.
func TestIdleStopQueuedBehindRestartRevalidates(t *testing.T) {
	e := newTestEnv(t)
	inst := phase1Fixture(t, e, "bedrock-idle-queued", game.Bedrock,
		"server-name=Test\nlevel-name=Bedrock level\nallow-list=true\n", nil)
	settings := limits.Default()
	settings.IdleEnabled, settings.IdleMinutes = true, 10
	save := func(s limits.Settings) {
		t.Helper()
		if err := limits.Save(e.app.DB, inst.ID, s); err != nil {
			t.Fatal(err)
		}
	}
	var runMu sync.Mutex
	run := "run-1"
	setRun := func(v string) {
		runMu.Lock()
		run = v
		runMu.Unlock()
	}
	runCase := func(name string, mutate func(), wantStop bool) {
		t.Helper()
		save(settings)
		setRun("run-1")
		// Claimed: claimIdleStop already deleted the tracker and
		// left its invalidation marker behind.
		e.app.idleTrackers = map[int64]*limits.IdleTracker{}
		claim := &idleStopClaim{}
		e.app.idleClaims = map[int64][]*idleStopClaim{inst.ID: {claim}}
		holder, err := operations.ServerLock(e.home, inst.ID)
		if err != nil {
			t.Fatalf("%s: holder lock: %v", name, err)
		}
		stopped := false
		done := make(chan error, 1)
		go func() {
			done <- e.app.stopIdleServer(context.Background(), inst, settings, "run-1", claim,
				func(ctx context.Context) (func(), error) {
					return operations.WaitServerLock(ctx, e.home, inst.ID)
				},
				func() (string, string) {
					runMu.Lock()
					defer runMu.Unlock()
					return "running", run
				},
				func(context.Context) error {
					stopped = true
					return nil
				})
		}()
		// Let the idle stop queue behind the holder, then change
		// the world the way the queued-ahead operation would.
		time.Sleep(250 * time.Millisecond)
		select {
		case err := <-done:
			holder()
			t.Fatalf("%s: finished before the lock was released: %v", name, err)
		default:
		}
		mutate()
		holder()
		err = <-done
		if wantStop {
			if err != nil || !stopped {
				t.Fatalf("%s: err=%v stopped=%v, want stop", name, err, stopped)
			}
		} else if !errors.Is(err, errIdleStopAborted) || stopped {
			t.Fatalf("%s: err=%v stopped=%v, want abort without stopping", name, err, stopped)
		}
	}
	runCase("queued restart creates a new run", func() { setRun("run-2") }, false)
	runCase("idle disabled while queued", func() {
		off := settings
		off.IdleEnabled = false
		save(off)
	}, false)
	runCase("idle minutes changed while queued", func() {
		changed := settings
		changed.IdleMinutes = 30
		save(changed)
	}, false)
	// Disable then re-enable with the same minutes while queued,
	// then a poll sees a known zero and starts a fresh countdown.
	// Final settings match the claim's and the tracker is counting
	// zero, so only the claim invalidation on the settings change
	// keeps the queued stop from firing against the new countdown.
	runCase("idle disabled then re-enabled while queued", func() {
		off := settings
		off.IdleEnabled = false
		if err := e.app.saveLimitsSettings(inst.ID, off); err != nil {
			t.Fatal(err)
		}
		if err := e.app.saveLimitsSettings(inst.ID, settings); err != nil {
			t.Fatal(err)
		}
		seq := e.app.rosterSequence(inst.ID)
		settingsSeq := e.app.idleSettingsSequence(inst.ID)
		if _, _, applied := e.app.applyIdleObservation(inst.ID, 10, true, 0, seq, settingsSeq, time.Now()); !applied {
			t.Error("zero observation after re-enable not applied")
		}
	}, false)
	runCase("idle minutes changed and changed back while queued", func() {
		changed := settings
		changed.IdleMinutes = 30
		if err := e.app.saveLimitsSettings(inst.ID, changed); err != nil {
			t.Fatal(err)
		}
		if err := e.app.saveLimitsSettings(inst.ID, settings); err != nil {
			t.Fatal(err)
		}
		seq := e.app.rosterSequence(inst.ID)
		settingsSeq := e.app.idleSettingsSequence(inst.ID)
		if _, _, applied := e.app.applyIdleObservation(inst.ID, 10, true, 0, seq, settingsSeq, time.Now()); !applied {
			t.Error("zero observation after minutes round-trip not applied")
		}
	}, false)
	runCase("player joins while queued", func() { e.app.idleJoin(inst.ID) }, false)
	runCase("join then leave then new zero countdown while queued", func() {
		e.app.idleJoin(inst.ID)
		// The player leaves again and the next poll sees a known
		// zero, starting a fresh countdown. The queued stop was
		// claimed against the old zero span, so it must abort and
		// let the new countdown run its full span.
		tr := limits.NewIdleTracker(10)
		tr.Observe(true, 0, time.Now())
		e.app.idleMu.Lock()
		e.app.idleTrackers[inst.ID] = tr
		e.app.idleMu.Unlock()
	}, false)
	runCase("poll sees player then leave then new zero while queued", func() {
		// No log join: a poll observation of players present
		// invalidates the claim the same way, so the zero
		// countdown after they leave cannot revalidate it.
		seq := e.app.rosterSequence(inst.ID)
		settingsSeq := e.app.idleSettingsSequence(inst.ID)
		if _, _, applied := e.app.applyIdleObservation(inst.ID, 10, true, 1, seq, settingsSeq, time.Now()); !applied {
			t.Error("players observation not applied")
		}
		tr := limits.NewIdleTracker(10)
		tr.Observe(true, 0, time.Now())
		e.app.idleMu.Lock()
		e.app.idleTrackers[inst.ID] = tr
		e.app.idleMu.Unlock()
	}, false)
	runCase("poll recreates counting-zero tracker while queued", func() {
		tr := limits.NewIdleTracker(10)
		tr.Observe(true, 0, time.Now())
		e.app.idleMu.Lock()
		e.app.idleTrackers[inst.ID] = tr
		e.app.idleMu.Unlock()
	}, true)
	runCase("unchanged while queued", func() {}, true)

	// Queue budget expiring behind a long operation aborts too,
	// rather than recording a stop failure.
	save(settings)
	e.app.idleTrackers = map[int64]*limits.IdleTracker{}
	claim := &idleStopClaim{}
	e.app.idleClaims = map[int64][]*idleStopClaim{inst.ID: {claim}}
	holder, err := operations.ServerLock(e.home, inst.ID)
	if err != nil {
		t.Fatal(err)
	}
	queueCtx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	err = e.app.stopIdleServer(queueCtx, inst, settings, "run-1", claim,
		func(ctx context.Context) (func(), error) {
			return operations.WaitServerLock(ctx, e.home, inst.ID)
		},
		func() (string, string) { return "running", "run-1" },
		func(context.Context) error {
			t.Error("stop ran after queue timeout")
			return nil
		})
	cancel()
	holder()
	if !errors.Is(err, errIdleStopAborted) {
		t.Fatalf("queue timeout err=%v, want abort", err)
	}

	// An aborted stop is not a failure: no idle_stop_failed and no
	// idle_stopped audit rows.
	e.app.finishIdleStop(inst, 10, func() error { return errIdleStopAborted })
	var stopped, failed int
	e.app.DB.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE action='idle_stopped'`).Scan(&stopped)
	e.app.DB.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE action='idle_stop_failed'`).Scan(&failed)
	if stopped != 0 || failed != 0 {
		t.Fatalf("audit stopped=%d failed=%d after abort, want 0/0", stopped, failed)
	}
}

// A player-list roster requested before a join but landing after
// it is stale: it does not list the joiner, so reconciling it
// would mark the just-joined player offline. The reconcile is
// coordinated with join recording through the roster sequence
// and playersMu, so whichever interleaving wins, the join record
// survives. A fresh roster still applies normally, including
// marking a departed player offline.
func TestStaleRosterReconcileDoesNotOverwriteJoin(t *testing.T) {
	e := newTestEnv(t)
	inst := phase1Fixture(t, e, "bedrock-roster-stale", game.Bedrock,
		"server-name=Test\nlevel-name=Bedrock level\nallow-list=true\n", nil)
	// Idle stop stays disabled: roster coordination must not
	// depend on idle settings.
	online := func() int {
		t.Helper()
		var v int
		if err := e.app.DB.QueryRow(
			`SELECT is_online FROM players WHERE instance_id=? AND username='Steve'`,
			inst.ID).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	// Roster fetch starts, then the join is recorded while the
	// request is in flight; the delayed empty roster lands after.
	seq := e.app.rosterSequence(inst.ID)
	e.app.recordPlayerJoin(inst.ID, "Steve")
	if e.app.reconcileOnlineIfCurrent(inst.ID, nil, seq) {
		t.Fatal("stale roster applied over join")
	}
	if online() != 1 {
		t.Fatal("joiner marked offline by stale roster")
	}
	// A fresh roster listing the player applies and keeps them
	// online; a fresh empty roster marks them offline.
	seq = e.app.rosterSequence(inst.ID)
	if !e.app.reconcileOnlineIfCurrent(inst.ID, []string{"Steve"}, seq) {
		t.Fatal("fresh roster not applied")
	}
	if online() != 1 {
		t.Fatal("fresh roster marked listed player offline")
	}
	seq = e.app.rosterSequence(inst.ID)
	if !e.app.reconcileOnlineIfCurrent(inst.ID, nil, seq) {
		t.Fatal("fresh empty roster not applied")
	}
	if online() != 0 {
		t.Fatal("fresh empty roster kept departed player online")
	}
	// Concurrent interleaving: the stale-roster reconcile and the
	// join recording race; either the join lands first and the
	// roster is discarded, or the roster applies first and the
	// join write lands after it. The player ends online either
	// way, never marked offline by the stale roster.
	for i := 0; i < 50; i++ {
		if _, err := e.app.DB.Exec(
			`UPDATE players SET is_online=0 WHERE instance_id=? AND username='Steve'`,
			inst.ID); err != nil {
			t.Fatal(err)
		}
		seq = e.app.rosterSequence(inst.ID)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			e.app.reconcileOnlineIfCurrent(inst.ID, nil, seq)
		}()
		go func() {
			defer wg.Done()
			e.app.recordPlayerJoin(inst.ID, "Steve")
		}()
		wg.Wait()
		if online() != 1 {
			t.Fatalf("iteration %d: joiner marked offline by stale roster", i)
		}
	}
}

// A player-list roster requested before a leave but landing after
// it is stale the other way: it still lists the departed player,
// so reconciling it would record them as joined again and mark
// them online. Leave recording bumps the roster sequence like
// join recording does, so the delayed roster is discarded
// whichever interleaving wins. A fresh roster still applies.
func TestStaleRosterReconcileDoesNotResurrectDepartedPlayer(t *testing.T) {
	e := newTestEnv(t)
	inst := phase1Fixture(t, e, "bedrock-roster-leave", game.Bedrock,
		"server-name=Test\nlevel-name=Bedrock level\nallow-list=true\n", nil)
	// Idle stop stays disabled: roster coordination must not
	// depend on idle settings.
	online := func() int {
		t.Helper()
		var v int
		if err := e.app.DB.QueryRow(
			`SELECT is_online FROM players WHERE instance_id=? AND username='Steve'`,
			inst.ID).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	e.app.recordPlayerJoin(inst.ID, "Steve")
	if online() != 1 {
		t.Fatal("joiner not online")
	}
	// Roster fetch starts while Steve is online, then the leave
	// is recorded while the request is in flight; the delayed
	// roster still listing Steve lands after it.
	seq := e.app.rosterSequence(inst.ID)
	e.app.recordPlayerLeave(inst.ID, "Steve")
	if online() != 0 {
		t.Fatal("departed player still online after leave")
	}
	if e.app.reconcileOnlineIfCurrent(inst.ID, []string{"Steve"}, seq) {
		t.Fatal("stale roster applied over leave")
	}
	if online() != 0 {
		t.Fatal("departed player resurrected by stale roster")
	}
	// A fresh roster listing the player applies and marks them
	// online again; a fresh empty roster marks them offline.
	seq = e.app.rosterSequence(inst.ID)
	if !e.app.reconcileOnlineIfCurrent(inst.ID, []string{"Steve"}, seq) {
		t.Fatal("fresh roster not applied")
	}
	if online() != 1 {
		t.Fatal("fresh roster did not mark listed player online")
	}
	seq = e.app.rosterSequence(inst.ID)
	if !e.app.reconcileOnlineIfCurrent(inst.ID, nil, seq) {
		t.Fatal("fresh empty roster not applied")
	}
	if online() != 0 {
		t.Fatal("fresh empty roster kept departed player online")
	}
	// Concurrent interleaving: the stale-roster reconcile and
	// the leave recording race; either the leave lands first
	// and the roster is discarded, or the roster applies first
	// and the leave write lands after it. The player ends
	// offline either way, never resurrected by the stale roster.
	for i := 0; i < 50; i++ {
		if _, err := e.app.DB.Exec(
			`UPDATE players SET is_online=1 WHERE instance_id=? AND username='Steve'`,
			inst.ID); err != nil {
			t.Fatal(err)
		}
		seq = e.app.rosterSequence(inst.ID)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			e.app.reconcileOnlineIfCurrent(inst.ID, []string{"Steve"}, seq)
		}()
		go func() {
			defer wg.Done()
			e.app.recordPlayerLeave(inst.ID, "Steve")
		}()
		wg.Wait()
		if online() != 0 {
			t.Fatalf("iteration %d: departed player resurrected by stale roster", i)
		}
	}
}

// Saving idle settings and revalidating a claimed stop must be
// serialized. Without that, a disable/re-enable round-trip can
// land its database writes while the revalidation is between
// reading the fresh settings and checking the claim marker, and
// if the invalidation has not been applied yet the marker still
// looks clean against settings that match the claim's again, so
// the queued stop fires against the new countdown. Either the
// revalidation completes first (the stop was still valid when
// checked, and the settings change applies after it) or the
// settings change completes first (its invalidation is in place
// and the revalidation aborts). The two never interleave.
func TestIdleSettingsChangeSerializesWithStopRevalidation(t *testing.T) {
	e := newTestEnv(t)
	inst := phase1Fixture(t, e, "bedrock-idle-settings-serial", game.Bedrock,
		"server-name=Test\nlevel-name=Bedrock level\nallow-list=true\n", nil)
	settings := limits.Default()
	settings.IdleEnabled, settings.IdleMinutes = true, 10
	if err := e.app.saveLimitsSettings(inst.ID, settings); err != nil {
		t.Fatal(err)
	}
	off := settings
	off.IdleEnabled = false
	roundTrip := func() error {
		if err := e.app.saveLimitsSettings(inst.ID, off); err != nil {
			return err
		}
		return e.app.saveLimitsSettings(inst.ID, settings)
	}
	countingZero := func() {
		tr := limits.NewIdleTracker(10)
		tr.Observe(true, 0, time.Now())
		e.app.idleMu.Lock()
		if e.app.idleTrackers == nil {
			e.app.idleTrackers = map[int64]*limits.IdleTracker{}
		}
		e.app.idleTrackers[inst.ID] = tr
		e.app.idleMu.Unlock()
	}
	acquire := func(context.Context) (func(), error) { return func() {}, nil }
	running := func() (string, string) { return "running", "run-1" }

	// Revalidation first: it pauses mid-check (fresh settings
	// already read, claim marker not yet checked) while a
	// settings round-trip is attempted. The round-trip must
	// wait for the revalidation, not slip between its steps.
	claim := &idleStopClaim{}
	e.app.idleClaims = map[int64][]*idleStopClaim{inst.ID: {claim}}
	countingZero()
	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	stopped := false
	stopDone := make(chan error, 1)
	go func() {
		stopDone <- e.app.stopIdleServer(context.Background(), inst, settings, "run-1", claim,
			acquire,
			func() (string, string) {
				enteredOnce.Do(func() { close(entered) })
				<-release
				return running()
			},
			func(context.Context) error {
				stopped = true
				return nil
			})
	}()
	<-entered
	settingsDone := make(chan error, 1)
	go func() { settingsDone <- roundTrip() }()
	select {
	case err := <-settingsDone:
		close(release)
		<-stopDone
		t.Fatalf("settings change interleaved with stop revalidation (err=%v)", err)
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	if err := <-stopDone; err != nil || !stopped {
		t.Fatalf("revalidation-first stop err=%v stopped=%v, want stop", err, stopped)
	}
	if err := <-settingsDone; err != nil {
		t.Fatalf("settings round-trip after revalidation: %v", err)
	}

	// Settings first: the round-trip completes, a poll starts
	// the new countdown, and the revalidation that follows
	// aborts on the invalidated claim even though the final
	// settings match the claim's again.
	claim = &idleStopClaim{}
	e.app.idleClaims = map[int64][]*idleStopClaim{inst.ID: {claim}}
	if err := roundTrip(); err != nil {
		t.Fatal(err)
	}
	seq := e.app.rosterSequence(inst.ID)
	settingsSeq := e.app.idleSettingsSequence(inst.ID)
	if _, _, applied := e.app.applyIdleObservation(inst.ID, 10, true, 0, seq, settingsSeq, time.Now()); !applied {
		t.Fatal("zero observation after round-trip not applied")
	}
	stopped = false
	err := e.app.stopIdleServer(context.Background(), inst, settings, "run-1", claim,
		acquire, running,
		func(context.Context) error {
			stopped = true
			return nil
		})
	if !errors.Is(err, errIdleStopAborted) || stopped {
		t.Fatalf("settings-first stop err=%v stopped=%v, want abort without stopping", err, stopped)
	}
}

// An idle observation fetched before the idle settings change must
// not be applied after it. The poll can read enabled settings,
// pause while its player-list request is in flight, and land after
// idle stop was disabled: applying it would recreate a counting
// tracker that the disable had just deleted, and re-enabling would
// retain that tracker, so time spent disabled would count toward
// the shutdown. The same applies to a disable/re-enable round-trip
// and a minutes change landing while the request is in flight,
// even when the final settings match the fetched ones again. A
// settings save that leaves the idle settings untouched does not
// stale the observation, and a fresh poll after the change counts
// from its own zero, never from the disabled span.
func TestIdleObservationFetchedBeforeSettingsChangeRejected(t *testing.T) {
	e := newTestEnv(t)
	inst := phase1Fixture(t, e, "bedrock-idle-obs-settings", game.Bedrock,
		"server-name=Test\nlevel-name=Bedrock level\nallow-list=true\n", nil)
	settings := limits.Default()
	settings.IdleEnabled, settings.IdleMinutes = true, 10
	off := settings
	off.IdleEnabled = false
	save := func(s limits.Settings) {
		t.Helper()
		if err := e.app.saveLimitsSettings(inst.ID, s); err != nil {
			t.Fatal(err)
		}
	}
	base := time.Now()

	// Fetched while enabled, applied after the disable landed.
	save(settings)
	seq := e.app.rosterSequence(inst.ID)
	settingsSeq := e.app.idleSettingsSequence(inst.ID)
	save(off)
	if _, stop, applied := e.app.applyIdleObservation(inst.ID, 10, true, 0, seq, settingsSeq, base); applied || stop {
		t.Fatalf("observation applied after disable: applied=%v stop=%v, want discarded", applied, stop)
	}
	// Re-enable long after the fetched zero: the disabled span
	// must not count, so the first fresh zero only starts the
	// countdown instead of stopping the server.
	save(settings)
	seq = e.app.rosterSequence(inst.ID)
	settingsSeq = e.app.idleSettingsSequence(inst.ID)
	_, stop, applied := e.app.applyIdleObservation(inst.ID, 10, true, 0, seq, settingsSeq, base.Add(11*time.Minute))
	if !applied || stop {
		t.Fatalf("fresh zero after re-enable applied=%v stop=%v, want counting without stop", applied, stop)
	}
	if status := e.app.idleStatusFor(inst); status.State != "counting" || status.Players != 0 {
		t.Fatalf("fresh zero after re-enable not counting from itself: %+v", status)
	}

	// Fetched before a disable/re-enable round-trip: the final
	// settings match the fetched ones again, but the observation
	// still predates the change and must be discarded.
	seq = e.app.rosterSequence(inst.ID)
	settingsSeq = e.app.idleSettingsSequence(inst.ID)
	save(off)
	save(settings)
	if _, stop, applied := e.app.applyIdleObservation(inst.ID, 10, true, 0, seq, settingsSeq, base.Add(12*time.Minute)); applied || stop {
		t.Fatalf("observation applied after disable/re-enable round-trip: applied=%v stop=%v, want discarded", applied, stop)
	}
	if status := e.app.idleStatusFor(inst); status.State == "counting" {
		t.Fatalf("round-trip observation started a countdown: %+v", status)
	}

	// Fetched before a minutes change: discarded under the old
	// minutes; a fresh poll under the new minutes applies.
	seq = e.app.rosterSequence(inst.ID)
	settingsSeq = e.app.idleSettingsSequence(inst.ID)
	changed := settings
	changed.IdleMinutes = 30
	save(changed)
	if _, stop, applied := e.app.applyIdleObservation(inst.ID, 10, true, 0, seq, settingsSeq, base.Add(13*time.Minute)); applied || stop {
		t.Fatalf("observation applied after minutes change: applied=%v stop=%v, want discarded", applied, stop)
	}
	seq = e.app.rosterSequence(inst.ID)
	settingsSeq = e.app.idleSettingsSequence(inst.ID)
	if _, stop, applied := e.app.applyIdleObservation(inst.ID, 30, true, 0, seq, settingsSeq, base.Add(13*time.Minute)); !applied || stop {
		t.Fatalf("fresh zero under new minutes applied=%v stop=%v, want counting", applied, stop)
	}

	// A save that leaves the idle settings untouched (CPU mode
	// only) does not stale an in-flight observation.
	seq = e.app.rosterSequence(inst.ID)
	settingsSeq = e.app.idleSettingsSequence(inst.ID)
	cpuOnly := changed
	cpuOnly.CPUMode = "priority"
	save(cpuOnly)
	if _, stop, applied := e.app.applyIdleObservation(inst.ID, 30, true, 0, seq, settingsSeq, base.Add(14*time.Minute)); !applied || stop {
		t.Fatalf("zero after CPU-only save applied=%v stop=%v, want counting", applied, stop)
	}
}

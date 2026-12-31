package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/limits"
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
	if e.app.claimIdleStop(inst, tr, settings, "running", "run-1", "run-1", time.Now()) {
		t.Fatal("claimed after join")
	}
	// Replaced tracker cannot claim.
	stale := newDue()
	e.app.idleTrackers[inst.ID] = newDue()
	if e.app.claimIdleStop(inst, stale, settings, "running", "run-1", "run-1", time.Now()) {
		t.Fatal("stale tracker claimed")
	}
	// Changed run cannot claim.
	tr = newDue()
	e.app.idleTrackers[inst.ID] = tr
	if e.app.claimIdleStop(inst, tr, settings, "running", "run-2", "run-1", time.Now()) {
		t.Fatal("changed run claimed")
	}
	// Valid claim succeeds once only.
	if !e.app.claimIdleStop(inst, tr, settings, "running", "run-1", "run-1", time.Now()) {
		t.Fatal("valid claim refused")
	}
	if e.app.claimIdleStop(inst, tr, settings, "running", "run-1", "run-1", time.Now()) {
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
	if _, err := e.app.checkRestartAdmission(inst, false, host); err == nil {
		t.Fatal("restart without baseline or confirmation passed admission")
	}
	// Confirmed once records the baseline.
	release, err := e.app.checkRestartAdmission(inst, true, host)
	if err != nil {
		t.Fatal(err)
	}
	release()
	// Same estimate and host: no fresh confirmation needed.
	release, err = e.app.checkRestartAdmission(inst, false, host)
	if err != nil {
		t.Fatalf("unchanged restart prompted: %v", err)
	}
	release()
	// Changed host size re-runs the gate.
	if _, err := e.app.checkRestartAdmission(inst, false, host/2); err == nil {
		t.Fatal("changed host restart passed without confirmation")
	}
	// Changed estimate re-runs the gate.
	inst.JVMXmx = "1998M"
	if _, err := e.app.checkRestartAdmission(inst, false, host); err == nil {
		t.Fatal("changed estimate restart passed without confirmation")
	}
}

package app

import (
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/monitoring"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

// Admission (roadmap Phase 1) is game-independent: the summed estimate
// of running plus starting servers is compared with host RAM. Passing
// the warn percent (default 85) warns; passing the confirm percent
// (default 100) requires explicit confirmation. Reservations are taken
// atomically under one mutex before spawn, so concurrent starts cannot
// both pass the confirm threshold unconfirmed.

type admissionEstimate struct {
	Bytes  int64
	Source string
}

type admissionDecision struct {
	EstimateBytes int64  `json:"estimate_bytes"`
	UsedBytes     int64  `json:"used_bytes"`
	TotalBytes    int64  `json:"total_bytes"`
	HostBytes     int64  `json:"host_bytes"`
	Percent       int    `json:"percent"`
	WarnPercent   int    `json:"warn_percent"`
	ConfirmPct    int    `json:"confirm_percent"`
	OverWarn      bool   `json:"over_warn"`
	OverConfirm   bool   `json:"over_confirm"`
	Source        string `json:"source"`
}

type admissionReservation struct {
	bytes   int64
	expires time.Time
}

// admissionConfirmError carries the decision so the API can return a
// structured confirmation prompt instead of a plain failure.
type admissionConfirmError struct {
	decision admissionDecision
	name     string
}

func (e *admissionConfirmError) Error() string {
	return fmt.Sprintf("starting %s would bring estimated memory to %d%% of host RAM (%s of %s); confirmation required",
		e.name, e.decision.Percent, fmtBytes(e.decision.TotalBytes), fmtBytes(e.decision.HostBytes))
}

func isAdmissionConfirmError(err error) bool {
	var target *admissionConfirmError
	return errors.As(err, &target)
}

func fmtBytes(n int64) string {
	const gib = int64(1) << 30
	if n >= gib {
		return fmt.Sprintf("%.1f GiB", float64(n)/float64(gib))
	}
	return fmt.Sprintf("%d MiB", n>>20)
}

// admissionEstimate re-detects the heap for modded servers from the
// pack's current JVM source (never the stale DB copy), uses the launch
// Xmx for Vanilla/Hytale, and a configurable native preset for games
// without a JVM heap.
// configOrDefault never panics on a nil Cfg (tests, partially built
// App): admission and limits fall back to shipped defaults.
func (a *App) configOrDefault() *config.Config {
	if a.Cfg != nil {
		return a.Cfg
	}
	return config.Default()
}

func (a *App) admissionEstimate(inst *instance.Instance) admissionEstimate {
	cfg := a.configOrDefault()
	preset := func(mb int64, label string) admissionEstimate {
		return admissionEstimate{Bytes: mb << 20, Source: label + " preset"}
	}
	switch inst.ServerType {
	case game.Bedrock:
		return preset(cfg.AdmissionBedrockMB, "Bedrock native")
	case game.Terraria:
		return preset(cfg.AdmissionTerrariaMB, "Terraria native")
	case game.ModdedJava:
		if jvm, err := minecraft.DetectJVMConfig(inst.AbsoluteDir(a.Home), inst.StartupScript); err == nil && jvm != nil && jvm.Xmx != "" {
			if bytes, err := minecraft.ParseMemoryBytes(jvm.Xmx); err == nil {
				return admissionEstimate{Bytes: bytes,
					Source: fmt.Sprintf("Xmx %s re-detected from %s", jvm.Xmx, jvm.SourceFile)}
			}
		}
		return preset(cfg.AdmissionModdedMB, "Modded (no Xmx detected)")
	case game.Hytale:
		if bytes, err := minecraft.ParseMemoryBytes(inst.JVMXmx); err == nil && inst.JVMXmx != "" {
			return admissionEstimate{Bytes: bytes, Source: "Xmx " + inst.JVMXmx}
		}
		return preset(cfg.AdmissionHytaleMB, "Hytale")
	default: // Vanilla Java and anything else with a launch Xmx.
		if bytes, err := minecraft.ParseMemoryBytes(inst.JVMXmx); err == nil && inst.JVMXmx != "" {
			return admissionEstimate{Bytes: bytes, Source: "Xmx " + inst.JVMXmx}
		}
		return admissionEstimate{Bytes: 2 << 30, Source: "default Xmx preset"}
	}
}

// reserveAdmission atomically checks and reserves memory for a start.
// hostBytes <= 0 reads the real host total; an unknown host total
// disables the check (never guess). The returned release must be called
// once the server is counted through its persisted running state or the
// start failed.
func (a *App) reserveAdmission(inst *instance.Instance, confirmed bool, hostBytes int64) (func(), admissionDecision, error) {
	if hostBytes <= 0 {
		hostBytes, _ = monitoring.HostMemory()
	}
	estimate := a.admissionEstimate(inst)
	decision := admissionDecision{
		EstimateBytes: estimate.Bytes, HostBytes: hostBytes, Source: estimate.Source,
		WarnPercent: a.configOrDefault().AdmissionWarnPercent, ConfirmPct: a.configOrDefault().AdmissionConfirmPercent,
	}
	if decision.WarnPercent == 0 {
		decision.WarnPercent = 85
	}
	if decision.ConfirmPct == 0 {
		decision.ConfirmPct = 100
	}
	noop := func() {}
	if hostBytes <= 0 {
		return noop, decision, nil
	}
	a.admissionMu.Lock()
	defer a.admissionMu.Unlock()
	if a.admissions == nil {
		a.admissions = map[int64]admissionReservation{}
	}
	now := time.Now()
	for id, res := range a.admissions {
		if now.After(res.expires) {
			delete(a.admissions, id)
		}
	}
	var used int64
	instances, err := a.Instances.List()
	if err != nil {
		return noop, decision, err
	}
	for _, other := range instances {
		if other.ID == inst.ID {
			continue
		}
		peer := int64(0)
		if res, ok := a.admissions[other.ID]; ok {
			peer = res.bytes
		}
		if state, ps := a.RunnerFor(other.ID).State(); runtimeOnline(state) {
			// A restarting peer still holds its old heap while
			// draining: count the larger of the reservation and
			// the launch estimate, never just the new smaller
			// reservation.
			if launch := a.launchEstimate(other, ps); launch > peer {
				peer = launch
			}
		}
		used = saturateAdd(used, peer)
	}
	// Saturate instead of wrapping: absurd Xmx estimates must read
	// as over-confirm, never wrap to a small total.
	decision.UsedBytes = used
	decision.TotalBytes = saturateAdd(used, estimate.Bytes)
	// Exact threshold comparison: flooring the percent first would
	// let 99.9% slip under a 100% confirm gate (and total*100 can
	// overflow int64 for absurd estimates, hence big.Int).
	decision.Percent = int(new(big.Int).Quo(
		new(big.Int).Mul(big.NewInt(decision.TotalBytes), big.NewInt(100)),
		big.NewInt(hostBytes)).Int64())
	atLeast := func(pct int) bool {
		lhs := new(big.Int).Mul(big.NewInt(decision.TotalBytes), big.NewInt(100))
		rhs := new(big.Int).Mul(big.NewInt(hostBytes), big.NewInt(int64(pct)))
		return lhs.Cmp(rhs) >= 0
	}
	decision.OverWarn = atLeast(decision.WarnPercent)
	decision.OverConfirm = atLeast(decision.ConfirmPct)
	if decision.OverConfirm && !confirmed {
		return noop, decision, &admissionConfirmError{decision: decision, name: inst.DisplayName}
	}
	a.admissions[inst.ID] = admissionReservation{bytes: estimate.Bytes, expires: now.Add(10 * time.Minute)}
	release := func() {
		a.admissionMu.Lock()
		defer a.admissionMu.Unlock()
		delete(a.admissions, inst.ID)
	}
	return release, decision, nil
}

// --- settings API -----------------------------------------------------------

type admissionSettings struct {
	WarnPercent    int   `json:"warn_percent"`
	ConfirmPercent int   `json:"confirm_percent"`
	BedrockMB      int64 `json:"bedrock_mb"`
	TerrariaMB     int64 `json:"terraria_mb"`
	HytaleMB       int64 `json:"hytale_mb"`
	ModdedMB       int64 `json:"modded_mb"`
	HostBytes      int64 `json:"host_bytes,omitempty"`
}

func (a *App) admissionSettingsView() admissionSettings {
	host, _ := monitoring.HostMemory()
	cfg := a.configOrDefault()
	return admissionSettings{
		WarnPercent: cfg.AdmissionWarnPercent, ConfirmPercent: cfg.AdmissionConfirmPercent,
		BedrockMB: cfg.AdmissionBedrockMB, TerrariaMB: cfg.AdmissionTerrariaMB,
		HytaleMB: cfg.AdmissionHytaleMB, ModdedMB: cfg.AdmissionModdedMB,
		HostBytes: host,
	}
}

func (a *App) handleAdmissionSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, a.admissionSettingsView())
}

func (a *App) handleAdmissionSettingsUpdate(w http.ResponseWriter, r *http.Request) {
	var req admissionSettings
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	next := *a.configOrDefault()
	next.AdmissionWarnPercent = req.WarnPercent
	next.AdmissionConfirmPercent = req.ConfirmPercent
	next.AdmissionBedrockMB = req.BedrockMB
	next.AdmissionTerrariaMB = req.TerrariaMB
	next.AdmissionHytaleMB = req.HytaleMB
	next.AdmissionModdedMB = req.ModdedMB
	if err := next.ValidateAdmission(); err != nil {
		writeErr(w, 400, err)
		return
	}
	if err := config.Save(a.Home, &next); err != nil {
		writeErr(w, 500, err)
		return
	}
	*a.Cfg = next
	u := currentUser(r)
	a.audit(u.ID, u.Username, "admission_settings_updated", "",
		fmt.Sprintf("warn=%d confirm=%d", req.WarnPercent, req.ConfirmPercent), remoteIP(r))
	writeJSON(w, 200, a.admissionSettingsView())
}

func saturateAdd(a, b int64) int64 {
	if a > 0 && b > 0 && a > (1<<63-1)-b {
		return 1<<63 - 1
	}
	return a + b
}

// admissionBaseline is the estimate and host size recorded when a
// server last successfully started or restarted, tied to that run's
// StartedAt so a later run never inherits it.
type admissionBaseline struct {
	estimateBytes int64
	hostBytes     int64
	startedAt     string
}

func (a *App) recordAdmissionBaseline(inst *instance.Instance, decision admissionDecision) {
	// Capture the run identity now: callers record only after the
	// start/restart actually came up, so the persisted state is the
	// run this estimate launched.
	startedAt := ""
	if _, ps := a.RunnerFor(inst.ID).State(); ps != nil {
		startedAt = ps.StartedAt
	}
	a.admissionMu.Lock()
	defer a.admissionMu.Unlock()
	if a.admissionStarts == nil {
		a.admissionStarts = map[int64]admissionBaseline{}
	}
	a.admissionStarts[inst.ID] = admissionBaseline{
		estimateBytes: decision.EstimateBytes, hostBytes: decision.HostBytes,
		startedAt: startedAt}
}

// launchEstimate is what a running peer actually holds: the estimate
// recorded for this exact run, not the saved configuration. Lowering
// -Xmx without a restart must not free accounted RAM while the JVM
// keeps its old heap. A run with no matching baseline (panel
// restarted, started outside admission) falls back to the saved
// estimate, the best available figure.
// Caller holds admissionMu.
func (a *App) launchEstimate(inst *instance.Instance, ps *supervisor.PersistedState) int64 {
	if baseline, ok := a.admissionStarts[inst.ID]; ok && ps != nil &&
		baseline.startedAt != "" && baseline.startedAt == ps.StartedAt {
		return baseline.estimateBytes
	}
	return a.admissionEstimate(inst).Bytes
}

// checkRestartAdmission runs before a running server is stopped. A
// restart with the same estimate on the same host needs no fresh
// confirmation: the server already holds that memory. Only a changed
// estimate (memory settings edited) or changed host size re-runs the
// admission gate, and declining leaves the server running. No
// recorded baseline (panel restarted, older supervisor) counts as
// changed, so the check still happens before any stop.
// hostBytes <= 0 reads the real host total.
//
// The baseline is NOT recorded here. The returned commit records it
// and must be called only after the restart actually succeeds:
// recording at check time would let a failed restart's retry skip
// admission even though the changed configuration never started.
func (a *App) checkRestartAdmission(inst *instance.Instance, confirmed bool, hostBytes int64) (release func(), commit func(), err error) {
	if hostBytes <= 0 {
		hostBytes, _ = monitoring.HostMemory()
	}
	estimate := a.admissionEstimate(inst)
	a.admissionMu.Lock()
	baseline, known := a.admissionStarts[inst.ID]
	a.admissionMu.Unlock()
	// The baseline must belong to the current run: after an
	// automatic restart reloads a smaller heap, restoring the
	// original larger heap must not match the old baseline and
	// skip confirmation.
	_, ps := a.RunnerFor(inst.ID).State()
	sameRun := ps != nil && baseline.startedAt != "" && baseline.startedAt == ps.StartedAt
	if known && sameRun && baseline.estimateBytes == estimate.Bytes && baseline.hostBytes == hostBytes {
		// Commit still records: the restart changes StartedAt, and
		// without a fresh baseline the next heap edit would be
		// counted against this run as if already launched.
		decision := admissionDecision{EstimateBytes: estimate.Bytes, HostBytes: hostBytes}
		return func() {}, func() { a.recordAdmissionBaseline(inst, decision) }, nil
	}
	release, decision, err := a.reserveAdmission(inst, confirmed, hostBytes)
	if err != nil {
		return func() {}, func() {}, err
	}
	commit = func() { a.recordAdmissionBaseline(inst, decision) }
	return release, commit, nil
}

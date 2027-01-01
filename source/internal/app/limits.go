package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/limits"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/monitoring"
	"github.com/Chansovisoth/Bonghos/internal/runtime/console"
)

// Phase 4 lax limits + idle auto-stop.
//
// CPU Unrestricted|Priority|Hard cores; RAM Unrestricted|Target|Hard
// with a visible safety ceiling and a configurable host swap default.
// Linux enforces through a per-game systemd scope (supervisor outside
// the cgroup), Windows through the Job Object (weight 1-9, hard rate
// cap, JobMemoryLimit; RAM target is notification/alert only, labelled).
// Unsupported hosts launch unlimited and label the limits ignored.
// Idle auto-stop is opt-in (off default), Java+Bedrock player detection,
// unknown player count never stops, a join cancels the countdown, and
// wake-on-join is deferred (labelled, not faked).

func idleSupported(inst *instance.Instance) bool {
	p, err := game.Lookup(inst.ServerType)
	return err == nil && (p.MinecraftJava || p.ID == game.Bedrock)
}

func (a *App) limitsXmxBytes(inst *instance.Instance) int64 {
	est := a.admissionEstimate(inst)
	if strings.HasPrefix(est.Source, "Xmx ") {
		return est.Bytes
	}
	return 0
}

type limitsView struct {
	Settings        limits.Settings   `json:"settings"`
	HostRAMBytes    int64             `json:"host_ram_bytes"`
	HostCores       int               `json:"host_cores"`
	SafetyCeilingMB int64             `json:"safety_ceiling_mb"`
	CeilingPercent  int               `json:"safety_ceiling_percent"`
	SwapDefaultMB   int64             `json:"swap_default_mb"`
	XmxMB           int64             `json:"xmx_mb,omitempty"`
	HeapOverheadMB  int64             `json:"heap_overhead_mb,omitempty"`
	Platform        string            `json:"platform"`
	PlatformNote    string            `json:"platform_note"`
	IdleSupported   bool              `json:"idle_supported"`
	Idle            limits.IdleStatus `json:"idle"`
	Status          *limits.Status    `json:"status,omitempty"`
	Running         bool              `json:"running"`
}

func (a *App) limitsViewFor(inst *instance.Instance) limitsView {
	hostRAM, _ := monitoring.HostMemory()
	xmx := a.limitsXmxBytes(inst)
	view := limitsView{
		Settings:       limits.Get(a.DB, inst.ID),
		HostRAMBytes:   hostRAM,
		HostCores:      runtime.NumCPU(),
		CeilingPercent: a.configOrDefault().LimitsSafetyCeilingPercent,
		SwapDefaultMB:  a.configOrDefault().LimitsSwapDefaultMB,
		IdleSupported:  idleSupported(inst),
	}
	if hostRAM > 0 {
		view.SafetyCeilingMB = a.configOrDefault().SafetyCeilingBytes(hostRAM) >> 20
	}
	if xmx > 0 {
		view.XmxMB = xmx >> 20
		view.HeapOverheadMB = limits.HeapOverheadBytes(xmx) >> 20
	}
	switch runtime.GOOS {
	case "windows":
		view.Platform = "windows-job"
		view.PlatformNote = "On Windows, a RAM target only alerts; it does not squeeze. Swap is ignored."
	default:
		view.Platform = "linux-systemd-scope"
		view.PlatformNote = "Priority yields under contention and bursts when idle. A RAM target squeezes first; a hard cap can kill the game. Limits need a systemd user manager, otherwise they are ignored."
	}
	state, ps := a.RunnerFor(inst.ID).State()
	view.Running = state == "running" || state == "starting"
	if ps != nil && ps.LimitsStatus != nil {
		view.Status = ps.LimitsStatus
	}
	view.Idle = a.idleStatusFor(inst)
	return view
}

func (a *App) idleStatusFor(inst *instance.Instance) limits.IdleStatus {
	s := limits.Get(a.DB, inst.ID)
	if !s.IdleEnabled {
		return limits.IdleStatus{Enabled: false, State: "off", Players: -1, Supported: idleSupported(inst)}
	}
	// Hold idleMu across Status: the tracker has no lock of its own
	// and every writer (Observe/Join/SetMinutes) runs under idleMu,
	// so reading it after unlocking races those writers.
	a.idleMu.Lock()
	defer a.idleMu.Unlock()
	tracker := a.idleTrackers[inst.ID]
	if tracker == nil {
		return limits.IdleStatus{Enabled: true, Minutes: s.IdleMinutes, State: "unknown", Players: -1, Supported: idleSupported(inst)}
	}
	return tracker.Status(time.Now())
}

type limitsRequest struct {
	limits.Settings
	ConfirmAboveCeiling bool `json:"confirm_above_ceiling"`
	ConfirmLowering     bool `json:"confirm_lowering"`
}

// handleConfigLimits saves per-server limits/idle and live-applies to a
// running game where safe. Lowering RAM below current usage needs
// explicit confirmation; a game started without a scope/job handle is
// labelled restart-required instead of pretending to be live.
func (a *App) handleConfigLimits(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	var req limitsRequest
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	next := req.Settings.Normalize()
	hostRAM, _ := monitoring.HostMemory()
	err = next.Validate(limits.Validation{
		HostRAMBytes: hostRAM, HostCores: runtime.NumCPU(),
		XmxBytes: a.limitsXmxBytes(inst), SafetyCeilingBytes: a.configOrDefault().SafetyCeilingBytes(hostRAM),
		ConfirmAboveCeiling: req.ConfirmAboveCeiling, IdleSupported: idleSupported(inst),
	})
	if err != nil {
		if strings.Contains(err.Error(), "safety ceiling") {
			writeJSON(w, 409, map[string]any{"error": err.Error(), "code": "limits_ceiling_confirm_required"})
			return
		}
		writeErr(w, 400, err)
		return
	}
	state, ps := a.RunnerFor(inst.ID).State()
	running := state == "running" || state == "starting"
	// Lowering a RAM target/hard below current usage can squeeze or kill
	// the game immediately: confirm first (or restart into the new cap).
	if running && next.RAMMode != "unrestricted" && ps != nil && ps.LimitsStatus != nil &&
		ps.LimitsStatus.MemoryCurrentBytes > next.RAMMB<<20 && !req.ConfirmLowering {
		writeJSON(w, 409, map[string]any{
			"error": fmt.Sprintf("current memory use %d MiB is above the new %s limit %d MiB; applying now may squeeze or kill the server. Confirm to apply live, or save and restart.",
				ps.LimitsStatus.MemoryCurrentBytes>>20, next.RAMMode, next.RAMMB),
			"code": "limits_lowering_confirm_required",
		})
		return
	}
	// Idle tracker follows the new setting immediately, and a
	// claimed idle stop is invalidated if the idle settings
	// changed, serialized with stop revalidation.
	if err := a.saveLimitsSettings(inst.ID, next); err != nil {
		writeErr(w, 500, err)
		return
	}

	applied := "saved"
	note := ""
	if running {
		if err := console.RequestLimits(a.Home, inst.ID, next, 10*time.Second); err != nil {
			applied = "restart-required"
			note = "saved; the running supervisor cannot apply limits live (" + err.Error() + "). Restart the server to apply."
		} else {
			applied = "live"
			note = "applied to the running server"
			if !next.Active() {
				note = "limits disabled; effective values cleared on the running server"
			}
		}
	}
	a.auditServer(inst.ID, u.ID, u.Username, "limits_updated", inst.Slug,
		fmt.Sprintf("cpu=%s priority=%d hard_cores=%g ram=%s ram_mb=%d swap=%s idle=%v/%dm applied=%s",
			next.CPUMode, next.CPUPriority, next.CPUHardCores, next.RAMMode, next.RAMMB, next.SwapMode, next.IdleEnabled, next.IdleMinutes, applied),
		remoteIP(r))
	a.recordEvent(inst.ID, CatLifecycle, "limits_updated", SevInfo, "Resource limits updated ("+applied+")", nil)
	view := a.limitsViewFor(inst)
	writeJSON(w, 200, map[string]any{"ok": true, "applied": applied, "note": note, "limits": view})
}

// ----- host limits settings ----------------------------------------------

type limitsSettings struct {
	SafetyCeilingPercent int   `json:"safety_ceiling_percent"`
	SwapDefaultMB        int64 `json:"swap_default_mb"`
	HostRAMBytes         int64 `json:"host_ram_bytes,omitempty"`
	SafetyCeilingMB      int64 `json:"safety_ceiling_mb,omitempty"`
}

func (a *App) limitsSettingsView() limitsSettings {
	hostRAM, _ := monitoring.HostMemory()
	v := limitsSettings{SafetyCeilingPercent: a.configOrDefault().LimitsSafetyCeilingPercent,
		SwapDefaultMB: a.configOrDefault().LimitsSwapDefaultMB, HostRAMBytes: hostRAM}
	if hostRAM > 0 {
		v.SafetyCeilingMB = a.configOrDefault().SafetyCeilingBytes(hostRAM) >> 20
	}
	return v
}

func (a *App) handleLimitsSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, a.limitsSettingsView())
}

func (a *App) handleLimitsSettingsUpdate(w http.ResponseWriter, r *http.Request) {
	var req limitsSettings
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	next := *a.configOrDefault()
	next.LimitsSafetyCeilingPercent = req.SafetyCeilingPercent
	next.LimitsSwapDefaultMB = req.SwapDefaultMB
	if err := next.ValidateLimits(); err != nil {
		writeErr(w, 400, err)
		return
	}
	if err := config.Save(a.Home, &next); err != nil {
		writeErr(w, 500, err)
		return
	}
	*a.Cfg = next
	u := currentUser(r)
	a.audit(u.ID, u.Username, "limits_settings_updated", "",
		fmt.Sprintf("ceiling=%d%% swap_default_mb=%d", req.SafetyCeilingPercent, req.SwapDefaultMB), remoteIP(r))
	writeJSON(w, 200, a.limitsSettingsView())
}

// ----- idle auto-stop loop -------------------------------------------------

// idleLoop polls player state for idle-enabled servers regardless of UI
// subscribers (the old subscriber-gated Java-only polling is unfit for
// stopping servers). Unknown state resets the countdown; only a full
// known-zero span stops the server, gracefully.
func (a *App) idleLoop(ctx context.Context) {
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		instances, err := a.Instances.List()
		if err != nil {
			continue
		}
		for _, inst := range instances {
			s := limits.Get(a.DB, inst.ID)
			if !s.IdleEnabled || !idleSupported(inst) {
				continue
			}
			r := a.RunnerFor(inst.ID)
			if st, _ := r.State(); st != "running" {
				a.idleMu.Lock()
				delete(a.idleTrackers, inst.ID)
				a.idleMu.Unlock()
				continue
			}
			go a.idleObserve(inst, s)
		}
	}
}

func (a *App) idleObserve(inst *instance.Instance, s limits.Settings) {
	// The loop's settings snapshot may already be stale; re-read so a
	// disable or minutes change is honoured from the start.
	s = limits.Get(a.DB, inst.ID)
	if !s.IdleEnabled {
		return
	}
	r := a.RunnerFor(inst.ID)
	_, before := r.State()
	rosterSeq := a.rosterSequence(inst.ID)
	settingsSeq := a.idleSettingsSequence(inst.ID)
	msg, err := console.Request(a.Home, inst.ID, "player_list", "", "", 6*time.Second)
	known := false
	count := 0
	var names []string
	if err == nil && msg != nil {
		count, names, known = minecraft.ParsePlayerList(msg.Line)
	}
	current, after := r.State()
	if current != "running" || before == nil || after == nil || before.StartedAt != after.StartedAt {
		return // server changed under us; state is unknown, never stop
	}
	// Settings may have changed during the request; never observe
	// (or stop) under a superseded configuration. This re-read is
	// only an early exit: applyIdleObservation revalidates under
	// idleSettingsMu, serialized with settings saves, and rejects
	// the observation if an idle settings change landed at any
	// point after the fetch started, including after this re-read.
	s = limits.Get(a.DB, inst.ID)
	if !s.IdleEnabled {
		return
	}
	tracker, stop, applied := a.applyIdleObservation(inst.ID, s.IdleMinutes, known, count, rosterSeq, settingsSeq, time.Now())
	if !applied {
		return // a join, leave or idle settings change landed while the request was in flight; the reply is stale
	}
	if known && !a.reconcileOnlineIfCurrent(inst.ID, names, rosterSeq) {
		return // a join or leave landed after the observation; the roster is stale
	}
	if !stop {
		return
	}
	// Recheck the player list as close to the stop as possible, and
	// only then claim. The request can take six seconds; claiming
	// first would delete the tracker, so a join, disable or restart
	// landing during the request would be invisible and the stop
	// would act on stale state. Unknown player state (timeout,
	// unparseable reply) aborts: never stop on a guess. The stop
	// itself queues behind any lifecycle operation already holding
	// the server lock (a restart, say), so stopIdleServer
	// revalidates run and idle state once the lock is held, before
	// stopping. Residual: a join after that revalidation, while
	// the stop command executes, can still be stopped; the game
	// gives no atomic join-versus-stop guarantee to close that
	// last window.
	claim, confirmed := a.confirmIdleStop(inst, tracker, s, after.StartedAt,
		func() (*console.Message, error) {
			return console.Request(a.Home, inst.ID, "player_list", "", "", 6*time.Second)
		},
		func() (string, string) {
			state, ps := r.State()
			startedAt := ""
			if ps != nil {
				startedAt = ps.StartedAt
			}
			return state, startedAt
		})
	if !confirmed {
		return
	}
	// Queue budget covers a restart ahead of us (graceful stop
	// plus start); stopIdleServer starts a fresh stop budget once
	// the lock is held, so queueing cannot eat the stop itself.
	queueCtx, cancel := context.WithTimeout(context.Background(),
		time.Duration(2*a.configOrDefault().GracefulStopSeconds+120)*time.Second)
	defer cancel()
	claimRosterSeq := a.rosterSequence(inst.ID)
	a.finishIdleStop(inst, s.IdleMinutes, func() error {
		return a.stopIdleServer(queueCtx, inst, s, after.StartedAt, claim,
			r.acquireWait,
			func() (string, string) {
				state, ps := r.State()
				startedAt := ""
				if ps != nil {
					startedAt = ps.StartedAt
				}
				return state, startedAt
			},
			func(ctx context.Context) error {
				// Final recheck under the server lock: a join
				// while this stop queued (recorded or not)
				// must call it off. Unknown also aborts.
				if a.rosterSequence(inst.ID) != claimRosterSeq {
					return errIdleStopAborted
				}
				msg, err := console.Request(a.Home, inst.ID, "player_list", "", "", 6*time.Second)
				if err != nil || msg == nil {
					return errIdleStopAborted
				}
				count, names, known := minecraft.ParsePlayerList(msg.Line)
				if !known || count > 0 || a.rosterSequence(inst.ID) != claimRosterSeq {
					if known && count > 0 {
						a.reconcileOnlineIfCurrent(inst.ID, names, claimRosterSeq)
					}
					return errIdleStopAborted
				}
				// The RPC window could have changed settings or
				// invalidated the claim without touching the
				// roster sequence (idle disabled mid-RPC):
				// revalidate everything stopIdleServer checked
				// before the RPC.
				if !a.revalidateIdleClaim(inst, s, after.StartedAt, claim) {
					return errIdleStopAborted
				}
				return r.stopLocked(ctx)
			})
	})
}

// confirmIdleStop runs the final player-list recheck and, only if
// it still shows a known zero, claims the stop. Everything the
// request window could have changed is revalidated after it
// returns: fresh settings, tracker identity and due state (a join
// or unknown observation cancels Due), and run identity, via
// claimIdleStop. Any doubt aborts this attempt; the next poll
// decides under the new state.
func (a *App) confirmIdleStop(inst *instance.Instance, tracker *limits.IdleTracker,
	s limits.Settings, wantStartedAt string,
	fetch func() (*console.Message, error),
	runState func() (string, string)) (*idleStopClaim, bool) {
	rosterSeq := a.rosterSequence(inst.ID)
	msg, err := fetch()
	if a.rosterSequence(inst.ID) != rosterSeq {
		// A join or leave landed while the recheck was in
		// flight. The reply predates it, so it must not
		// overwrite the join state or the online roster, and
		// the stop is off.
		return nil, false
	}
	if err != nil || msg == nil {
		a.idleObserveUnknown(inst.ID, tracker)
		return nil, false
	}
	count, names, known := minecraft.ParsePlayerList(msg.Line)
	if !known {
		a.idleObserveUnknown(inst.ID, tracker)
		return nil, false
	}
	if !a.reconcileOnlineIfCurrent(inst.ID, names, rosterSeq) {
		// A join or leave landed between the sequence check
		// above and the roster write; the reply predates it,
		// so the stop is off and the roster must not overwrite
		// the join or leave record.
		return nil, false
	}
	if count > 0 {
		a.idleMu.Lock()
		if a.idleTrackers[inst.ID] == tracker {
			tracker.Join()
		}
		a.invalidateIdleClaimsLocked(inst.ID)
		a.idleMu.Unlock()
		return nil, false
	}
	state, startedAt := runState()
	return a.claimIdleStop(inst, tracker, s, state, startedAt, wantStartedAt, time.Now())
}

// idleObserveUnknown resets the countdown after an unknown player
// state, unless the tracker was already replaced.
func (a *App) idleObserveUnknown(instID int64, tracker *limits.IdleTracker) {
	a.idleMu.Lock()
	defer a.idleMu.Unlock()
	if a.idleTrackers[instID] == tracker {
		tracker.Observe(false, 0, time.Now())
	}
}

// claimIdleStop is the final guard before an idle stop. It rechecks
// fresh settings (enabled, minutes unchanged), tracker identity and
// due state, and run identity, then claims the tracker by deleting
// it in the same critical section and leaving an idleStopClaim
// marker behind: duplicate observers cannot re-trigger, and a join
// while the stop queues invalidates the marker even if the player
// leaves again before the lock is granted. Any mismatch aborts
// this attempt; the next poll decides under the new state.
func (a *App) claimIdleStop(inst *instance.Instance, tracker *limits.IdleTracker,
	s limits.Settings, state, startedAt, wantStartedAt string, now time.Time) (*idleStopClaim, bool) {
	// Serialized with saving settings (saveLimitsSettings): the
	// fresh-settings read and the claim creation are one critical
	// section, so a settings change cannot land between them and
	// leave a claim that its invalidation never saw.
	a.idleSettingsMu.Lock()
	defer a.idleSettingsMu.Unlock()
	fresh := limits.Get(a.DB, inst.ID)
	if !fresh.IdleEnabled || fresh.IdleMinutes != s.IdleMinutes {
		return nil, false
	}
	if state != "running" || startedAt == "" || startedAt != wantStartedAt {
		return nil, false
	}
	a.idleMu.Lock()
	defer a.idleMu.Unlock()
	if a.idleTrackers[inst.ID] != tracker || !tracker.Due(now) {
		return nil, false
	}
	delete(a.idleTrackers, inst.ID)
	claim := &idleStopClaim{}
	if a.idleClaims == nil {
		a.idleClaims = map[int64][]*idleStopClaim{}
	}
	a.idleClaims[inst.ID] = append(a.idleClaims[inst.ID], claim)
	return claim, true
}

// idleStopClaim is the invalidation marker for one claimed idle
// stop. Claiming deletes the tracker, so without a marker a join
// while the stop queues, followed by the player leaving and the
// next poll recreating a counting-zero tracker, would look exactly
// like an unchanged server to the under-lock revalidation and the
// queued stop would fire against the new countdown. idleJoin marks
// every outstanding claim invalidated; stopIdleServer aborts an
// invalidated claim and releases its marker. Guarded by idleMu.
type idleStopClaim struct {
	invalidated bool
}

// invalidateIdleClaimsLocked marks every outstanding claimed stop
// for the server as called off. Caller holds idleMu.
func (a *App) invalidateIdleClaimsLocked(instID int64) {
	for _, claim := range a.idleClaims[instID] {
		claim.invalidated = true
	}
}

// releaseIdleClaim drops a claim marker once its stop has run or
// aborted, so a later join cannot invalidate a finished claim and
// markers do not accumulate.
func (a *App) releaseIdleClaim(instID int64, claim *idleStopClaim) {
	if claim == nil {
		return
	}
	a.idleMu.Lock()
	defer a.idleMu.Unlock()
	claims := a.idleClaims[instID]
	for i, c := range claims {
		if c == claim {
			a.idleClaims[instID] = append(claims[:i], claims[i+1:]...)
			break
		}
	}
	if len(a.idleClaims[instID]) == 0 {
		delete(a.idleClaims, instID)
	}
}

// rosterSequence snapshots the per-server roster counter. A
// player-list request captures it before it starts; if a join or
// leave is recorded while the request is in flight the counter
// moves and the reply, which predates that change, is discarded
// instead of overwriting the join or leave state.
func (a *App) rosterSequence(instID int64) uint64 {
	a.idleMu.Lock()
	defer a.idleMu.Unlock()
	return a.rosterSeq[instID]
}

// bumpRosterSequenceLocked moves the roster counter so any
// player-list reply requested before this join or leave is
// discarded as stale. Caller holds idleMu.
func (a *App) bumpRosterSequenceLocked(instID int64) {
	if a.rosterSeq == nil {
		a.rosterSeq = map[int64]uint64{}
	}
	a.rosterSeq[instID]++
}

// idleSettingsSequence snapshots the per-server idle settings
// counter. A player-list request captures it before it starts; if
// the idle settings change while the request is in flight the
// counter moves and the reply, fetched under the old settings, is
// discarded instead of being applied under the new ones.
func (a *App) idleSettingsSequence(instID int64) uint64 {
	a.idleMu.Lock()
	defer a.idleMu.Unlock()
	return a.idleSettingsSeq[instID]
}

// applyIdleObservation records one poll observation unless a join
// or leave landed after the poll started (rosterSeq no longer
// current) or the idle settings changed after the poll started
// (settingsSeq no longer current, or fresh settings no longer
// match), in which case the observation is stale and nothing is
// mutated. Validation and application run under idleSettingsMu,
// serialized with saving settings: without that, an observation
// that read enabled settings could pause, land after a disable
// deleted the tracker, and recreate a counting tracker that
// re-enabling then retained, so time spent disabled counted
// toward the shutdown. Either the observation applies first
// under the settings it was fetched with and the save then
// deletes or resets the tracker, or the save completes first and
// the observation is rejected.
func (a *App) applyIdleObservation(instID int64, minutes int, known bool, count int,
	rosterSeq, settingsSeq uint64, now time.Time) (tracker *limits.IdleTracker, stop, applied bool) {
	a.idleSettingsMu.Lock()
	defer a.idleSettingsMu.Unlock()
	fresh := limits.Get(a.DB, instID)
	a.idleMu.Lock()
	defer a.idleMu.Unlock()
	if a.rosterSeq[instID] != rosterSeq || a.idleSettingsSeq[instID] != settingsSeq ||
		!fresh.IdleEnabled || fresh.IdleMinutes != minutes {
		return a.idleTrackers[instID], false, false
	}
	if a.idleTrackers == nil {
		a.idleTrackers = map[int64]*limits.IdleTracker{}
	}
	tracker = a.idleTrackers[instID]
	if tracker == nil {
		tracker = limits.NewIdleTracker(minutes)
		a.idleTrackers[instID] = tracker
	}
	tracker.SetMinutes(minutes)
	stop = tracker.Observe(known, count, now)
	if known && count > 0 {
		// Players present calls off any claimed stop still
		// queued, even if no log join was observed for them.
		a.invalidateIdleClaimsLocked(instID)
	}
	return tracker, stop, true
}

// errIdleStopAborted means the claimed idle stop was called off
// because the world changed while it queued for the server lock.
// It is not a stop failure and must not be audited as one.
var errIdleStopAborted = errors.New("idle stop aborted: server state changed while queued")

// revalidateIdleClaim rechecks fresh idle settings, run identity,
// claim invalidation and tracker state, serialized with settings
// saves like stopIdleServer's under-lock revalidation.
func (a *App) revalidateIdleClaim(inst *instance.Instance, s limits.Settings, wantStartedAt string, claim *idleStopClaim) bool {
	a.idleSettingsMu.Lock()
	defer a.idleSettingsMu.Unlock()
	fresh := limits.Get(a.DB, inst.ID)
	if !fresh.IdleEnabled || fresh.IdleMinutes != s.IdleMinutes {
		return false
	}
	state, ps := a.RunnerFor(inst.ID).State()
	if state != "running" || ps == nil || ps.StartedAt == "" || ps.StartedAt != wantStartedAt {
		return false
	}
	a.idleMu.Lock()
	defer a.idleMu.Unlock()
	if claim != nil && claim.invalidated {
		return false
	}
	if tracker := a.idleTrackers[inst.ID]; tracker != nil {
		status := tracker.Status(time.Now())
		if status.State != "counting" || status.Players != 0 {
			return false
		}
	}
	return true
}

// stopIdleServer queues for the runner (server) lock like any
// lifecycle operation, then revalidates everything the queue wait
// could have changed before stopping: the claim marker (a join
// during the wait invalidates it, even if the player has since
// left and a new zero countdown is running), fresh idle settings
// (still enabled, minutes unchanged), run identity (still
// running, same StartedAt the claim was made against), and idle
// state. The claim deleted the tracker, so a tracker present now
// was recreated during the wait: by a join (players), a settings
// save or an unknown observation (unknown), or the next poll
// still seeing a known zero (counting, which keeps the stop valid
// only while the marker is clean). Anything else aborts. Holding
// the lock means no restart, start or stop can interleave between
// this revalidation and the stop, so a restart queued ahead of
// the idle stop can no longer create a fresh run that the stale
// stop then kills. On abort the next poll rebuilds the tracker
// under the new state, so the countdown restarts rather than
// resuming.
func (a *App) stopIdleServer(ctx context.Context, inst *instance.Instance,
	s limits.Settings, wantStartedAt string, claim *idleStopClaim,
	acquire func(context.Context) (func(), error),
	runState func() (string, string),
	stopLocked func(context.Context) error) error {
	defer a.releaseIdleClaim(inst.ID, claim)
	release, err := acquire(ctx)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			// Still queued when the budget ran out: the state
			// this claim was made against is long gone, and the
			// next poll decides afresh. Not a stop failure.
			return errIdleStopAborted
		}
		return err
	}
	defer release()
	// Serialized with saving settings (saveLimitsSettings): the
	// fresh-settings read and the claim/tracker check are one
	// critical section. Without it, a disable/re-enable (or
	// minutes round-trip) could land its database writes between
	// the two while its claim invalidation was still pending, so
	// fresh settings matched the claim's again and the marker
	// still looked clean. Either the settings change completes
	// first and its invalidation aborts this stop, or this
	// revalidation completes first under the settings it read
	// and the change applies after it. The lock is released
	// before stopping, so a settings save never waits out a
	// graceful stop.
	revalidate := func() bool {
		a.idleSettingsMu.Lock()
		defer a.idleSettingsMu.Unlock()
		fresh := limits.Get(a.DB, inst.ID)
		if !fresh.IdleEnabled || fresh.IdleMinutes != s.IdleMinutes {
			return false
		}
		state, startedAt := runState()
		if state != "running" || startedAt == "" || startedAt != wantStartedAt {
			return false
		}
		a.idleMu.Lock()
		defer a.idleMu.Unlock()
		if claim != nil && claim.invalidated {
			return false
		}
		if tracker := a.idleTrackers[inst.ID]; tracker != nil {
			status := tracker.Status(time.Now())
			if status.State != "counting" || status.Players != 0 {
				return false
			}
		}
		return true
	}
	if !revalidate() {
		return errIdleStopAborted
	}
	stopCtx, cancel := context.WithTimeout(context.Background(),
		time.Duration(a.configOrDefault().GracefulStopSeconds+40)*time.Second)
	defer cancel()
	return stopLocked(stopCtx)
}

// finishIdleStop runs the stop and only then records the outcome:
// idle_stopped on success, idle_stop_failed on error. Recording
// before the stop asserted stops that never happened.
func (a *App) finishIdleStop(inst *instance.Instance, minutes int, stop func() error) {
	if err := stop(); err != nil {
		if errors.Is(err, errIdleStopAborted) {
			a.Logf("idle auto-stop %s: %v", inst.Slug, err)
			return
		}
		a.Logf("idle auto-stop %s: %v", inst.Slug, err)
		a.recordEvent(inst.ID, CatLifecycle, "idle_stop_failed", SevWarning,
			"Idle auto-stop failed: "+err.Error(), nil)
		a.auditServer(inst.ID, 0, "system", "idle_stop_failed", inst.Slug,
			err.Error(), "")
		return
	}
	a.recordEvent(inst.ID, CatLifecycle, "idle_stopped", SevInfo,
		fmt.Sprintf("Idle auto-stop: no players for %d minutes", minutes), nil)
	a.auditServer(inst.ID, 0, "system", "idle_stopped", inst.Slug,
		fmt.Sprintf("no players for %d minutes", minutes), "")
}

// idleJoin cancels a countdown as soon as a join is observed in the log,
// without waiting for the next poll. It bumps the roster sequence
// so any player-list reply requested before the join is discarded
// as stale, and invalidates every claimed idle stop still queued for
// the server lock: the join calls those stops off even if the
// player leaves again and a new zero countdown starts before the
// lock is granted. If the tracker is absent because a stop claimed
// it, recreate it in the players state as well, so the under-lock
// revalidation sees the join either way. The settings read and
// tracker recreation run under idleSettingsMu, serialized with
// settings saves like observation application: reading enabled
// settings and then recreating the tracker after a disable had
// deleted it would leave a tracker behind while idle stop is off.
func (a *App) idleJoin(instID int64) {
	a.idleSettingsMu.Lock()
	defer a.idleSettingsMu.Unlock()
	s := limits.Get(a.DB, instID)
	a.idleMu.Lock()
	defer a.idleMu.Unlock()
	// The sequence bump and claim invalidation happen even while
	// idle stop is disabled: fetched-roster reconciliation relies
	// on the sequence regardless of idle settings, and a join
	// during a disable/re-enable cycle must not be invisible.
	a.bumpRosterSequenceLocked(instID)
	a.invalidateIdleClaimsLocked(instID)
	if !s.IdleEnabled {
		return
	}
	if a.idleTrackers == nil {
		a.idleTrackers = map[int64]*limits.IdleTracker{}
	}
	tr := a.idleTrackers[instID]
	if tr == nil {
		tr = limits.NewIdleTracker(s.IdleMinutes)
		a.idleTrackers[instID] = tr
	}
	tr.Join()
}

// saveLimitsSettings persists limits settings and applies the
// idle side effects as one critical section under idleSettingsMu,
// serialized with idle-stop claim and revalidation. The previous
// settings read, the database write and the claim invalidation
// must not interleave with a revalidation: a round-trip whose
// writes landed while its invalidation was still pending would
// leave fresh settings matching a queued claim's again with the
// marker still clean, and the stop would fire against the new
// countdown.
func (a *App) saveLimitsSettings(instID int64, next limits.Settings) error {
	a.idleSettingsMu.Lock()
	defer a.idleSettingsMu.Unlock()
	prev := limits.Get(a.DB, instID)
	if err := limits.Save(a.DB, instID, next); err != nil {
		return err
	}
	a.applyIdleSettingsChangeLocked(instID, prev, next)
	return nil
}

// applyIdleSettingsChangeLocked makes the idle tracker follow a
// saved limits settings change and invalidates every claimed
// idle stop still queued when the idle settings themselves
// changed; caller holds idleSettingsMu. The under-lock
// revalidation compares fresh settings with the claim's, so
// disabling and re-enabling (or changing the minutes and
// changing them back) while a stop queues would otherwise look
// unchanged once a poll recreates a counting-zero tracker, and
// the queued stop would fire against the new countdown instead
// of letting it run its full span. Invalidating on the first
// change keeps the marker invalidated across the cycle.
func (a *App) applyIdleSettingsChangeLocked(instID int64, prev, next limits.Settings) {
	a.idleMu.Lock()
	defer a.idleMu.Unlock()
	if prev.IdleEnabled != next.IdleEnabled || prev.IdleMinutes != next.IdleMinutes {
		a.invalidateIdleClaimsLocked(instID)
		// Stale every observation fetched before this change:
		// it must not recreate the tracker deleted below, or
		// apply under minutes it was not fetched with, even if
		// a later save restores the same settings.
		if a.idleSettingsSeq == nil {
			a.idleSettingsSeq = map[int64]uint64{}
		}
		a.idleSettingsSeq[instID]++
	}
	if a.idleTrackers == nil {
		a.idleTrackers = map[int64]*limits.IdleTracker{}
	}
	if next.IdleEnabled {
		if tr := a.idleTrackers[instID]; tr != nil {
			tr.SetMinutes(next.IdleMinutes)
		} else {
			a.idleTrackers[instID] = limits.NewIdleTracker(next.IdleMinutes)
		}
	} else {
		delete(a.idleTrackers, instID)
	}
}

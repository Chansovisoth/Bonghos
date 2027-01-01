package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/bot"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/playit"
	"github.com/Chansovisoth/Bonghos/internal/runtime/console"
	"github.com/Chansovisoth/Bonghos/internal/runtime/systemd"
	"github.com/Chansovisoth/Bonghos/internal/scheduler"
	"github.com/Chansovisoth/Bonghos/internal/security"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

// Runner manages a game's user service or detached supervisor and communicates
// with the running supervisor over its protected Unix socket.
type Runner struct {
	app *App
	id  int64

	mu                 sync.Mutex
	busy               string // active lifecycle operation name ("" when idle)
	console            *console.Client
	attaching          bool
	phases             map[string]bool
	phaseRun           string
	diagnosisRun       string
	diagnoses          map[string]bool
	diagnosisMu        sync.Mutex
	hytaleHistory      sync.Once
	hytaleSavedIDs     []string
	hytaleUpdate       hytaleUpdateStatus
	hytaleCheck        *hytaleUpdateCheck
	hytaleUpdateRun    string
	hytaleUpdatePoll   time.Time
	hytaleAuth         string
	hytaleAuthRun      string
	hytaleAuthProbeRun string
	hytaleAuthProbeAt  time.Time
}

var ErrBusy = errors.New("another lifecycle operation is in progress")

func (a *App) RunnerFor(id int64) *Runner {
	a.runnersMu.Lock()
	defer a.runnersMu.Unlock()
	if a.runners[id] == nil {
		a.runners[id] = &Runner{app: a, id: id}
	}
	return a.runners[id]
}

func (r *Runner) server() (*instance.Instance, error) {
	if r.id <= 0 {
		return nil, errors.New("no server project selected")
	}
	return r.app.Instances.ByID(r.id)
}

func (r *Runner) unit() string {
	if legacy, err := supervisor.LoadPersisted(r.app.Home); err == nil && legacy.InstanceID == r.id {
		if stale, _ := supervisor.StaleCheck(legacy); !stale && systemd.IsActive(systemd.ServiceMinecraft) {
			return systemd.ServiceMinecraft
		}
	}
	return systemd.ServerUnit(r.id)
}

func (r *Runner) acquire() (func(), error) {
	if _, err := r.server(); err != nil {
		return nil, err
	}
	release, err := operations.ServerLock(r.app.Home, r.id)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBusy, err)
	}
	return release, nil
}

// acquireWait queues behind the operation currently holding this server
// instead of rejecting. Different servers never block each other.
func (r *Runner) acquireWait(ctx context.Context) (func(), error) {
	if _, err := r.server(); err != nil {
		return nil, err
	}
	return operations.WaitServerLock(ctx, r.app.Home, r.id)
}

// State reads the persisted supervisor state, verifying process liveness.
func (r *Runner) State() (string, *supervisor.PersistedState) {
	ps, err := supervisor.LoadServerState(r.app.Home, r.id)
	if err != nil || ps == nil {
		return "stopped", nil
	}
	stale, _ := supervisor.StaleCheck(ps)
	if !stale && supervisor.Orphaned(ps) {
		return "orphaned", ps
	}
	if stale && ps.State != supervisor.StateCrashed {
		return "stopped", ps
	}
	return string(ps.State), ps
}

// Online reports whether the game server is running.
func (r *Runner) Online() bool {
	st, _ := r.State()
	return runtimeOnline(st)
}

func runtimeOnline(state string) bool {
	switch state {
	case "running", "starting", "stopping", "restarting", "orphaned":
		return true
	default:
		return false
	}
}

type admissionContextKey struct{}

// WithAdmissionConfirmed marks a start the user explicitly confirmed
// past the admission confirm threshold.
func WithAdmissionConfirmed(ctx context.Context) context.Context {
	return context.WithValue(ctx, admissionContextKey{}, true)
}

func admissionConfirmed(ctx context.Context) bool {
	v, _ := ctx.Value(admissionContextKey{}).(bool)
	return v
}

// Start launches the supervisor for this server.
func (r *Runner) Start(ctx context.Context) error {
	release, err := r.acquireWait(ctx)
	if err != nil {
		return err
	}
	defer release()
	if r.Online() {
		return errors.New("server is already running")
	}
	return r.startNoLock(ctx)
}

func (r *Runner) startAtBoot(ctx context.Context, queued *instance.Instance, previousStart string) (bool, error) {
	release, err := r.acquire()
	if err != nil {
		return false, err
	}
	defer release()
	inst, err := r.server()
	if err != nil {
		return false, err
	}
	state, persisted := r.State()
	if runtimeOnline(state) || !canResumeAtBoot(inst, persisted) ||
		inst.LastStartedAt != queued.LastStartedAt || inst.LastStoppedAt != queued.LastStoppedAt ||
		persisted.StartedAt != previousStart {
		return false, nil
	}
	if err := r.startInstanceLocked(WithAdmissionConfirmed(ctx), inst); err != nil {
		return false, err
	}
	return true, nil
}

func (r *Runner) validateStartable(ctx context.Context, inst *instance.Instance, current *supervisor.PersistedState) error {
	// A pending move/update journal must recover before the game
	// starts on a possibly half-swapped tree; this also stops the
	// Windows updater restarting games ahead of deferred recovery.
	for _, suffix := range []string{serverMoveSuffix, config.ServerUpdateJournal} {
		if _, err := os.Lstat(config.ServerRuntimePath(r.app.Home, inst.ID, suffix)); err == nil {
			return errors.New("server files are being recovered after an interrupted move or update; wait for recovery to finish, then start again")
		}
	}
	if err := r.app.checkStorage(inst); err != nil {
		return err
	}
	if err := r.app.checkDirectoryOwnership(inst); err != nil {
		return err
	}
	dir := inst.AbsoluteDir(r.app.Home)
	profile, err := game.Lookup(inst.ServerType)
	if err != nil {
		return err
	}
	if _, err := profile.LaunchForVersion(dir, inst.StartupScript, inst.JavaSelection, inst.JVMXms, inst.JVMXmx, inst.MinecraftVersion); err != nil {
		return err
	}
	if err := profile.CheckPrerequisites(); err != nil {
		return err
	}
	if profile.MinecraftJava && !r.app.eulaAccepted(inst) {
		return errors.New("the Minecraft EULA has not been accepted (eula.txt must contain eula=true)")
	}
	if inst.ExternalDirectory {
		path := config.ServerRuntimePath(r.app.Home, inst.ID, ".mount")
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			if err := r.app.recordMount(inst); err != nil {
				return err
			}
		}
	}
	if err := r.app.checkPorts(inst, profile, current); !errors.Is(err, playit.ErrReservedPort) {
		return err
	}
	if err := r.app.releaseStoppedPlayitPorts(ctx, inst, profile); err != nil {
		return err
	}
	return r.app.checkPorts(inst, profile, current)
}

func containsEulaTrue(s string) bool {
	for _, line := range splitLines(s) {
		line = trimSpace(line)
		if line == "eula=true" || line == "eula = true" {
			return true
		}
	}
	return false
}

// spawnDetachedSupervisor is the non-systemd fallback: a detached child
// running `bonghos supervisor` in its own session.
func (r *Runner) spawnDetachedSupervisor() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, "--home", r.app.Home, "supervisor", "--server", strconv.FormatInt(r.id, 10))
	cmd.Dir = r.app.Home
	host.Detach(cmd)
	logPath := filepath.Join(r.app.Home, config.DirLogs, fmt.Sprintf("supervisor-%d.log", r.id))
	if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		cmd.Stdout, cmd.Stderr = f, f
		defer f.Close()
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // reap
	return nil
}

// Stop performs a graceful stop through the supervisor.
func (r *Runner) Stop(ctx context.Context) error {
	release, err := r.acquireWait(ctx)
	if err != nil {
		return err
	}
	defer release()
	return r.stopLocked(ctx)
}

func (r *Runner) stopLocked(ctx context.Context) error {
	if !r.Online() {
		return errors.New("server is not running")
	}
	if err := r.request("control", "stop", "", time.Duration(r.app.Cfg.GracefulStopSeconds+20)*time.Second); err != nil && r.Online() {
		if !systemd.Available() {
			return err
		}
		unit := r.unit()
		if err := systemd.CheckHome(unit, r.app.Home); err != nil {
			return err
		}
		if err := systemd.Stop(unit); err != nil {
			return err
		}
	}
	// Wait for exit.
	timeout := time.Duration(r.app.Cfg.GracefulStopSeconds+30) * time.Second
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if st, _ := r.State(); st == "stopped" || st == "crashed" {
			if inst, err := r.server(); err == nil {
				r.app.Instances.TouchStopped(inst.ID)
				r.app.recordEvent(inst.ID, CatLifecycle, "stopped", SevInfo, "Server stopped", nil)
			}
			// Also stop the unit so systemd does not restart the supervisor.
			if unit := r.unit(); systemd.Available() && systemd.CheckHome(unit, r.app.Home) == nil {
				_ = systemd.Stop(unit)
			}
			r.app.broadcastStatus(r.id)
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return errors.New("graceful stop timed out; use Force Stop if required")
}

// Restart gracefully replaces the running game process using the saved settings.
func (r *Runner) Restart(ctx context.Context) error {
	return r.restart(ctx, true)
}

func (r *Runner) restart(ctx context.Context, allowStart bool) error {
	release, err := r.acquireWait(ctx)
	if err != nil {
		return err
	}
	defer release()

	state, current := r.State()
	if !runtimeOnline(state) {
		if !allowStart {
			return scheduler.ErrServerOffline
		}
		return r.startNoLock(ctx)
	}
	if state != "running" && state != "starting" {
		return errors.New("wait until the server is running before restarting it")
	}
	inst, err := r.server()
	if err != nil {
		return err
	}
	if err := r.validateStartable(ctx, inst, current); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Admission is checked before stopping, and only when the memory
	// estimate or host size changed since this server started.
	// Declining the confirmation leaves it running.
	admissionRelease, commitAdmission, err := r.app.checkRestartAdmission(inst, admissionConfirmed(ctx), 0)
	if err != nil {
		return err
	}
	defer admissionRelease()
	// A supervisor launched before configuration reload support still has
	// its original command line. Replace that supervisor on this restart.
	// Admission was already decided above, so the fresh start must not
	// prompt again after the stop.
	if !current.ReloadsLaunch {
		if err := r.stopLocked(ctx); err != nil {
			return err
		}
		// startInstanceLocked records the baseline itself, after
		// the start succeeds; commitAdmission would overwrite it
		// with the older check-time decision.
		return r.startInstanceLocked(WithAdmissionConfirmed(ctx), inst)
	}
	if err := r.request("control", "restart", "", time.Duration(r.app.Cfg.GracefulStopSeconds+20)*time.Second); err != nil {
		return err
	}
	r.app.broadcastStatus(r.id)
	if err := r.waitForStart(ctx, current.StartedAt); err != nil {
		return err
	}
	commitAdmission()
	return nil
}

func (r *Runner) startNoLock(ctx context.Context) error {
	inst, err := r.server()
	if err != nil {
		return err
	}
	return r.startInstanceLocked(ctx, inst)
}

func (r *Runner) startInstanceLocked(ctx context.Context, inst *instance.Instance) error {
	release, err := operations.StartLease(r.app.Home)
	if err != nil {
		return err
	}
	defer release()
	admissionRelease, decision, err := r.app.reserveAdmission(inst, admissionConfirmed(ctx), 0)
	if err != nil {
		return err
	}
	defer admissionRelease()
	if decision.OverWarn {
		r.app.recordEvent(inst.ID, CatLifecycle, "admission_warning", SevWarning,
			fmt.Sprintf("Estimated memory %s of %s host RAM (%d%%, %s)",
				fmtBytes(decision.TotalBytes), fmtBytes(decision.HostBytes),
				decision.Percent, decision.Source), nil)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := r.validateStartable(ctx, inst, nil); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	previousStart := ""
	if state, _ := supervisor.LoadServerState(r.app.Home, r.id); state != nil {
		previousStart = state.StartedAt
	}
	if systemd.Available() {
		unit := systemd.ServerUnit(r.id)
		if err := systemd.CheckHome(unit, r.app.Home); err != nil {
			return err
		}
		if err := systemd.Start(unit); err != nil {
			return err
		}
	} else if err := r.spawnDetachedSupervisor(); err != nil {
		return err
	}
	r.app.Instances.TouchStarted(inst.ID)
	r.resetPhases()
	r.app.recordEvent(inst.ID, CatLifecycle, "starting", SevInfo,
		"Starting "+inst.DisplayName, nil)
	r.app.broadcastStatus(r.id)
	if err := r.waitForStart(ctx, previousStart); err != nil {
		return err
	}
	// Only a start that actually came up earns the baseline; a
	// failed start must face admission again on retry.
	r.app.recordAdmissionBaseline(inst, decision)
	return nil
}

func (r *Runner) waitForStart(ctx context.Context, previousStart string) error {
	deadline := time.NewTimer(20 * time.Second)
	defer deadline.Stop()
	poll := time.NewTicker(200 * time.Millisecond)
	defer poll.Stop()
	var pendingSince time.Time
	for {
		st, ps := r.State()
		if ps != nil && ps.StartedAt != previousStart {
			if st == string(supervisor.StateCrashed) || (st == string(supervisor.StateStopped) && ps.LastClass == supervisor.ClassLaunchFailed) ||
				(st == string(supervisor.StateRestarting) && ps.ScriptPID == 0) {
				return errors.New("server failed to start; review its console")
			}
			if ps.ScriptPID > 0 && r.Online() &&
				(ps.LimitsStatus == nil || ps.LimitsStatus.State != "pending") {
				// A running game is a successful start even if the
				// limits status is failed; that state stays visible
				// in Configuration and the console instead of making
				// Start report failure for a live server.
				return nil
			}
			if ps.LimitsStatus != nil && ps.LimitsStatus.State == "failed" && !r.Online() {
				return errors.New("systemd-run could not create the limits scope; review its console")
			}
			if ps.ScriptPID > 0 && r.Online() && ps.LimitsStatus != nil &&
				ps.LimitsStatus.State == "pending" {
				if pendingSince.IsZero() {
					pendingSince = time.Now()
				} else if time.Since(pendingSince) > 6*time.Second {
					// Scope confirmation is slow but the game is up;
					// do not fail Start for a running server. The
					// pending status resolves via periodic sampling.
					return nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return errors.New("supervisor did not report startup within 20s; check logs")
		case <-poll.C:
		}
	}
}

// ForceStop kills the process group after confirmation upstream.
func (r *Runner) ForceStop() error {
	// Force stop bypasses the operation lock on purpose: it must work
	// anytime, even while a backup or lifecycle operation holds the server.
	if _, err := r.server(); err != nil {
		return err
	}

	if !r.Online() {
		return errors.New("server is not running")
	}
	if err := r.request("control", "force-stop", "", 5*time.Second); err != nil && r.Online() {
		if !systemd.Available() {
			return err
		}
		unit := r.unit()
		if err := systemd.CheckHome(unit, r.app.Home); err != nil {
			return err
		}
		if err := systemd.Kill(unit); err != nil {
			return err
		}
	}
	if inst, err := r.server(); err == nil {
		r.app.Instances.TouchStopped(inst.ID)
		r.app.recordEvent(inst.ID, CatLifecycle, "force_stopped", SevWarning,
			"Force stopped; recent world changes may be lost", nil)
	}
	r.app.broadcastStatus(r.id)
	return nil
}

func (r *Runner) pollPlayers() {
	_, before := r.State()
	// Capture the roster sequence before the request: a join
	// or leave recorded while it is in flight makes the reply
	// roster stale, and applying it would mark the joiner
	// offline or resurrect the departed player.
	rosterSeq := r.app.rosterSequence(r.id)
	msg, err := console.Request(r.app.Home, r.id, "player_list", "", "", 5*time.Second)
	if err != nil {
		return
	}
	current, after := r.State()
	if current != "running" || before == nil || after == nil || before.StartedAt != after.StartedAt {
		return
	}
	if _, names, ok := minecraft.ParsePlayerList(msg.Line); ok &&
		r.app.reconcileOnlineIfCurrent(r.id, names, rosterSeq) {
		r.app.broadcastServer(r.id, "players", "list", map[string]any{"players": names})
	}
}

func (r *Runner) SendCommand(raw string) error {
	cmd, err := game.ConsoleCommand(raw)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	release, err := r.acquireWait(ctx)
	if err != nil {
		return err
	}
	defer release()
	return r.request("command", cmd, "", 5*time.Second)
}

func (r *Runner) request(kind, cmd, match string, timeout time.Duration) error {
	_, err := console.Request(r.app.Home, r.id, kind, cmd, match, timeout)
	return err
}

// requestMessage is request for kinds that return console lines
// (Bedrock save hold/query/resume capture).
func (r *Runner) requestMessage(kind, cmd, match string, timeout time.Duration) (*console.Message, error) {
	return console.Request(r.app.Home, r.id, kind, cmd, match, timeout)
}

// attachConsole maintains a persistent console client that fans supervisor
// output into the websocket hub and log parser.
func (r *Runner) attachConsole() {
	r.mu.Lock()
	if r.console != nil || r.attaching {
		r.mu.Unlock()
		return
	}
	r.attaching = true
	r.mu.Unlock()
	defer func() { r.mu.Lock(); r.attaching = false; r.mu.Unlock() }()

	for attempt := 0; attempt < 4; attempt++ {
		c, err := console.Dial(r.app.Home, r.id)
		if err != nil {
			time.Sleep(500 * time.Millisecond)
			continue
		}
		r.mu.Lock()
		r.console = c
		r.mu.Unlock()

		go func() {
			defer func() {
				r.mu.Lock()
				r.console = nil
				r.mu.Unlock()
				c.Close()
				r.app.broadcastStatus(r.id)
			}()
			var replay []string
			for {
				m, err := c.Read()
				if err != nil {
					return
				}
				switch m.Type {
				case "history":
					replay = append(replay, m.Lines...)
					if !m.MoreHistory {
						r.recoverConsoleHistory(replay)
						replay = nil
					}
				case "line":
					r.handleConsoleLine(m.Line, true)
				case "status":
					r.app.broadcastStatus(r.id)
				}
			}
		}()
		return
	}
}

// recoverConsoleHistory updates presence for joins and departures received
// before the panel attached. Replayed events must not notify bots or count
// a second join on reconnect.
func (r *Runner) recoverConsoleHistory(lines []string) {
	for _, line := range lines {
		r.handleConsoleLine(line, false)
	}
	inst, err := r.server()
	if err != nil {
		return
	}
	state, ps := r.State()
	if state != "running" || ps == nil {
		return
	}
	switch inst.ServerType {
	case game.Hytale:
		if r.app.checkStorage(inst) == nil {
			r.recoverHytaleSessions(inst.AbsoluteDir(r.app.Home))
			r.publishHytaleAuth(r.hytaleAuthForRun(ps))
		}
	case game.VanillaJava, game.PaperJava, game.ModdedJava, game.Terraria:
		profile, _ := game.Lookup(inst.ServerType)
		r.recoverPlayerPresence(profile, lines)
	}
}

func (r *Runner) recoverPlayerPresence(profile game.Profile, lines []string) {
	known := map[string]bool{}
	complete := false
	for _, line := range lines {
		if profile.Ready(line) {
			clear(known)
			complete = true
			continue
		}
		if profile.ID == game.Terraria {
			if name, joined := game.TerrariaPlayerEvent(line); name != "" {
				known[name] = joined
			}
			continue
		}
		event := minecraft.ParseLogLine(line)
		if event == nil {
			continue
		}
		switch event.Kind {
		case "joined", "left":
			known[event.Player] = event.Kind == "joined"
		case "list":
			clear(known)
			complete = true
			for _, name := range event.Online {
				known[name] = true
			}
		}
	}
	if complete {
		online := make([]string, 0, len(known))
		for name, joined := range known {
			if joined {
				online = append(online, name)
			}
		}
		r.app.reconcileOnline(r.id, online)
	} else {
		// The buffer can roll over while the panel is away. Preserve members
		// whose latest event was outside it.
		for name, joined := range known {
			if joined {
				r.app.recordPlayerJoinIfNew(r.id, name)
			} else {
				var online bool
				if r.app.DB.QueryRow("SELECT is_online FROM players WHERE instance_id=? AND username=?", r.id, name).Scan(&online) == nil && online {
					r.app.recordPlayerLeave(r.id, name)
				}
			}
		}
	}
	if complete || len(known) > 0 {
		r.app.broadcastServer(r.id, "players", "refresh", nil)
		r.app.broadcastServer(r.id, "overview", "players", nil)
	}
}

// ---------------------------------------------------------------------------
// Scheduler executor
// ---------------------------------------------------------------------------

// executor adapts the runner + backup manager to scheduler.Executor.
type executor struct{ app *App }

func (e *executor) ServerOnline(id int64) bool {
	st, _ := e.app.RunnerFor(id).State()
	return st == "running"
}

func (e *executor) StartServer(ctx context.Context, id int64) error {
	return e.app.RunnerFor(id).Start(ctx)
}
func (e *executor) StopServer(ctx context.Context, id int64) error {
	return e.app.RunnerFor(id).Stop(ctx)
}
func (e *executor) RestartServer(ctx context.Context, id int64) error {
	return e.app.RunnerFor(id).restart(ctx, false)
}
func (e *executor) SendCommand(id int64, cmd string) error {
	return e.app.RunnerFor(id).SendCommand(cmd)
}
func (e *executor) Broadcast(id int64, msg string) error {
	return e.SendCommand(id, "say "+msg)
}
func (e *executor) SaveAll(id int64) error {
	p, err := e.app.RunnerFor(id).profile()
	if err != nil {
		return err
	}
	if p.Save == "" {
		return errors.New("manual save is unavailable for this game")
	}
	if p.ID == game.Hytale {
		return e.app.RunnerFor(id).request("command", p.Save, "Finished saving all worlds", 47*time.Second)
	}
	return e.SendCommand(id, p.Save)
}
func (e *executor) CreateBackup(ctx context.Context, id int64, backupType string) error {
	inst, err := e.app.Instances.ByID(id)
	if err != nil {
		return err
	}
	mode := "offline"
	if e.ServerOnline(id) {
		mode = "online"
	}
	_, err = e.app.runBackup(ctx, inst, backup.Type(backupType), mode, "scheduled", 0)
	return err
}

func (e *executor) OperationInProgress(id int64) bool {
	release, err := operations.ServerLock(e.app.Home, id)
	if err != nil {
		return true
	}
	release()
	var found int
	err = e.app.DB.QueryRow(`SELECT 1 FROM operations WHERE instance_id=? AND finished_at IS NULL AND stage<>? LIMIT 1`, id, updateReviewStage).Scan(&found)
	return err == nil || !errors.Is(err, sql.ErrNoRows)
}

func (r *Runner) profile() (game.Profile, error) {
	inst, err := r.server()
	if err != nil {
		return game.Profile{}, err
	}
	return game.Lookup(inst.ServerType)
}

// handleConsoleLine parses a console line for player events and fans it out.
func (a *App) handleConsoleLine(line string, live bool) {
	a.RunnerFor(a.activeInstanceIDQuiet()).handleConsoleLine(line, live)
}

func (r *Runner) handleConsoleLine(line string, live bool) {
	a := r.app
	p, err := r.profile()
	if err != nil {
		return
	}
	if !p.MinecraftJava {
		if p.ID == game.Terraria && live {
			if name, joined := game.TerrariaPlayerEvent(line); name != "" {
				var online bool
				err := a.DB.QueryRow("SELECT is_online FROM players WHERE instance_id=? AND username=?", r.id, name).Scan(&online)
				if (err == nil || errors.Is(err, sql.ErrNoRows)) && online != joined {
					if joined {
						a.recordPlayerJoin(r.id, name)
						a.notifyBotEvent(bot.EventPlayerJoined, r.id, name)
						a.broadcastServer(r.id, "players", "joined", map[string]any{"username": name})
					} else {
						a.recordPlayerLeave(r.id, name)
						a.notifyBotEvent(bot.EventPlayerLeft, r.id, name)
						a.broadcastServer(r.id, "players", "left", map[string]any{"username": name})
					}
				}
			}
			if p.Ready(line) {
				a.reconcileOnline(r.id, nil)
			}
		}
		if p.ID == game.Bedrock && live {
			if name, joined, ok := minecraft.BedrockPlayerEvent(line); ok {
				var online bool
				err := a.DB.QueryRow("SELECT is_online FROM players WHERE instance_id=? AND username=?", r.id, name).Scan(&online)
				known := err == nil || errors.Is(err, sql.ErrNoRows)
				if joined {
					// Always record: recordPlayerJoin bumps the
					// roster sequence and invalidates any claimed
					// idle stop queued for the server lock.
					a.recordPlayerJoin(r.id, name)
					if known && !online {
						a.notifyBotEvent(bot.EventPlayerJoined, r.id, name)
						a.broadcastServer(r.id, "players", "joined", map[string]any{"username": name})
					}
				} else {
					a.recordPlayerLeave(r.id, name)
					if known && online {
						a.notifyBotEvent(bot.EventPlayerLeft, r.id, name)
						a.broadcastServer(r.id, "players", "left", map[string]any{"username": name})
					}
				}
			}
		}
		// A running supervisor may predate secret redaction.
		line = p.RedactConsoleLine(line)
		if p.ID == game.Hytale {
			r.handleHytalePlayerLine(line, live)
			r.observeHytaleAuth(line, live)
			r.observeHytaleUpdate(line, live)
		}
		if live {
			topic := "console"
			if p.OperatorConsoleLine(line) {
				topic = "console_auth"
			}
			a.broadcastServer(r.id, topic, "line", map[string]any{"line": line, "at": time.Now().UTC().Format(time.RFC3339)})
			if p.Ready(line) {
				a.markBotReady(r.id)
				a.recordEvent(r.id, CatLifecycle, "ready", SevInfo, "Server is ready and accepting players", nil)
			}
		}
		return
	}
	// Analyze replay as well as live output: a panel reconnect can otherwise
	// miss the failure. Durable per-run deduplication prevents repeated alerts.
	if d := minecraft.DiagnoseLogLine(line); d != nil {
		r.noteDiagnostic(line, d)
	}
	if live {
		line = security.RedactText(line)
		a.broadcastServer(r.id, "console", "line", map[string]any{
			"line": line,
			"at":   time.Now().UTC().Format(time.RFC3339),
		})
	}
	// Classify startup progress and common failures into timeline events, so
	// the interface can say what is happening instead of leaving the operator
	// to read raw console output and guess.
	if live {
		if event, msg, ok := startupPhase(line); ok {
			r.notePhase(event, msg)
		}
	}

	if !live {
		return
	}
	ev := minecraft.ParseLogLine(line)
	if ev == nil {
		return
	}
	instID := r.id
	switch ev.Kind {
	case "joined":
		a.recordPlayerJoin(instID, ev.Player)
		a.notifyBotEvent(bot.EventPlayerJoined, instID, ev.Player)
		a.broadcastServer(r.id, "players", "joined", map[string]any{"username": ev.Player})
	case "left":
		a.recordPlayerLeave(instID, ev.Player)
		a.notifyBotEvent(bot.EventPlayerLeft, instID, ev.Player)
		a.broadcastServer(r.id, "players", "left", map[string]any{"username": ev.Player})
	case "list":
		a.reconcileOnline(instID, ev.Online)
		a.broadcastServer(r.id, "players", "list", map[string]any{"players": ev.Online})
	case "done":
		a.markBotReady(instID)
		a.recordEvent(instID, CatLifecycle, "ready", SevInfo,
			"Server is ready and accepting players", nil)
		a.broadcastServer(r.id, "overview", "started", nil)
	}
}

func (a *App) activeInstanceIDQuiet() int64 {
	id, err := a.Instances.ActiveID()
	if err != nil {
		return 0
	}
	return id
}

// ---------------------------------------------------------------------------

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func trimSpace(s string) string {
	i, j := 0, len(s)
	for i < j && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r') {
		i++
	}
	for j > i && (s[j-1] == ' ' || s[j-1] == '\t' || s[j-1] == '\r') {
		j--
	}
	return s[i:j]
}

func (r *Runner) resumeSaving() {
	marker := config.ServerRuntimePath(r.app.Home, r.id, ".resume-save")
	if _, err := os.Stat(marker); err != nil {
		return
	}
	release, err := r.acquire()
	if err != nil {
		return
	}
	defer release()
	cmd, err := os.ReadFile(marker)
	if err != nil {
		return
	}
	if string(cmd) != "save-on" && string(cmd) != "save resume" {
		return
	}
	if err := r.request("command", string(cmd), "", 5*time.Second); err == nil {
		_ = os.Remove(marker)
	}
}

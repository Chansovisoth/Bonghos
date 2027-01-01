// Package supervisor owns the Minecraft child process: pseudo-terminal,
// console stream, process group, runtime state and restart policy. It runs
// inside bonghos-minecraft.service; tmux is never part of this lifecycle.
package supervisor

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/limits"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
)

// State is the supervisor's view of the Minecraft lifecycle.
type State string

const (
	StateStopped    State = "stopped"
	StateStarting   State = "starting"
	StateRunning    State = "running"
	StateStopping   State = "stopping"
	StateRestarting State = "restarting"
	StateCrashed    State = "crashed"
)

// Classification of a terminated session.
const (
	ClassCleanStop        = "clean_stop"
	ClassHostShutdown     = "host_shutdown"
	ClassLaunchFailed     = "launch_failed"
	ClassRequestedRestart = "requested_restart"
	ClassHytaleUpdate     = "hytale_update"
	ClassCrash            = "crash"
	ClassLimitKill        = "limit_kill"
	ClassUnclean          = "unclean"
)

// Config for one supervised run.
type Config struct {
	Home                string
	InstanceID          int64
	RuntimeID           int64
	Launch              game.Launch
	Profile             game.Profile
	PrepareLaunch       func(context.Context) (game.Launch, func(), error)
	ServerDir           string // absolute
	RestartPolicy       string // never | on-failure | always
	RestartDelaySeconds int
	GracefulStopSeconds int
	MaxCrashLoop        int // crashes within window triggering loop protection
	Limits              limits.Settings
	HostSwapDefaultMB   int64
}

// PersistedState is written atomically to system/runtime/supervisor-state.json.
type PersistedState struct {
	InstanceID      int64           `json:"instance_id"`
	SupervisorPID   int             `json:"supervisor_pid,omitempty"`
	Endpoints       []game.Endpoint `json:"endpoints,omitempty"`
	ProcessIdentity string          `json:"process_identity,omitempty"`
	State           State           `json:"state"`
	ScriptPID       int             `json:"script_pid"`
	JavaPID         int             `json:"java_pid"`
	ScriptIdentity  string          `json:"script_identity,omitempty"`
	JavaIdentity    string          `json:"java_identity,omitempty"`
	PGID            int             `json:"pgid"`
	StartedAt       string          `json:"started_at"`
	LastExitCode    int             `json:"last_exit_code"`
	LastSignal      string          `json:"last_signal"`
	LastClass       string          `json:"last_classification"`
	HytaleBackups   bool            `json:"hytale_backups,omitempty"`
	HytaleUpdates   bool            `json:"hytale_updates,omitempty"`
	ReloadsLaunch   bool            `json:"reloads_launch,omitempty"`
	RestartCount    int             `json:"restart_count"`
	LimitsStatus    *limits.Status  `json:"limits_status,omitempty"`
	UpdatedAt       string          `json:"updated_at"`
}

// Supervisor manages one Minecraft process at a time.
type Supervisor struct {
	cfg Config

	mu           sync.Mutex
	persistMu    sync.Mutex
	readerDone   chan struct{}
	state        State
	ready        bool
	cmd          *exec.Cmd
	tty          *os.File
	closeJob     func()
	configPath   string
	scriptPID    int
	pgid         int
	startedAt    time.Time
	endpoints    []game.Endpoint
	lastExitCode int
	lastSignal   string
	lastClass    string
	restartCount int
	stopIntent   string // requested exit classification, overriding crash recovery
	stopCh       chan struct{}
	stopOnce     sync.Once
	identity     string

	crashTimes    []time.Time
	limitsStatus  limits.Status
	limitsUnit    string
	targetAlerted bool

	// console fan-out
	subMu       sync.Mutex
	subs        map[chan string]bool
	history     []string // bounded recent console history
	historySize int      // approximate bytes held in history

	// Commands Bonghos issues for its own bookkeeping (player polling) are
	// hidden from the user-facing console: their echo and reply are still
	// parsed and logged, but repeating "There are 0 of a max of 10 players
	// online" every twelve seconds buries whatever the operator was reading.
	suppressMu    sync.Mutex
	suppressUntil time.Time
	listReply     chan string
	listMu        sync.Mutex
	commandMu     sync.Mutex
	suppressEcho  string

	onLine  func(line string) // log-parser hook
	onState func(s State, ps PersistedState)
}

const (
	historyLines = 500
	// historyBytes bounds the replay buffer in bytes as well as lines. The
	// console protocol caps a frame at 64 KiB, and 500 lines of modded boot
	// output comfortably exceeds that: the frame was rejected and connecting
	// clients silently received no backlog at all. Staying under the frame
	// limit keeps replay working; clients wanting more read the log file.
	historyBytes = 48 * 1024
)

func New(cfg Config) *Supervisor {
	if cfg.GracefulStopSeconds <= 0 {
		cfg.GracefulStopSeconds = 120
	}
	if cfg.RestartDelaySeconds <= 0 {
		cfg.RestartDelaySeconds = 10
	}
	if cfg.MaxCrashLoop <= 0 {
		cfg.MaxCrashLoop = 5
	}
	if cfg.Profile.ID == "" {
		cfg.Profile, _ = game.Lookup(game.ModdedJava)
	}
	return &Supervisor{cfg: cfg, state: StateStopped, stopCh: make(chan struct{}), identity: processIdentity(os.Getpid()), subs: map[chan string]bool{}}
}

func (s *Supervisor) OnLine(fn func(string))                 { s.onLine = fn }
func (s *Supervisor) OnState(fn func(State, PersistedState)) { s.onState = fn }
func (s *Supervisor) State() State                           { s.mu.Lock(); defer s.mu.Unlock(); return s.state }
func (s *Supervisor) Snapshot() PersistedState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

func (s *Supervisor) snapshotLocked() PersistedState {
	ps := PersistedState{
		InstanceID: s.cfg.InstanceID, State: s.state,
		SupervisorPID: os.Getpid(), ProcessIdentity: s.identity, Endpoints: s.endpoints,
		ScriptPID: s.scriptPID, JavaPID: s.findJavaPID(), PGID: s.pgid,
		LastExitCode: s.lastExitCode, LastSignal: s.lastSignal,
		LastClass: s.lastClass, RestartCount: s.restartCount,
		HytaleBackups: s.cfg.Profile.ID == game.Hytale && s.cfg.PrepareLaunch != nil,
		HytaleUpdates: s.cfg.Profile.ID == game.Hytale,
		ReloadsLaunch: s.cfg.PrepareLaunch != nil,
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	if s.limitsStatus.State != "" {
		st := s.limitsStatus
		ps.LimitsStatus = &st
	}
	ps.ScriptIdentity = processIdentity(ps.ScriptPID)
	ps.JavaIdentity = processIdentity(ps.JavaPID)
	if !s.startedAt.IsZero() {
		ps.StartedAt = s.startedAt.UTC().Format(time.RFC3339Nano)
	}
	return ps
}

func (s *Supervisor) persist() {
	s.persistMu.Lock()
	defer s.persistMu.Unlock()
	ps := s.Snapshot()
	data, _ := json.MarshalIndent(ps, "", "  ")
	config.AtomicWrite(config.SupervisorState(s.cfg.Home, s.cfg.RuntimeID), data, 0o600)
	if s.onState != nil {
		s.onState(ps.State, ps)
	}
}

// Run is the supervisor main loop: start the script, supervise, and apply the
// restart policy until ctx is cancelled (systemd stop) or a terminal state.
func (s *Supervisor) Run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-s.stopCh:
			return nil
		default:
		}
		launchErr := s.startOnce(ctx)
		if launchErr != nil {
			s.broadcast(fmt.Sprintf("[bonghos] start failed: %v", launchErr))
		}
		exitCode, signal := s.wait(ctx)
		s.mu.Lock()
		limitsFailed := s.limitsUnit != "" && s.limitsStatus.State == "failed" && exitCode != 0
		s.mu.Unlock()
		if limitsFailed {
			s.broadcast("[bonghos] systemd-run could not create the limits scope, so the server exited without limits applied. The systemd-run error is in the console output above.")
		}
		s.mu.Lock()
		s.lastExitCode = exitCode
		s.lastSignal = signal
		intent := s.stopIntent
		s.stopIntent = ""
		requestedRestart := intent == ClassRequestedRestart
		updateRestart := s.cfg.Profile.ID == game.Hytale && exitCode == game.HytaleUpdateExitCode && s.ready && intent == "" && ctx.Err() == nil
		policy := s.cfg.RestartPolicy
		switch {
		case intent == ClassHostShutdown:
			s.lastClass = ClassHostShutdown
			s.state = StateStopped
		case intent == ClassCleanStop || ctx.Err() != nil:
			s.lastClass = ClassCleanStop
			s.state = StateStopped
		case requestedRestart:
			s.lastClass = ClassRequestedRestart
			s.state = StateRestarting
		case launchErr != nil:
			// No game process started. Retrying a blocked port can start
			// this server much later when the other server is stopped.
			s.lastClass = ClassLaunchFailed
			s.state = StateStopped
		case updateRestart:
			s.lastClass = ClassHytaleUpdate
			s.state = StateRestarting
		case exitCode == 0 && s.ready:
			s.lastClass = ClassCleanStop
			s.state = StateStopped
		case intent == "" && s.limitKilledLocked(signal):
			// A hard RAM cap kill is not a crash loop: never auto-restart
			// into the same cap (no restart storm). The operator raises
			// the cap or lowers the heap, then starts manually.
			s.lastClass = ClassLimitKill
			s.state = StateCrashed
		default:
			s.lastClass = ClassCrash
			s.crashTimes = append(s.recentCrashes(10*time.Minute), time.Now())
			s.state = StateCrashed
			if s.ready && policy != "never" && len(s.crashTimes) < s.cfg.MaxCrashLoop {
				s.state = StateRestarting
			}
		}
		state := s.state
		delay := time.Duration(s.cfg.RestartDelaySeconds) * time.Second
		if state == StateRestarting && !requestedRestart && !updateRestart {
			s.restartCount++
			for i := 1; i < len(s.crashTimes) && i < 5; i++ {
				delay *= 2
			}
		}
		if requestedRestart || updateRestart {
			s.restartCount++
			delay = time.Second
		}
		crashLoop := state == StateCrashed && policy != "never" && len(s.crashTimes) >= s.cfg.MaxCrashLoop
		s.mu.Unlock()
		s.persist()
		if crashLoop {
			s.broadcast("[bonghos] crash-loop protection engaged; automatic restarts paused")
		}
		if state != StateRestarting {
			return nil
		}
		s.broadcast(fmt.Sprintf("[bonghos] restarting in %s", delay))
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-s.stopCh:
			timer.Stop()
			s.mu.Lock()
			s.state = StateStopped
			s.lastClass = ClassCleanStop
			s.mu.Unlock()
			s.persist()
			return nil
		case <-timer.C:
		}
	}
}

func (s *Supervisor) recentCrashes(window time.Duration) []time.Time {
	cutoff := time.Now().Add(-window)
	var out []time.Time
	for _, t := range s.crashTimes {
		if t.After(cutoff) {
			out = append(out, t)
		}
	}
	return out
}

// startOnce launches the startup script on a PTY in its own process group.
func (s *Supervisor) startOnce(ctx context.Context) error {
	s.mu.Lock()
	if s.state == StateRunning || s.state == StateStarting {
		s.mu.Unlock()
		return errors.New("already running")
	}
	s.state = StateStarting
	s.ready = false
	updatingHytale := s.lastClass == ClassHytaleUpdate
	s.startedAt = time.Now()
	s.mu.Unlock()
	// Reconnects replay only this attempt. Retaining an earlier crashed run's
	// output here would attribute its failures to the new run's diagnostics.
	// Earlier findings remain in the control plane's durable event timeline.
	s.subMu.Lock()
	s.history = nil
	s.historySize = 0
	s.subMu.Unlock()

	launch := s.cfg.Launch
	if s.cfg.PrepareLaunch != nil {
		var release func()
		var err error
		launch, release, err = s.cfg.PrepareLaunch(ctx)
		if err != nil {
			return err
		}
		defer release()
	}
	select {
	case <-s.stopCh:
		return errors.New("launch cancelled")
	default:
	}
	if s.cfg.Profile.ID == game.Hytale {
		if updatingHytale {
			s.broadcast("[bonghos] Installing staged Hytale update")
		}
		applied, err := game.ApplyHytaleUpdate(s.cfg.ServerDir, updatingHytale)
		if err != nil {
			return fmt.Errorf("installing staged Hytale update: %w", err)
		}
		if applied {
			s.broadcast("[bonghos] Hytale update installed")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.stopCh:
			return errors.New("launch cancelled")
		default:
		}
	}
	args := launch.Args
	if len(args) == 0 {
		return errors.New("server launch configuration is missing")
	}
	// Lax limits: on Linux the game runs in its own systemd scope so a
	// MemoryMax kill can never take the supervisor with it; on Windows
	// the Job Object already contains only the game. Unsupported
	// platforms launch unlimited and say so (labelled, never silent).
	wrapped, unit, limStatus, wrapperEnv, argOffset := wrapLaunch(args, launch.Env, s)
	args = wrapped
	s.mu.Lock()
	s.limitsUnit = unit
	s.limitsStatus = limStatus
	s.targetAlerted = false
	s.mu.Unlock()
	if limStatus.State == "ignored-unsupported" {
		s.broadcast("[bonghos] resource limits are unsupported on this host and were ignored: " + limStatus.Note)
	}
	cmd := exec.Command(args[0], args[1:]...)
	if launch.TerrariaConfig != "" {
		// Inherit a private, unlinked config. Do not leave passwords in runtime
		// files, process arguments or the panel's console history.
		tempDir := ""
		if runtime.GOOS == "windows" {
			tempDir = filepath.Join(s.cfg.Home, "system", "runtime")
		}
		file, err := os.CreateTemp(tempDir, "bonghos-terraria-*")
		if err != nil {
			return err
		}
		defer file.Close()
		if runtime.GOOS != "windows" {
			if err := os.Remove(file.Name()); err != nil {
				return err
			}
		}
		if _, err := file.WriteString(launch.TerrariaConfig); err != nil {
			return err
		}
		if _, err := file.Seek(0, 0); err != nil {
			return err
		}
		if runtime.GOOS == "windows" {
			cmd.Args[2+argOffset] = file.Name()
			s.configPath = file.Name()
		} else {
			cmd.ExtraFiles = []*os.File{file}
			cmd.Args[2+argOffset] = "/proc/self/fd/3"
		}
	}
	cmd.Dir = launch.Dir
	if cmd.Dir == "" {
		cmd.Dir = s.cfg.ServerDir
	}
	if wrapperEnv != nil {
		cmd.Env = wrapperEnv
	} else {
		cmd.Env = launch.Environment()
	}
	host.Detach(cmd)
	cleanup, err := prepareJob(cmd, s)
	if err != nil {
		return err
	}

	tty, output, err := startConsole(cmd, runtime.GOOS == "windows" || s.cfg.Profile.ID == game.Terraria)
	if err != nil {
		cleanup()
		if unit != "" {
			s.mu.Lock()
			s.limitsStatus.State = "failed"
			s.limitsStatus.Note = "systemd-run could not start: " + err.Error()
			s.mu.Unlock()
			s.broadcast("[bonghos] systemd-run could not create the limits scope: " + err.Error())
		}
		return fmt.Errorf("starting server console: %w", err)
	}
	s.mu.Lock()
	s.cmd = cmd
	s.closeJob = cleanup
	s.endpoints = launch.Endpoints
	s.tty = tty
	done := make(chan struct{})
	s.readerDone = done
	s.scriptPID = cmd.Process.Pid
	s.pgid, _ = group(cmd.Process.Pid)
	s.state = StateStarting
	s.mu.Unlock()
	s.persist()
	go s.sampleLimits(done)

	go func() {
		defer close(done)
		if output != tty {
			defer output.Close()
		}
		s.readConsole(output)
	}()
	if limStatus.State == "pending" {
		s.confirmLimitsScope(cmd.Process.Pid)
	}
	select {
	case <-s.stopCh:
		_ = s.Stop(true)
	default:
	}
	return nil
}

// confirmLimitsScope waits briefly for the limits scope or job to exist
// before reporting limits as applied. A wrapper that exits first leaves
// the status failed; its own error output is already in the console.
func (s *Supervisor) confirmLimitsScope(pid int) {
	deadline := time.Now().Add(3 * time.Second)
	for {
		if st, ok := readLimitsStatus(s); ok {
			s.mu.Lock()
			st.Note = "game runs in its own systemd scope; supervisor is outside the game cgroup"
			if s.limitsStatus.Platform == "windows-job" {
				st.Note = s.limitsStatus.Note
			}
			s.limitsStatus = st
			s.mu.Unlock()
			s.persist()
			return
		}
		if processIdentity(pid) == "" {
			// The wrapper exited before the scope could be confirmed:
			// that is a real scope failure, surfaced in Start/Console.
			s.mu.Lock()
			if s.limitsStatus.State == "pending" {
				s.limitsStatus.State = "failed"
				s.limitsStatus.Note = "limits scope was not created; see the console output"
			}
			s.mu.Unlock()
			s.persist()
			return
		}
		if time.Now().After(deadline) {
			// The game is still running; a slow or failing status probe
			// must not turn into a terminal failure. Stay pending: the
			// periodic sample resolves this to applied once the scope
			// is readable.
			s.mu.Lock()
			if s.limitsStatus.State == "pending" {
				s.limitsStatus.Note = "limits scope confirmation is still pending; status updates while the server runs"
			}
			s.mu.Unlock()
			s.persist()
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// Mono's interactive terminal driver waits for cursor responses on a PTY.
// Use plain streams for Terraria so save, playing and exit work unattended.
func startConsole(cmd *exec.Cmd, pipes bool) (*os.File, *os.File, error) {
	if pipes {
		stdin, writer, err := os.Pipe()
		if err != nil {
			return nil, nil, err
		}
		defer stdin.Close()
		reader, stdout, err := os.Pipe()
		if err != nil {
			writer.Close()
			return nil, nil, err
		}
		defer stdout.Close()
		cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stdout
		if err := cmd.Start(); err != nil {
			writer.Close()
			reader.Close()
			return nil, nil, err
		}
		if err := activate(cmd); err != nil {
			cmd.Process.Kill()
			cmd.Wait()
			writer.Close()
			reader.Close()
			return nil, nil, err
		}
		return writer, reader, nil
	}
	return startTerminal(cmd)
}

// maxRawConsoleLine bounds how much of one console line is kept. Output
// beyond it is drained and discarded up to the newline: a bufio.Scanner
// with a size cap instead stops reading entirely on an over-long line,
// nobody drains the pipe/PTY after that, and the game blocks on its next
// write while the panel still reports it running. 64 KiB is far above
// what SanitizeLine keeps (4000 runes), so nothing visible is lost.
const maxRawConsoleLine = 64 * 1024

// readConsoleLine reads one line, keeping at most maxRawConsoleLine bytes
// and discarding the rest of an over-long line so the stream keeps
// draining. A carriage return restarts the kept text, matching what a
// terminal (and SanitizeLine) would show for progress redraws. ok is
// false only when no more data remains.
func readConsoleLine(r *bufio.Reader) (line string, ok bool) {
	var buf []byte
	truncated := false
	for {
		chunk, err := r.ReadSlice('\n')
		if n := len(chunk); n > 0 && chunk[n-1] == '\n' {
			chunk = chunk[:n-1]
			if n := len(chunk); n > 0 && chunk[n-1] == '\r' {
				chunk = chunk[:n-1]
			}
		}
		if i := lastIndexByte(chunk, '\r'); i >= 0 {
			buf = buf[:0]
			truncated = false
			chunk = chunk[i+1:]
		}
		if room := maxRawConsoleLine - len(buf); len(chunk) > room {
			buf = append(buf, chunk[:room]...)
			truncated = true
		} else {
			buf = append(buf, chunk...)
		}
		switch err {
		case nil: // newline consumed
			if truncated {
				buf = append(buf, " …[truncated]"...)
			}
			return string(buf), true
		case bufio.ErrBufferFull:
			continue
		default: // EOF or read error: emit any partial line, then stop
			if len(buf) == 0 && !truncated {
				return "", false
			}
			if truncated {
				buf = append(buf, " …[truncated]"...)
			}
			return string(buf), true
		}
	}
}

func lastIndexByte(b []byte, c byte) int {
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] == c {
			return i
		}
	}
	return -1
}

// readConsole streams server output to subscribers, history and log files.
func (s *Supervisor) readConsole(tty *os.File) {
	logPath := filepath.Join(s.cfg.ServerDir, "logs", "bonghos-console.log")
	os.MkdirAll(filepath.Dir(logPath), 0o750)
	// Console output can echo secrets the game prints; keep the log
	// group-readable at most and tighten a pre-existing wider file.
	logFile, _ := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if logFile != nil {
		if info, err := logFile.Stat(); err == nil && info.Mode().Perm()&0o027 != 0 {
			_ = logFile.Chmod(info.Mode().Perm() &^ 0o027)
		}
	}
	if logFile != nil {
		defer logFile.Close()
	}
	reader := bufio.NewReaderSize(tty, 32*1024)
	var lastProgress time.Time
	for {
		raw, ok := readConsoleLine(reader)
		if !ok {
			return
		}
		// World generation emits tens of thousands of incremental updates.
		if s.cfg.Profile.ID == game.Terraria && game.IsTerrariaProgress(raw) {
			if time.Since(lastProgress) < 250*time.Millisecond {
				continue
			}
			lastProgress = time.Now()
		}
		line := s.cfg.Profile.RedactConsoleLine(SanitizeLine(raw))
		// Operator lines (Hytale device codes) go to live history
		// only, where the panel restricts them to Console Use. The
		// durable log is readable through Files Manage, which does
		// not imply Console Use, so they never enter it.
		if logFile != nil && !s.cfg.Profile.OperatorConsoleLine(line) {
			fmt.Fprintln(logFile, line)
		}
		if line == "" && strings.TrimSpace(raw) != "" {
			continue // the line was entirely control sequences
		}
		// Parsing happens for every line; only the console stream is filtered.
		if s.onLine != nil {
			s.onLine(line)
		}
		if !s.suppressed(line) {
			s.broadcast(line)
		}
		// running detection: "Done (12.3s)!" from the server
		if s.cfg.Profile.Ready(line) {
			s.mu.Lock()
			if s.state == StateStarting {
				s.state = StateRunning
				s.ready = true
			}
			s.mu.Unlock()
			s.persist()
		}
	}
}

func (s *Supervisor) broadcast(line string) {
	s.subMu.Lock()
	s.history = append(s.history, line)
	s.historySize += len(line) + 1
	for len(s.history) > historyLines || (s.historySize > historyBytes && len(s.history) > 1) {
		s.historySize -= len(s.history[0]) + 1
		s.history = s.history[1:]
	}
	for ch := range s.subs {
		select {
		case ch <- line:
		default: // slow client: drop rather than block Minecraft
		}
	}
	s.subMu.Unlock()
}

// Subscribe returns recent history plus a live channel; call the cancel func
// when the client disconnects.
func (s *Supervisor) Subscribe() (history []string, ch chan string, cancel func()) {
	ch = make(chan string, 256)
	s.subMu.Lock()
	history = append([]string(nil), s.history...)
	s.subs[ch] = true
	s.subMu.Unlock()
	return history, ch, func() {
		s.subMu.Lock()
		delete(s.subs, ch)
		s.subMu.Unlock()
	}
}

// SendInternalCommand issues a command Bonghos needs for its own bookkeeping
// and hides its echo and reply from the user-facing console for a short
// window. The output is still written to the log file and still passed to the
// log parser, so player tracking is unaffected.
func (s *Supervisor) SendInternalCommand(cmd string) error {
	if cmd != "list" {
		return s.SendCommand(cmd)
	}
	s.suppressMu.Lock()
	s.suppressUntil = time.Now().Add(5 * time.Second)
	s.suppressEcho = cmd
	s.suppressMu.Unlock()
	return s.SendCommand(cmd)
}

// ListPlayerLine returns a single typed player-list response (Java or
// Bedrock format) while keeping it out
// of the visible history. At most one internal query is pending per game.
func (s *Supervisor) ListPlayerLine() (string, error) {
	if !s.cfg.Profile.MinecraftJava && s.cfg.Profile.ID != game.Bedrock {
		return "", errors.New("player polling is unavailable for this server type")
	}
	s.listMu.Lock()
	defer s.listMu.Unlock()
	reply := make(chan string, 1)
	s.suppressMu.Lock()
	s.listReply = reply
	s.suppressMu.Unlock()
	defer func() {
		s.suppressMu.Lock()
		s.listReply = nil
		s.suppressMu.Unlock()
	}()
	if err := s.SendInternalCommand("list"); err != nil {
		return "", err
	}
	select {
	case line := <-reply:
		return line, nil
	case <-time.After(4 * time.Second):
		return "", errors.New("game did not return a player list")
	}
}

// suppressed reports whether a console line came from an internal command and
// should be kept out of the console stream and history.
func (s *Supervisor) suppressed(line string) bool {
	s.suppressMu.Lock()
	defer s.suppressMu.Unlock()
	if s.suppressUntil.IsZero() || time.Now().After(s.suppressUntil) {
		return false
	}
	trimmed := strings.TrimSpace(line)
	// The terminal echoes the command itself before the server replies.
	if s.suppressEcho != "" && (trimmed == s.suppressEcho || strings.HasSuffix(trimmed, "> "+s.suppressEcho)) {
		return true
	}
	// ParsePlayerList recognises both the Java and Bedrock `list`
	// replies (each requiring its server prefix, so chat cannot forge
	// one). Recognising only Java here meant every Bedrock poll timed
	// out, the player count stayed unknown, and idle auto-stop never
	// fired for Bedrock. Unknown still never counts as zero: no reply
	// is delivered and ListPlayerLine times out as unknown.
	if _, _, ok := minecraft.ParsePlayerList(line); ok {
		if s.listReply != nil {
			s.listReply <- line
		}
		// The reply has arrived; stop suppressing so a command the operator
		// types themselves is never hidden.
		s.suppressUntil = time.Time{}
		return true
	}
	return false
}

func consoleLine(cmd, platform string) string {
	if platform == "windows" {
		return cmd + "\r\n"
	}
	return cmd + "\n"
}

// SendCommand accepts input only during the game's ready phase. A launcher
// can own the same terminal while the server is starting or stopping.
func (s *Supervisor) SendCommand(raw string) error {
	cmd, err := game.ConsoleCommand(raw)
	if err != nil {
		return err
	}
	s.commandMu.Lock()
	defer s.commandMu.Unlock()
	s.mu.Lock()
	state, tty := s.state, s.tty
	s.mu.Unlock()
	if state != StateRunning {
		return errors.New("server is not running; command rejected")
	}
	if tty == nil {
		return errors.New("console not attached")
	}
	_ = tty.SetWriteDeadline(time.Now().Add(2 * time.Second))
	defer tty.SetWriteDeadline(time.Time{})
	// A typed stop is intentional even when the launch wrapper exits with
	// a non-zero status. Record it before wait can classify that exit.
	bare := strings.TrimPrefix(cmd, "/")
	if s.cfg.Profile.ID == game.Terraria {
		// The dedicated server accepts bare verbs, including playing and save.
		if bare == "" || strings.TrimSpace(bare) != bare || strings.HasPrefix(bare, "/") {
			return errors.New("invalid Terraria command")
		}
		cmd = bare
	}
	verb := strings.ToLower(bare)
	if verb == s.cfg.Profile.Stop || (s.cfg.Profile.MinecraftJava && verb == "minecraft:stop") ||
		(s.cfg.Profile.ID == game.Terraria && verb == "exit-nosave") {
		s.mu.Lock()
		if s.tty != tty || s.state != StateRunning {
			s.mu.Unlock()
			return errors.New("server console changed")
		}
		_, err := tty.WriteString(consoleLine(verb, runtime.GOOS))
		if err == nil {
			s.stopIntent = ClassCleanStop
			s.state = StateStopping
			s.stopOnce.Do(func() { close(s.stopCh) })
		}
		s.mu.Unlock()
		if err == nil {
			s.persist()
		}
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tty != tty || s.state != StateRunning {
		return errors.New("server console changed")
	}
	_, err = tty.WriteString(consoleLine(cmd, runtime.GOOS))
	return err
}

// wait blocks until the child exits, returning (exitCode, signalName).
func (s *Supervisor) wait(ctx context.Context) (int, string) {
	s.mu.Lock()
	cmd := s.cmd
	tty := s.tty
	readerDone := s.readerDone
	s.mu.Unlock()
	if cmd == nil {
		return -1, ""
	}
	err := cmd.Wait()
	if s.closeJob != nil {
		s.closeJob()
	}
	if s.configPath != "" {
		os.Remove(s.configPath)
		s.configPath = ""
	}
	s.mu.Lock()
	pgid := s.pgid
	s.cmd = nil
	s.tty = nil
	s.scriptPID = 0
	s.pgid = 0
	s.endpoints = nil
	s.mu.Unlock()

	// Give the reader a short grace period to drain final output, then
	// kill the group before waiting for console EOF in earnest. The
	// wrapper can exit while a same-group child keeps the inherited
	// stdout open; waiting for the reader first then hangs forever with
	// the kill unreachable (all Windows pipe mode, Terraria on Linux).
	// The bounded final wait also covers a child that escaped the
	// group/job yet still holds the pipe: the reader goroutine may
	// outlive this run, but wait must not.
	drained := readerDone == nil
	if !drained {
		select {
		case <-readerDone:
			drained = true
		case <-time.After(750 * time.Millisecond):
		}
	}
	if pgid > 0 {
		_ = signalGroup(pgid, syscall.SIGKILL)
	}
	if tty != nil {
		tty.Close()
	}
	if !drained {
		select {
		case <-readerDone:
		case <-time.After(5 * time.Second):
			s.broadcast("[bonghos] console output did not close after the server exited; continuing")
		}
	}

	if err == nil {
		return 0, ""
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok {
			if ws.Signaled() {
				return 128 + int(ws.Signal()), ws.Signal().String()
			}
			return ws.ExitStatus(), ""
		}
	}
	return -1, ""
}

// Stop leaves the server offline until a new start is requested.
func (s *Supervisor) Stop(graceful bool) error {
	return s.stop(graceful, ClassCleanStop, true)
}

// Shutdown is used when the service manager terminates the supervisor.
// Remember only a game that was running before the termination signal.
func (s *Supervisor) Shutdown() error {
	return s.stop(true, ClassHostShutdown, true)
}

func (s *Supervisor) Drain() error { return s.stop(true, ClassCleanStop, false) }
func (s *Supervisor) stop(graceful bool, reason string, escalate bool) error {
	s.mu.Lock()
	if reason == ClassRequestedRestart && s.state != StateRunning && s.state != StateStarting {
		s.mu.Unlock()
		return errors.New("server is not running")
	}
	if reason != ClassRequestedRestart {
		s.stopOnce.Do(func() { close(s.stopCh) })
	}
	if s.state == StateStopped || s.state == StateCrashed {
		s.mu.Unlock()
		return nil
	}
	if reason == ClassHostShutdown && s.state != StateRunning {
		reason = ClassCleanStop
	}
	s.stopIntent = reason
	s.state = StateStopping
	tty := s.tty
	pgid := s.pgid
	pid := s.scriptPID
	s.mu.Unlock()
	s.persist()

	if graceful && tty != nil {
		s.commandMu.Lock()
		_ = tty.SetWriteDeadline(time.Now().Add(2 * time.Second))
		_, _ = tty.WriteString(consoleLine(s.cfg.Profile.Stop, runtime.GOOS))
		_ = tty.SetWriteDeadline(time.Time{})
		s.commandMu.Unlock()
		deadline := time.Now().Add(time.Duration(s.cfg.GracefulStopSeconds) * time.Second)
		for time.Now().Before(deadline) {
			if !processAlive(pid) {
				return nil
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
	if !escalate {
		return errors.New("server did not finish saving and stopping before the deadline")
	}
	// escalate: TERM then KILL to the process group
	if pgid > 0 {
		signalGroup(pgid, syscall.SIGTERM)
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			if !processAlive(pid) {
				return nil
			}
			time.Sleep(500 * time.Millisecond)
		}
		signalGroup(pgid, syscall.SIGKILL)
	}
	return nil
}

// Restart flags a requested restart then performs a graceful stop; the Run
// loop starts the server again.
func (s *Supervisor) Restart() error {
	return s.stop(true, ClassRequestedRestart, true)
}

// ForceStop kills the process group immediately.
func (s *Supervisor) ForceStop() error {
	s.stopOnce.Do(func() { close(s.stopCh) })
	s.mu.Lock()
	s.stopIntent = ClassCleanStop
	if s.state != StateStopped && s.state != StateCrashed {
		s.state = StateStopping
	}
	pgid := s.pgid
	s.mu.Unlock()
	s.persist()
	if pgid > 0 {
		signalGroup(pgid, syscall.SIGKILL)
	}
	return nil
}

// LoadPersisted reads the last supervisor-state.json (may be stale).
func LoadPersisted(home string) (*PersistedState, error) {
	return loadPersisted(home, 0)
}

// LoadServerState reads scoped state and recognizes legacy state for its owner.
func LoadServerState(home string, id int64) (*PersistedState, error) {
	if id <= 0 {
		return nil, os.ErrNotExist
	}
	ps, err := loadPersisted(home, id)
	if errors.Is(err, os.ErrNotExist) {
		ps, err = LoadPersisted(home)
	}
	if err == nil && ps.InstanceID != id {
		return nil, os.ErrNotExist
	}
	return ps, err
}

func loadPersisted(home string, id int64) (*PersistedState, error) {
	data, err := os.ReadFile(config.SupervisorState(home, id))
	if err != nil {
		return nil, err
	}
	var ps PersistedState
	if err := json.Unmarshal(data, &ps); err != nil {
		return nil, err
	}
	return &ps, nil
}

// StaleCheck classifies persisted state: if the recorded PIDs are dead the
// state is stale; a prior "running" record with dead PIDs marks unclean
// shutdown (used by boot recovery).
func StaleCheck(ps *PersistedState) (stale bool, unclean bool) {
	if ps == nil {
		return true, false
	}
	alive := verifiedProcess(ps.SupervisorPID, ps.ProcessIdentity) ||
		verifiedProcess(ps.ScriptPID, ps.ScriptIdentity) || verifiedProcess(ps.JavaPID, ps.JavaIdentity)
	if ps.ScriptIdentity == "" && ps.JavaIdentity == "" && (ps.SupervisorPID == 0 || ps.ProcessIdentity == "") {
		alive = alive || legacyGroupAlive(ps.ScriptPID, ps.PGID) || legacyGroupAlive(ps.JavaPID, ps.PGID)
	}
	if alive {
		return false, false
	}
	wasRunning := ps.State == StateRunning || ps.State == StateStarting || ps.State == StateStopping || ps.State == StateRestarting
	return true, wasRunning
}

// Orphaned reports a verified child left behind by a terminated supervisor.
func Orphaned(ps *PersistedState) bool {
	return ps != nil && ps.SupervisorPID > 0 && ps.ProcessIdentity != "" &&
		!verifiedProcess(ps.SupervisorPID, ps.ProcessIdentity) &&
		(verifiedProcess(ps.ScriptPID, ps.ScriptIdentity) || verifiedProcess(ps.JavaPID, ps.JavaIdentity))
}

// ProcessIdentity returns the identity token for a live process, or ""
// when it cannot be verified. It lets callers record which exact
// process a persisted state belongs to.
func ProcessIdentity(pid int) string { return processIdentity(pid) }

func verifiedProcess(pid int, identity string) bool {
	return pid > 0 && identity != "" && processIdentity(pid) == identity
}

// limitKilledLocked reports whether this exit looks like the hard RAM
// cap killing the game: a SIGKILL with cgroup oom_kill events observed,
// or peak usage at the cap. Caller holds s.mu.
func (s *Supervisor) limitKilledLocked(signal string) bool {
	cfg := s.cfg.Limits.Normalize()
	if cfg.RAMMode != "hard" {
		return false
	}
	if s.limitsStatus.MemoryOOMKills > 0 {
		return true
	}
	cap := cfg.RAMMB << 20
	peak := s.limitsStatus.MemoryPeakBytes
	if peak == 0 {
		peak = s.limitsStatus.MemoryCurrentBytes
	}
	return signal == "killed" && cap > 0 && peak >= cap*9/10
}

// sampleLimits refreshes observability (usage vs limit, throttling, PSI,
// memory.events) while the game runs and persists it for the panel.
func (s *Supervisor) sampleLimits(done chan struct{}) {
	if !s.cfg.Limits.Active() {
		return
	}
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	first := true
	for {
		if first {
			first = false
		} else {
			select {
			case <-done:
				return
			case <-tick.C:
			}
		}
		st, ok := readLimitsStatus(s)
		if !ok {
			continue
		}
		s.mu.Lock()
		// Keep the highest observed counters: the cgroup vanishes with
		// the scope, and limit-kill classification reads these after exit.
		if s.limitsStatus.MemoryOOMKills > st.MemoryOOMKills {
			st.MemoryOOMKills = s.limitsStatus.MemoryOOMKills
		}
		if s.limitsStatus.MemoryPeakBytes > st.MemoryPeakBytes {
			st.MemoryPeakBytes = s.limitsStatus.MemoryPeakBytes
		}
		cfg := s.cfg.Limits.Normalize()
		st.TargetExceeded = cfg.RAMMode == "target" && st.MemoryCurrentBytes > cfg.RAMMB<<20
		alert := st.TargetExceeded && !s.targetAlerted
		if st.TargetExceeded {
			s.targetAlerted = true
		} else {
			s.targetAlerted = false
		}
		s.limitsStatus = st
		s.mu.Unlock()
		if alert {
			s.broadcast(fmt.Sprintf("[bonghos] memory target exceeded: using %d MiB over the %d MiB target (target is a squeeze/alert, not a hard cap)", st.MemoryCurrentBytes>>20, cfg.RAMMB))
		}
		s.persist()
	}
}

// ApplyLimitsLive applies new limits to the running game where the
// platform allows it and updates the supervisor's saved settings so a
// restart inside this supervisor keeps them.
func (s *Supervisor) ApplyLimitsLive(next limits.Settings) error {
	if err := applyLimitsLive(s, next); err != nil {
		return err
	}
	s.mu.Lock()
	s.cfg.Limits = next
	if next.Active() && (s.limitsStatus.State == "off" || s.limitsStatus.State == "pending") {
		// set-property succeeded against the existing scope or job.
		s.limitsStatus.State = "applied"
	}
	if !next.Active() {
		s.limitsStatus.State = "off"
		s.limitsStatus.Note = "limits disabled; effective values cleared"
	}
	s.mu.Unlock()
	s.persist()
	return nil
}

// LimitsStatus returns the current observability snapshot.
func (s *Supervisor) LimitsStatus() limits.Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.limitsStatus
}

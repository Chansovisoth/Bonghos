// Package app is the Bonghos control plane: HTTP + WebSocket API, embedded
// Web UI, and coordination of imports, lifecycle, schedules, backups and
// monitoring. Each game server runs under its own supervisor process.
package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/auth"
	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/bot"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/database"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/limits"
	"github.com/Chansovisoth/Bonghos/internal/monitoring"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/playit"
	"github.com/Chansovisoth/Bonghos/internal/scheduler"
	"github.com/Chansovisoth/Bonghos/internal/security"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
	"github.com/Chansovisoth/Bonghos/internal/turnstile"
	"github.com/Chansovisoth/Bonghos/internal/websocket"
)

const DevelopmentVersion = "0.1.0-dev"

// Version is stamped at build time via -ldflags.
var Version = DevelopmentVersion

// App is the control plane.
type App struct {
	logFile   *os.File
	Lifecycle chan LifecycleRequest

	Home string
	Cfg  *config.Config
	DB   *sql.DB

	lanListening atomic.Bool

	SecretKey                []byte
	Auth                     *auth.Store
	Instances                *instance.Store
	Operations               *operations.Store
	OpLock                   *operations.Lock
	Backups                  *backup.Manager
	Sched                    *scheduler.Scheduler
	Hub                      *websocket.Hub
	runnersMu                sync.Mutex
	runners                  map[int64]*Runner
	Collector                *monitoring.Collector
	hostPerformanceCollector *monitoring.Collector
	performance              performanceState
	avatars                  avatarCache
	hytaleDownloadCodes      sync.Map
	backupProgress           sync.Map // server ID to the current backup progress
	folderSizes              sync.Map // server ID to folderSizeEntry

	Turnstile               *turnstile.Service
	Bots                    *bot.Store
	BotNotify               *bot.Dispatcher
	Playit                  *playit.Store
	PlayitAPI               *playit.Client
	PlayitStatus            func(context.Context) playit.AgentStatus
	PlayitDaemonAvailable   func() bool
	PlayitServiceReconcile  func(playit.Config) string
	PlayitBootRetryInterval time.Duration

	botLifecycleMu    sync.Mutex
	botLifecycle      map[int64]botServerLifecycle
	playitMu          sync.Mutex
	playitSyncMu      sync.Mutex
	playitSyncRunning bool
	playitSyncPending map[int64]bool
	playitRuntimeMu   sync.Mutex
	playitParent      context.Context
	playitCancel      context.CancelFunc
	playitDone        chan struct{}
	playitRunID       uint64

	admissionMu sync.Mutex
	// playersMu coordinates player join/leave recording with roster
	// reconciliation, so a roster fetched before a join or leave
	// cannot be applied over that record (see
	// reconcileOnlineIfCurrent).
	// idleSettingsMu serializes saving limits settings (including
	// idle claim invalidation) with idle observation application
	// and idle-stop claim/revalidation, so a settings round-trip
	// cannot interleave between a validation reading fresh
	// settings and the state change it guards.
	// Lock order: playersMu before idleSettingsMu before idleMu,
	// never the reverse.
	playersMu      sync.Mutex
	idleSettingsMu sync.Mutex
	idleMu         sync.Mutex
	idleTrackers   map[int64]*limits.IdleTracker
	idleClaims     map[int64][]*idleStopClaim
	rosterSeq      map[int64]uint64
	// idleSettingsSeq moves on every idle settings change
	// (enabled or minutes), so an observation fetched before the
	// change is discarded instead of recreating a tracker the
	// change deleted. Guarded by idleMu.
	idleSettingsSeq map[int64]uint64
	admissions      map[int64]admissionReservation
	admissionStarts map[int64]admissionBaseline
	// workflowMu guards the offline-workflow registry lifecycle
	// admission consults: backup/restore/reset and every other
	// lockOffline holder register here, and lifecyclePending refuses
	// new workflows once a panel transition is admitted.
	workflowMu       sync.Mutex
	activeWorkflows  int
	lifecyclePending bool
	// filePublishMu serializes panel file mutations with the
	// validate+publish phase of multi-file uploads.
	filePublishMu   sync.Mutex
	passkeyMu       sync.Mutex
	passkeyFlows    map[string]passkeyFlow
	accountMu       sync.Mutex
	accountActions  map[string]accountAction
	totpEnrollments map[string]totpEnrollment

	WebFS fs.FS // embedded frontend (dist), may be nil in dev

	Logf func(format string, args ...any)
}

// New wires the application against an initialized home.
func New(home string, webFS fs.FS) (*App, error) {
	if err := config.InitHome(home); err != nil {
		return nil, err
	}
	cfg, err := config.Load(home)
	if err != nil {
		return nil, err
	}
	keyPath := filepath.Join(home, config.FileSecretKey)
	if _, err := os.Stat(keyPath); err != nil {
		if err := security.GenerateSecretKey(keyPath); err != nil {
			return nil, err
		}
	}
	key, err := security.LoadSecretKey(keyPath)
	if err != nil {
		return nil, err
	}
	db, err := database.Open(filepath.Join(home, config.FileDatabase))
	if err != nil {
		return nil, err
	}
	if err := database.Migrate(db); err != nil {
		db.Close()
		return nil, err
	}

	logFile, err := os.OpenFile(filepath.Join(home, config.DirLogs, "bonghos.log"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		db.Close()
		return nil, err
	}
	logger := log.New(logFile, "", log.LstdFlags|log.LUTC)

	a := &App{
		logFile:         logFile,
		Home:            home,
		Cfg:             cfg,
		DB:              db,
		SecretKey:       key,
		WebFS:           webFS,
		passkeyFlows:    make(map[string]passkeyFlow),
		accountActions:  make(map[string]accountAction),
		totpEnrollments: make(map[string]totpEnrollment),
		Logf: func(format string, args ...any) {
			logger.Print(security.RedactText(fmt.Sprintf(format, args...)))
		},
	}
	a.Auth = &auth.Store{CanDelegate: a.canDelegate, CanManageUsers: a.canManageUsers, DB: db, SecretKey: key, Idle: time.Duration(cfg.SessionIdleMinutes) * time.Minute, Sessions: time.Duration(cfg.SessionHours) * time.Hour}
	a.Instances = &instance.Store{DB: db}
	a.Turnstile = &turnstile.Service{Store: &turnstile.Store{DB: db, SecretKey: key}}
	a.Bots = &bot.Store{DB: db, SecretKey: key}
	a.BotNotify = &bot.Dispatcher{Store: a.Bots, Sender: bot.NewSender(), Logf: a.Logf}
	a.Playit = &playit.Store{DB: db, SecretKey: key}
	a.PlayitAPI = &playit.Client{Version: Version}
	a.PlayitStatus = func(ctx context.Context) playit.AgentStatus { return playit.ManagedAgentStatus(ctx, home) }
	a.PlayitDaemonAvailable = func() bool { return playit.DaemonAvailable(home) }
	a.Operations = operations.NewStore(db)
	a.Operations.Home = home
	a.OpLock = operations.NewLock(home)
	a.Backups = &backup.Manager{Home: home, DB: db, MaxBytes: cfg.MaxArchiveBytes, MaxFiles: cfg.MaxArchiveFiles, RestoreReserve: cfg.FreeSpaceReserveMB << 20}
	a.Hub = websocket.NewHub()
	a.runners = make(map[int64]*Runner)
	a.Collector = monitoring.NewCollector()
	a.hostPerformanceCollector = monitoring.NewCollector()
	a.Collector.HostCPU()
	a.Sched = &scheduler.Scheduler{DB: db, Exec: &executor{app: a}, Log: a.Logf, Authorize: a.authorizeSchedule}

	a.Operations.OnUpdate(func(op *operations.Operation) {
		// Terminal setup failures go only to the operations topic
		// (import managers); the shared servers topic would otherwise
		// keep a dismissible failure card in front of every viewer.
		// Creators still see it after refresh via recent_failed.
		setupFailure := (op.Stage == "failed" || op.Stage == "cancelled") &&
			(strings.HasPrefix(op.Kind, "install-") || strings.HasPrefix(op.Kind, "import-") ||
				op.Kind == "duplicate-server")
		if !setupFailure {
			a.Hub.Broadcast("servers", "operation", op.ForViewer(false))
		}
		a.Hub.Broadcast("operations", "operation", op.ForViewer(true))
	})
	a.Lifecycle = make(chan LifecycleRequest, 1)
	return a, nil
}

func (a *App) Close() {
	if a.Hub != nil {
		a.Hub.Close()
	}
	if a.logFile != nil {
		a.logFile.Close()
	}
	if a.DB != nil {
		a.DB.Close()
	}
}

func (a *App) activeInstance() (*instance.Instance, error) {
	id, err := a.Instances.ActiveID()
	if err != nil || id == 0 {
		return nil, fmt.Errorf("no active server project selected")
	}
	return a.Instances.ByID(id)
}

// Serve runs the HTTP server and background loops until ctx is cancelled.
func (a *App) Serve(ctx context.Context) error {
	return a.ServeReady(ctx, nil)
}

// ServeReady signals after taking the panel lease, binding the listener and recovering operations.
func (a *App) ServeReady(ctx context.Context, ready chan<- struct{}) error {
	release, err := operations.RuntimeLock(a.Home, 0, ".panel.lock")
	if err != nil {
		return fmt.Errorf("control plane lease: %w", err)
	}
	defer release()
	addr := net.JoinHostPort(a.Cfg.BindAddress, fmt.Sprintf("%d", a.Cfg.Port))
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.recoverServerMoves()
	a.recoverServerUpdates()
	a.cleanHytaleCredentials()
	a.Operations.CleanStale()
	a.playitRuntimeMu.Lock()
	a.playitParent = ctx
	a.playitRuntimeMu.Unlock()
	defer a.stopForegroundPlayit()

	go a.BotNotify.RunTelegramCommands(ctx)
	go a.BotNotify.RunDiscordCommands(ctx)
	go a.bootPlayit(ctx)
	go a.Sched.Run(ctx)
	go a.metricsLoop(ctx)
	go a.liveMetricsLoop(ctx)
	go a.playerPollLoop(ctx)
	go a.idleLoop(ctx)
	go a.bootAutostart(ctx)
	go a.watchRuntimes(ctx)
	go a.watchLinkedDirectories(ctx)
	go a.recoveryRetryLoop(ctx)

	srv := &http.Server{
		Addr:              addr,
		Handler:           a.routes(),
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	defer srv.Close()
	if lan := a.Cfg.LANBindAddress; lan != "" && lan != a.Cfg.BindAddress {
		go a.serveLAN(ctx, srv, net.JoinHostPort(lan, fmt.Sprint(a.Cfg.Port)))
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(listener) }()
	if ready != nil {
		close(ready)
	}
	a.Logf("bonghos %s serving on http://%s", Version, addr)
	fmt.Printf("Bonghos %s: Web UI: http://%s\n", Version, addr)

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return nil
	case err := <-errCh:
		return err
	}
}

// The LAN address can arrive after the panel starts during boot.
func (a *App) serveLAN(ctx context.Context, srv *http.Server, addr string) {
	retry := time.NewTicker(10 * time.Second)
	defer retry.Stop()
	loggedFailure := false
	for ctx.Err() == nil {
		listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", addr)
		if err == nil {
			loggedFailure = false
			a.Logf("bonghos %s serving on LAN at http://%s", Version, addr)
			fmt.Printf("Bonghos %s: LAN Web UI: http://%s\n", Version, addr)
			a.lanListening.Store(true)
			err = srv.Serve(listener)
			a.lanListening.Store(false)
			if errors.Is(err, http.ErrServerClosed) {
				return
			}
		}
		if !loggedFailure && ctx.Err() == nil {
			a.Logf("LAN listener %s unavailable; retrying: %v", addr, err)
			loggedFailure = true
		}
		select {
		case <-ctx.Done():
			return
		case <-retry.C:
		}
	}
}

// bootAutostart runs once after a host reboot, even if the panel is restarted
// several times during that boot. Serve holds the control-plane lease.
func (a *App) bootAutostart(ctx context.Context) {
	bootID, err := host.BootID()
	if err != nil {
		a.Logf("read host boot ID for autostart: %v", err)
		return
	}
	all, err := a.Instances.List()
	if err != nil {
		a.Logf("load autostart servers: %v", err)
		return
	}
	newBoot, err := claimAutostartBoot(a.Home, strings.TrimSpace(string(bootID)))
	if err != nil {
		a.Logf("record host boot for autostart: %v", err)
		return
	}
	if !newBoot {
		return
	}
	for _, inst := range all {
		if inst.AutostartEnabled {
			go a.bootServer(ctx, inst)
		}
	}
}

func claimAutostartBoot(home, bootID string) (bool, error) {
	if bootID == "" {
		return false, errors.New("host boot ID is empty")
	}
	path := filepath.Join(home, config.DirRuntime, "autostart-boot-id")
	previous, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	lastBoot := strings.TrimSpace(string(previous))
	if lastBoot == bootID {
		return false, nil
	}
	if err := config.AtomicWrite(path, []byte(bootID+"\n"), 0o600); err != nil {
		return false, err
	}
	// Establish a baseline on upgrade so a panel restart cannot start games.
	return lastBoot != "", nil
}

// Boot recovery resumes an interrupted session. An enabled preference alone
// does not establish that a server was running when the host went down.
func canResumeAtBoot(inst *instance.Instance, ps *supervisor.PersistedState) bool {
	if !inst.AutostartEnabled || ps == nil || ps.InstanceID != inst.ID || ps.StartedAt == "" {
		return false
	}
	// A forced systemd stop may have killed the supervisor before its final write.
	if inst.LastStoppedAt != "" && inst.LastStoppedAt >= inst.LastStartedAt {
		return false
	}
	switch ps.State {
	case supervisor.StateRunning:
		return inst.RecoverAfterUncleanShutdown
	case supervisor.StateStopped:
		return ps.LastClass == supervisor.ClassHostShutdown
	default:
		return false
	}
}

func (a *App) bootServer(ctx context.Context, inst *instance.Instance) {
	ps, err := supervisor.LoadServerState(a.Home, inst.ID)
	if ctx.Err() != nil || err != nil || !canResumeAtBoot(inst, ps) {
		return
	}
	stale, unclean := supervisor.StaleCheck(ps)
	if !stale {
		return
	}

	delay := time.Duration(inst.BootDelaySeconds) * time.Second
	if delay < 0 {
		delay = 0
	}
	select {
	case <-ctx.Done():
		return
	case <-time.After(delay):
	}
	runner := a.RunnerFor(inst.ID)
	for {
		started, err := runner.startAtBoot(ctx, inst, ps.StartedAt)
		if err == nil && !started {
			return
		}
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return
		}
		if !errors.Is(err, errStorageUnavailable) && !errors.Is(err, operations.ErrLockBusy) && !errors.Is(err, ErrBusy) {
			a.Logf("autostart failed: %v", err)
			a.audit(0, "system", "autostart_failed", inst.Slug, err.Error(), "")
			return
		}
		a.broadcastStatus(inst.ID)
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
	kind := "autostart"
	if unclean {
		kind = "boot_recovery"
	}
	a.audit(0, "system", kind, inst.Slug, "", "")
}

func (a *App) metricsLoop(ctx context.Context) {
	interval := time.Duration(a.Cfg.MetricsIntervalSec) * time.Second
	if interval < 2*time.Second {
		interval = 10 * time.Second
	}
	slow := time.NewTicker(interval)
	defer slow.Stop()
	pruneT := time.NewTicker(1 * time.Hour)
	defer pruneT.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-pruneT.C:
			monitoring.Prune(a.DB, time.Duration(a.Cfg.MetricsRetentionDays)*24*time.Hour)
		case <-slow.C:
			monitoring.StoreSample(a.DB, 0, a.collectHostSample(a.Collector))
			instances, err := a.Instances.List()
			if err != nil {
				continue
			}
			for _, inst := range instances {
				if !a.RunnerFor(inst.ID).Online() {
					continue
				}
				s := a.collectSample(inst.ID)
				monitoring.StoreSample(a.DB, inst.ID, s)
			}
		}
	}
}

func (a *App) collectSample(id int64) *monitoring.Sample {
	return a.collectSampleWithCollector(id, a.Collector)
}

func (a *App) liveMetricsLoop(ctx context.Context) {
	collector := monitoring.NewCollector()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if a.Hub.HasSubscribers("host_performance") {
				if snapshot, err := a.hostPerformance(); err == nil {
					a.Hub.Broadcast("host_performance", "sample", snapshot)
				}
			}
			for _, id := range a.Hub.ServerIDsWithSubscribers("performance", "overview_performance") {
				sample := a.collectSampleWithCollector(id, collector)
				a.broadcastServer(id, "performance", "sample", sample)
				a.broadcastServer(id, "overview_performance", "sample", sample)
			}
		}
	}
}

func (a *App) collectSampleWithCollector(id int64, collector *monitoring.Collector) *monitoring.Sample {
	s := a.collectHostSample(collector)
	state, ps := a.RunnerFor(id).State()
	if ps != nil && (state == "running" || state == "starting" || state == "stopping") {
		pid := processPID(ps)
		s.JavaPID = ps.JavaPID
		s.ProcessPID = pid
		s.CPUPercent = collector.ProcessCPU(pid)
		s.RSSBytes = monitoring.ProcessRSS(pid)
		if t, err := time.Parse(time.RFC3339, ps.StartedAt); err == nil {
			s.UptimeSeconds = int64(time.Since(t).Seconds())
		}
	}
	if s.JavaPID > 0 {
		s.JVMXmsBytes, s.JVMXmxBytes = monitoring.JVMHeapLimits(s.JavaPID)
	}
	var online int
	if id != 0 {
		_ = a.DB.QueryRow(`SELECT COUNT(*) FROM players WHERE instance_id=? AND is_online=1`, id).Scan(&online)
	}
	s.OnlinePlayers = online
	return s
}

// watchRuntimes reconnects surviving supervisors and publishes inventory state.
func (a *App) watchRuntimes(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	seen := map[int64]string{}
	for {
		instances, _ := a.Instances.List()
		for _, inst := range instances {
			r := a.RunnerFor(inst.ID)
			state, ps := r.State()
			key := state
			if ps != nil {
				key += ps.StartedAt
			}
			if r.Online() {
				go r.attachConsole()
				if state == "running" {
					go r.resumeSaving()
				}
			}
			if inst.ServerType == game.Hytale {
				go r.pollHytaleUpdate(state, ps)
				go r.probeHytaleAuth(state, ps)
			}
			if seen[inst.ID] != key {
				a.observeBotLifecycle(inst.ID, state)
				if state == "running" || state == "stopped" || state == "crashed" {
					a.schedulePlayitServerSync(inst.ID, false)
				}
				if state == "stopped" || state == "crashed" {
					a.reconcileOnline(inst.ID, nil)
				}
				seen[inst.ID] = key
				a.broadcastStatus(inst.ID)
			}
		}
		select {
		case <-ctx.Done():
			a.runnersMu.Lock()
			for _, r := range a.runners {
				r.mu.Lock()
				if r.console != nil {
					r.console.Close()
				}
				r.mu.Unlock()
			}
			a.runnersMu.Unlock()
			return
		case <-tick.C:
		}
	}
}

func (a *App) playerPollLoop(ctx context.Context) {
	tick := time.NewTicker(12 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			instances, _ := a.Instances.List()
			for _, inst := range instances {
				if a.Hub.ServerSubscriberCount(inst.ID, "players") == 0 &&
					a.Hub.ServerSubscriberCount(inst.ID, "overview") == 0 {
					continue
				}
				r := a.RunnerFor(inst.ID)
				if st, _ := r.State(); st == "running" {
					if p, err := r.profile(); err == nil && (p.MinecraftJava || p.ID == game.Bedrock) {
						go r.pollPlayers()
					}
				}
			}
		}
	}
}

func (a *App) recordPlayerJoin(instID int64, name string) {
	if instID == 0 || name == "" {
		return
	}
	a.playersMu.Lock()
	defer a.playersMu.Unlock()
	a.recordPlayerJoinLocked(instID, name)
}

// recordPlayerJoinLocked records a join; caller holds playersMu.
// The roster sequence bump (idleJoin) and the database write are
// one critical section, so a roster reconcile either sees the
// bumped sequence and discards its stale roster, or completes
// before the join is recorded and the join write lands after it.
func (a *App) recordPlayerJoinLocked(instID int64, name string) {
	a.idleJoin(instID)
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := a.DB.Exec(`
		INSERT INTO players (instance_id, username, first_seen_at, last_seen_at, last_joined_at, current_session_started_at, is_online)
		VALUES (?, ?, ?, ?, ?, ?, 1)
		ON CONFLICT(instance_id, username) DO UPDATE SET
			last_seen_at=excluded.last_seen_at,
			last_joined_at=excluded.last_joined_at,
			current_session_started_at=excluded.current_session_started_at,
			is_online=1`,
		instID, name, now, now, now, now)
	if err != nil {
		a.Logf("player join record: %v", err)
	}
}

func (a *App) recordPlayerLeave(instID int64, name string) {
	if instID == 0 || name == "" {
		return
	}
	a.playersMu.Lock()
	defer a.playersMu.Unlock()
	a.recordPlayerLeaveLocked(instID, name)
}

// recordPlayerLeaveLocked records a leave; caller holds playersMu.
// The roster sequence bump and the database write are one critical
// section under playersMu, like join recording: a roster fetched
// before the leave still lists the departed player, so applying
// it after the leave would record them as joined again. Either
// the leave lands first and the stale roster is discarded, or
// the roster applies first and the leave write lands after it.
// A leave alone does not invalidate a claimed idle stop or touch
// the tracker: an empty server is the claim's premise, only the
// fetched roster is stale.
func (a *App) recordPlayerLeaveLocked(instID int64, name string) {
	a.idleMu.Lock()
	a.bumpRosterSequenceLocked(instID)
	a.idleMu.Unlock()
	now := time.Now().UTC()
	_, _ = a.DB.Exec(`
		UPDATE players SET
			is_online=0,
			last_left_at=?,
			last_seen_at=?,
			observed_playtime_seconds = observed_playtime_seconds + CAST(MAX(0,
				strftime('%s', ?) - strftime('%s', COALESCE(current_session_started_at, ?))) AS INTEGER),
			current_session_started_at=NULL
		WHERE instance_id=? AND username=?`,
		now.Format(time.RFC3339), now.Format(time.RFC3339),
		now.Format(time.RFC3339), now.Format(time.RFC3339),
		instID, name)
}

// reconcileOnline applies an authoritative roster (a log list
// event in stream order, a stopped server, presence recovery).
// Fetched rosters that can predate a join or leave must use
// reconcileOnlineIfCurrent instead.
func (a *App) reconcileOnline(instID int64, online []string) {
	if instID == 0 {
		return
	}
	a.playersMu.Lock()
	defer a.playersMu.Unlock()
	a.reconcileOnlineLocked(instID, online)
}

// reconcileOnlineIfCurrent applies a fetched roster only if no
// join or leave was recorded after the fetch started (rosterSeq
// captured before the request). A roster requested before a join
// but landing after it does not list the joiner, so applying it
// would mark the just-joined player offline; a roster requested
// before a leave still lists the departed player, so applying
// it would mark them online again. The sequence check and the
// roster writes hold playersMu, the same lock join and leave
// recording hold across their sequence bump and database write,
// so they cannot interleave: either the join or leave lands
// first and the stale roster is discarded, or the roster applies
// first and the join or leave write lands after it. Returns
// whether the roster applied.
func (a *App) reconcileOnlineIfCurrent(instID int64, online []string, rosterSeq uint64) bool {
	if instID == 0 {
		return false
	}
	a.playersMu.Lock()
	defer a.playersMu.Unlock()
	if a.rosterSequence(instID) != rosterSeq {
		return false
	}
	a.reconcileOnlineLocked(instID, online)
	return true
}

// reconcileOnlineLocked applies a roster; caller holds playersMu.
func (a *App) reconcileOnlineLocked(instID int64, online []string) {
	set := map[string]bool{}
	for _, n := range online {
		set[n] = true
		a.recordPlayerJoinIfNewLocked(instID, n)
	}
	rows, err := a.DB.Query(`SELECT username FROM players WHERE instance_id=? AND is_online=1`, instID)
	if err != nil {
		return
	}
	var toLeave []string
	for rows.Next() {
		var n string
		if rows.Scan(&n) == nil && !set[n] {
			toLeave = append(toLeave, n)
		}
	}
	rows.Close()
	for _, n := range toLeave {
		a.recordPlayerLeaveLocked(instID, n)
	}
}

func (a *App) recordPlayerJoinIfNew(instID int64, name string) {
	a.playersMu.Lock()
	defer a.playersMu.Unlock()
	a.recordPlayerJoinIfNewLocked(instID, name)
}

// recordPlayerJoinIfNewLocked records a join for a player not
// already marked online; caller holds playersMu, so the check
// and the join write cannot interleave with a roster reconcile.
func (a *App) recordPlayerJoinIfNewLocked(instID int64, name string) {
	var online int
	err := a.DB.QueryRow(`SELECT is_online FROM players WHERE instance_id=? AND username=?`,
		instID, name).Scan(&online)
	if err == sql.ErrNoRows || (err == nil && online == 0) {
		a.recordPlayerJoinLocked(instID, name)
	}
}

func (a *App) audit(userID int64, username, action, target, detail, remote string) {
	a.Auth.Audit(userID, username, action, target, security.RedactText(detail), remote)
	a.Hub.Broadcast("activity", "event", map[string]any{
		"username": username, "action": action, "target": viewerAuditTarget(action, target),
		"at": time.Now().UTC().Format(time.RFC3339),
	})
}

func (a *App) broadcastServer(id int64, topic, event string, payload any) {
	if id > 0 {
		a.Hub.BroadcastServer(id, topic, event, payload)
	}
}

func (a *App) status(id int64) map[string]any {
	st, ps := a.RunnerFor(id).State()
	payload := map[string]any{"state": st, "server_id": id}
	if ps != nil {
		payload["detail"] = ps
	}
	if inst, err := a.Instances.ByID(id); err == nil {
		payload["eula"] = a.eulaAccepted(inst)
		payload["idle"] = a.idleStatusFor(inst)
		if ps != nil && ps.LimitsStatus != nil {
			payload["limits_status"] = ps.LimitsStatus
		}
		storageErr := a.checkStorage(inst)
		if inst.ServerType == game.Terraria && storageErr == nil {
			_, err := game.TerrariaWorld(inst.AbsoluteDir(a.Home))
			payload["terraria_world_available"] = err == nil
		}
		if inst.ServerType == game.Hytale {
			runner := a.RunnerFor(id)
			payload["hytale_auth"] = runner.hytaleAuthForRun(ps)
			runner.mu.Lock()
			payload["hytale_update"] = runner.hytaleUpdate
			runner.mu.Unlock()
			if storageErr == nil {
				_, err := game.HytaleUniverseDirectory(inst.AbsoluteDir(a.Home))
				payload["hytale_world_available"] = err == nil
			}
		}
		if errors.Is(storageErr, errStorageUnavailable) && !a.RunnerFor(id).Online() && inst.ExternalDirectory {
			payload["state"] = "waiting for storage"
			payload["reason"] = storageErr.Error()
		}
	}
	return payload
}

func (a *App) broadcastStatus(id int64) {
	payload := viewerStatus(a.status(id))
	a.broadcastServer(id, "overview", "status", payload)
	a.broadcastServer(id, "console", "status", payload)
	a.Hub.Broadcast("servers", "server_status", payload)
}

// ActiveInstance is the exported accessor used by the CLI.
func (a *App) ActiveInstance() (*instance.Instance, error) { return a.activeInstance() }

// RunBackup is the exported backup workflow used by the CLI.
func (a *App) RunBackup(ctx context.Context, inst *instance.Instance, t backup.Type,
	mode, trigger string, by int64) (*backup.Record, error) {
	return a.runBackup(ctx, inst, t, mode, trigger, by)
}

// Handler exposes the fully wired HTTP handler (middleware, routes, SPA) so
// tests can drive the real API through httptest without opening a socket.
func (a *App) Handler() http.Handler { return a.routes() }

func (a *App) auditServer(id, userID int64, username, action, target, detail, remote string) {
	now := time.Now().UTC().Format(time.RFC3339)
	_, _ = a.DB.Exec(`INSERT INTO audit_log (occurred_at,user_id,username,action,target,detail,remote_addr,instance_id)
		VALUES (?,?,?,?,?,?,?,?)`, now, userID, username, action, target, security.RedactText(detail), remote, id)
	a.broadcastServer(id, "activity", "event", map[string]any{"username": username, "action": action, "target": viewerAuditTarget(action, target), "at": now})
}

func consoleAuditDetail(command string) string {
	parts := strings.Fields(strings.TrimLeft(command, "/ \t"))
	if len(parts) == 0 {
		return command
	}
	switch strings.ToLower(parts[0]) {
	case "auth", "login", "password", "token", "discovery":
		return "[redacted]"
	}
	return security.RedactText(command)
}

func (a *App) runningServerCount() int {
	all, _ := a.Instances.List()
	running := 0
	for _, inst := range all {
		if a.RunnerFor(inst.ID).Online() {
			running++
		}
	}
	return running
}

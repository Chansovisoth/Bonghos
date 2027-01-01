// Package operations persists long-running backend operations (imports,
// downloads, backups, restores) in SQLite so the UI can reconnect, and
// provides an on-disk operation lock serializing conflicting work.
package operations

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

// Stages an operation moves through.
const (
	StageQueued            = "queued"
	StageReceivingUpload   = "receiving_upload"
	StageResolvingSource   = "resolving_source"
	StageConnecting        = "connecting"
	StageDownloading       = "downloading"
	StageVerifyingDownload = "verifying_download"
	StageExtracting        = "extracting"
	StageDetectingRoot     = "detecting_server_root"
	StageDetectingStartup  = "detecting_startup_script"
	StageDetectingJava     = "detecting_java"
	StageDetectingJVM      = "detecting_jvm_configuration"
	StageValidating        = "validating_installation"
	StageMoving            = "moving_to_destination"
	StagePreparingMove     = "preparing_move"
	StageCopyingMove       = "copying_move"
	StageFinalizingMove    = "finalizing_move"
	StageCompleted         = "completed"
	StageFailed            = "failed"
	StageCancelled         = "cancelled"
)

// Terminal reports whether a stage is final.
func Terminal(stage string) bool {
	return stage == StageCompleted || stage == StageFailed || stage == StageCancelled
}

type Operation struct {
	ID              string          `json:"id"`
	Kind            string          `json:"kind"`
	DisplayName     string          `json:"display_name,omitempty"`
	UploadKey       string          `json:"upload_key,omitempty"`
	InstanceID      int64           `json:"instance_id,omitempty"`
	Stage           string          `json:"stage"`
	Cancellable     bool            `json:"cancellable,omitempty"`
	CanPause        bool            `json:"can_pause_download,omitempty"`
	DownloadPaused  bool            `json:"download_paused,omitempty"`
	StatusMessage   string          `json:"status_message"`
	BytesProcessed  int64           `json:"bytes_processed"`
	TotalBytes      int64           `json:"total_bytes"`
	Percentage      float64         `json:"percentage"`
	CurrentSpeedBps float64         `json:"current_speed_bytes_per_second"`
	AverageSpeedBps float64         `json:"average_speed_bytes_per_second"`
	ETASeconds      int64           `json:"estimated_seconds_remaining"`
	CreatedBy       int64           `json:"created_by,omitempty"`
	CreatedAt       string          `json:"created_at"`
	StartedAt       string          `json:"started_at,omitempty"`
	LastProgressAt  string          `json:"last_progress_at,omitempty"`
	FinishedAt      string          `json:"finished_at,omitempty"`
	Error           string          `json:"error,omitempty"`
	Detail          json.RawMessage `json:"detail"`
}

// ForViewer removes operator-only details before sending an operation over
// an inventory stream. Old URL import records may contain signed URLs.
func (op Operation) ForViewer(canManage bool) Operation {
	if !canManage || op.Kind == "import-url" {
		op.Detail = nil
		op.StatusMessage = ""
		if op.Error != "" {
			op.Error = "Import failed. Review the source and try again."
			if op.Kind == "move-server" {
				op.Error = "Could not move the server. Check the source and destination directories."
			}
			if op.Kind == "update-server" || op.Kind == "rollback-server-update" {
				op.Error = "Could not complete the server update operation."
			}
		}
	}
	if !canManage {
		op.CreatedBy = 0
	}
	return op
}

type Store struct {
	Home string
	DB   *sql.DB

	mu        sync.Mutex
	cancels   map[string]func()
	downloads map[string]*downloadTransfer
	notify    func(op *Operation)
}

type downloadTransfer struct {
	resume chan struct{}
	at     time.Time
	bytes  int64
	rate   float64
}

func NewStore(db *sql.DB) *Store {
	return &Store{DB: db, cancels: map[string]func(){}, downloads: map[string]*downloadTransfer{}}
}

// OnUpdate registers a broadcast callback (WebSocket hub).
func (s *Store) OnUpdate(fn func(op *Operation)) { s.notify = fn }

func now() string { return time.Now().UTC().Format(time.RFC3339) }

// Create registers a new operation and returns its generated ID.
func (s *Store) Create(kind string, instanceID, createdBy int64, detail any) (*Operation, error) {
	if s.Home != "" {
		release, err := StartLease(s.Home)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	id, err := security.RandomToken(12)
	if err != nil {
		return nil, err
	}
	dj, _ := json.Marshal(detail)
	if detail == nil {
		dj = []byte("{}")
	}
	_, err = s.DB.Exec(`INSERT INTO operations (id, kind, instance_id, stage, created_by, created_at, detail_json)
		VALUES (?,?,?,?,?,?,?)`, id, kind, nullID(instanceID), StageQueued, nullID(createdBy), now(), string(dj))
	if err != nil {
		return nil, err
	}
	return s.Get(id)
}

// RegisterCancel makes an operation cancellable; the returned func removes it.
func (s *Store) RegisterCancel(id string, cancel func()) func() {
	s.mu.Lock()
	s.cancels[id] = cancel
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.cancels, id)
		s.mu.Unlock()
	}
}

// Cancel signals a running operation. Terminal marking is done by the worker.
func (s *Store) Cancel(id string) error {
	s.mu.Lock()
	cancel, ok := s.cancels[id]
	s.mu.Unlock()
	if !ok {
		return errors.New("operation is not running or not cancellable")
	}
	cancel()
	return nil
}

// BeginDownload registers a live transfer until its download phase ends.
func (s *Store) BeginDownload(id, message string) func() {
	s.mu.Lock()
	s.downloads[id] = &downloadTransfer{at: time.Now()}
	s.mu.Unlock()
	s.SetStage(id, StageDownloading, message)
	return func() {
		s.mu.Lock()
		if transfer := s.downloads[id]; transfer != nil && transfer.resume != nil {
			close(transfer.resume)
		}
		delete(s.downloads, id)
		s.mu.Unlock()
	}
}

func (s *Store) SetDownloadPaused(id string, paused bool) error {
	s.mu.Lock()
	transfer := s.downloads[id]
	if transfer == nil {
		s.mu.Unlock()
		return errors.New("the download is no longer active")
	}
	if paused && transfer.resume == nil {
		transfer.resume = make(chan struct{})
	} else if !paused && transfer.resume != nil {
		close(transfer.resume)
		transfer.resume = nil
	} else {
		s.mu.Unlock()
		return nil
	}
	transfer.at = time.Now()
	transfer.rate = 0
	s.mu.Unlock()
	s.broadcast(id)
	return nil
}

// WaitForDownload blocks data transfer while paused and wakes on cancel.
func (s *Store) WaitForDownload(ctx context.Context, id string) error {
	for {
		s.mu.Lock()
		var resume chan struct{}
		if transfer := s.downloads[id]; transfer != nil {
			resume = transfer.resume
		}
		s.mu.Unlock()
		if resume == nil {
			return ctx.Err()
		}
		select {
		case <-resume:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (s *Store) SetStage(id, stage, msg string) {
	started := ""
	if stage != StageQueued {
		started = now()
	}
	s.DB.Exec(`UPDATE operations SET stage=?, status_message=?,
		started_at=COALESCE(started_at, NULLIF(?, '')), last_progress_at=? WHERE id=?`,
		stage, msg, started, now(), id)
	s.broadcast(id)
}

func (s *Store) Progress(id string, bytesProcessed, totalBytes int64) {
	s.DB.Exec(`UPDATE operations SET bytes_processed=?, total_bytes=?, last_progress_at=? WHERE id=?`,
		bytesProcessed, totalBytes, now(), id)
	s.mu.Lock()
	if transfer := s.downloads[id]; transfer != nil {
		at := time.Now()
		if elapsed := at.Sub(transfer.at).Seconds(); transfer.resume == nil && elapsed >= 0.1 && bytesProcessed >= transfer.bytes {
			transfer.rate = float64(bytesProcessed-transfer.bytes) / elapsed
			transfer.at = at
			transfer.bytes = bytesProcessed
		} else if transfer.resume != nil {
			transfer.bytes = bytesProcessed
		}
	}
	s.mu.Unlock()
	s.broadcast(id)
}

func (s *Store) Finish(id string, stage string, errMsg string) {
	s.DB.Exec(`UPDATE operations SET stage=?, error=?, finished_at=? WHERE id=?`,
		stage, errMsg, now(), id)
	s.mu.Lock()
	delete(s.cancels, id)
	s.mu.Unlock()
	s.broadcast(id)
}

func (s *Store) broadcast(id string) {
	if s.notify == nil {
		return
	}
	if op, err := s.Get(id); err == nil {
		s.notify(op)
	}
}

func (s *Store) Get(id string) (*Operation, error) {
	row := s.DB.QueryRow(`SELECT id, kind, COALESCE(instance_id,0), stage, status_message,
		bytes_processed, total_bytes, COALESCE(created_by,0), created_at,
		COALESCE(started_at,''), COALESCE(last_progress_at,''), COALESCE(finished_at,''),
		error, detail_json FROM operations WHERE id=?`, id)
	op, err := scanOp(row)
	if err == nil {
		s.addLiveProgress(op)
	}
	return op, err
}

func (s *Store) List(activeOnly bool) ([]*Operation, error) {
	return s.ListFor(0, activeOnly)
}

func (s *Store) ListFor(id int64, activeOnly bool) ([]*Operation, error) {
	return s.ListForViewer(id, activeOnly, 0, true)
}

// ListForViewer applies the failed-setup audience in SQL, before the
// cap: a terminal setup failure is visible only to its creator or an
// import manager, matching ListRecentFailedSetup.
func (s *Store) ListForViewer(id int64, activeOnly bool, viewerID int64, canManage bool) ([]*Operation, error) {
	q := `SELECT id, kind, COALESCE(instance_id,0), stage, status_message,
		bytes_processed, total_bytes, COALESCE(created_by,0), created_at,
		COALESCE(started_at,''), COALESCE(last_progress_at,''), COALESCE(finished_at,''),
		error, detail_json FROM operations`
	var predicates []string
	var args []any
	if id > 0 {
		predicates = append(predicates, "instance_id=?")
		args = append(args, id)
	}
	if activeOnly {
		predicates = append(predicates, `stage NOT IN ('completed','failed','cancelled')`)
	}
	if !canManage {
		predicates = append(predicates, `NOT (stage IN ('failed','cancelled')
			AND (kind LIKE 'install-%' OR kind LIKE 'import-%' OR kind = 'duplicate-server')
			AND COALESCE(created_by,0) <> ?)`)
		args = append(args, viewerID)
	}
	if len(predicates) > 0 {
		q += " WHERE " + strings.Join(predicates, " AND ")
	}
	q += ` ORDER BY created_at DESC LIMIT 100`
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Operation{}
	for rows.Next() {
		op, err := scanOp(rows)
		if err != nil {
			return nil, err
		}
		s.addLiveProgress(op)
		out = append(out, op)
	}
	return out, rows.Err()
}

// ListRecentFailedSetup returns bounded recent failed or cancelled
// setup operations (install, import, duplicate), newest first. A failed
// setup deletes its unpublished project, which nulls instance_id, so
// without this query the failure vanishes from the Servers page after a
// refresh. Kind and finish-time bounds keep historical operations for
// long-deleted servers out. Only the creator, or a caller the handler
// has authorized as an import manager, sees a failure.
func (s *Store) ListRecentFailedSetup(viewerID int64, canManage bool) ([]*Operation, error) {
	since := time.Now().UTC().Add(-7 * 24 * time.Hour).Format(time.RFC3339)
	q := `SELECT id, kind, COALESCE(instance_id,0), stage, status_message,
		bytes_processed, total_bytes, COALESCE(created_by,0), created_at,
		COALESCE(started_at,''), COALESCE(last_progress_at,''), COALESCE(finished_at,''),
		error, detail_json FROM operations
		WHERE stage IN ('failed','cancelled')
			AND (kind LIKE 'install-%' OR kind LIKE 'import-%' OR kind = 'duplicate-server')
			AND finished_at >= ?`
	args := []any{since}
	if !canManage {
		q += ` AND created_by = ?`
		args = append(args, viewerID)
	}
	q += ` ORDER BY finished_at DESC LIMIT 20`
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Operation{}
	for rows.Next() {
		op, err := scanOp(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, op)
	}
	return out, rows.Err()
}

func (s *Store) addLiveProgress(op *Operation) {
	if Terminal(op.Stage) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, op.Cancellable = s.cancels[op.ID]
	if transfer := s.downloads[op.ID]; transfer != nil && op.Stage == StageDownloading {
		op.CanPause = true
		op.DownloadPaused = transfer.resume != nil
		op.CurrentSpeedBps = transfer.rate
		op.ETASeconds = 0
		if transfer.rate > 0 && op.TotalBytes > op.BytesProcessed {
			op.ETASeconds = int64(float64(op.TotalBytes-op.BytesProcessed) / transfer.rate)
		}
	}
}

// CleanStale marks non-terminal operations from before process start as failed
// (called on control-plane startup after a crash).
func (s *Store) CleanStale() {
	s.DB.Exec(`UPDATE operations SET stage='failed',
		error='interrupted by Bonghos restart', finished_at=?
		WHERE stage NOT IN ('completed','failed','cancelled')`, now())
}

func scanOp(row interface{ Scan(...any) error }) (*Operation, error) {
	var op Operation
	var detail string
	err := row.Scan(&op.ID, &op.Kind, &op.InstanceID, &op.Stage, &op.StatusMessage,
		&op.BytesProcessed, &op.TotalBytes, &op.CreatedBy, &op.CreatedAt,
		&op.StartedAt, &op.LastProgressAt, &op.FinishedAt, &op.Error, &detail)
	if err != nil {
		return nil, err
	}
	op.Detail = json.RawMessage(detail)
	var display struct {
		Name      string `json:"display_name"`
		UploadKey string `json:"upload_key"`
	}
	if json.Unmarshal(op.Detail, &display) == nil {
		op.DisplayName = display.Name
		if op.Kind == "import-upload" {
			op.UploadKey = display.UploadKey
		}
	}
	if op.TotalBytes > 0 {
		op.Percentage = float64(op.BytesProcessed) / float64(op.TotalBytes) * 100
	}
	if op.StartedAt != "" && op.BytesProcessed > 0 {
		if start, err := time.Parse(time.RFC3339, op.StartedAt); err == nil {
			elapsed := time.Since(start).Seconds()
			if elapsed > 0.5 {
				op.AverageSpeedBps = float64(op.BytesProcessed) / elapsed
				op.CurrentSpeedBps = op.AverageSpeedBps
				if op.TotalBytes > op.BytesProcessed && op.AverageSpeedBps > 0 {
					op.ETASeconds = int64(float64(op.TotalBytes-op.BytesProcessed) / op.AverageSpeedBps)
				}
			}
		}
	}
	return &op, nil
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// ----- operation lock --------------------------------------------------------

// Lock is a cross-process advisory lock at system/runtime/operation.lock.
// The file records holder PID + purpose; stale locks (dead PID) are reclaimed.
type Lock struct {
	path string
}

func NewLock(home string) *Lock {
	return &Lock{path: filepath.Join(home, config.FileOpLock)}
}

type lockInfo struct {
	PID     int    `json:"pid"`
	Purpose string `json:"purpose"`
	Since   string `json:"since"`
}

// Acquire takes the lock or fails describing the current holder.
func (l *Lock) Acquire(purpose string) (release func(), err error) {
	for attempt := 0; attempt < 2; attempt++ {
		f, err := os.OpenFile(l.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			info := lockInfo{PID: os.Getpid(), Purpose: purpose, Since: now()}
			b, _ := json.Marshal(info)
			f.Write(b)
			f.Close()
			return func() { os.Remove(l.path) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		// Existing lock: stale?
		data, rerr := os.ReadFile(l.path)
		if rerr != nil {
			return nil, fmt.Errorf("operation lock unreadable: %w", rerr)
		}
		var info lockInfo
		if json.Unmarshal(data, &info) == nil && info.PID > 0 && !processAlive(info.PID) {
			os.Remove(l.path) // verified stale
			continue
		}
		return nil, fmt.Errorf("another operation holds the lock (%s since %s, pid %d)",
			info.Purpose, info.Since, info.PID)
	}
	return nil, errors.New("could not acquire operation lock")
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return host.Alive(pid)
}

var _ = strings.TrimSpace

// ServerLock serializes conflicting operations across the panel, CLI, and
// installer processes. Linux releases the lease when a process exits.
func ServerLock(home string, id int64) (func(), error) {
	release, err := RuntimeLock(home, id, ".operation.lock")
	if err != nil {
		return nil, err
	}
	if _, err := os.Lstat(config.ServerRuntimePath(home, id, config.ServerUpdateJournal)); !errors.Is(err, os.ErrNotExist) {
		release()
		return nil, errors.New("the server has an interrupted update awaiting recovery")
	}
	return release, nil
}

var ErrLockBusy = errors.New("another operation is already running on this server; wait for it to finish, then try again")

func RuntimeLock(home string, id int64, suffix string) (func(), error) {
	return runtimeLock(home, id, suffix, host.TryLock)
}

// Starts may overlap each other but must not race a lifecycle transition.
func StartLease(home string) (func(), error) {
	return runtimeLock(home, 0, ".lifecycle.lock", host.TryShared)
}

// WorkflowLease is the shared lifecycle lease for offline workflows
// (backup, restore, reset): they may overlap each other, but a
// lifecycle transition holding the exclusive lock refuses them, and
// their shared lease refuses a lifecycle transition in any process
// (panel or CLI) until the workflow finishes.
func WorkflowLease(home string) (func(), error) {
	return runtimeLock(home, 0, ".lifecycle.lock", host.TryShared)
}
func runtimeLock(home string, id int64, suffix string, lock func(*os.File) error) (func(), error) {
	f, err := os.OpenFile(config.ServerRuntimePath(home, id, suffix), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lock(f); err != nil {
		f.Close()
		if errors.Is(err, host.Busy) {
			return nil, ErrLockBusy
		}
		return nil, err
	}
	return func() { _ = f.Close() }, nil
}

// WaitRuntimeLock handles a short handoff from an exiting process while
// preserving cancellation and propagating errors other than contention.
func WaitRuntimeLock(ctx context.Context, home string, id int64, suffix string) (func(), error) {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		release, err := RuntimeLock(home, id, suffix)
		if !errors.Is(err, ErrLockBusy) {
			return release, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-tick.C:
		}
	}
}

// WaitServerLock queues behind the current holder instead of rejecting.
// Same-server operations serialize; different servers run in parallel and
// disk-heavy work is separately bounded to two by the app work slot.
func WaitServerLock(ctx context.Context, home string, id int64) (func(), error) {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		release, err := ServerLock(home, id)
		if !errors.Is(err, ErrLockBusy) {
			return release, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-tick.C:
		}
	}
}

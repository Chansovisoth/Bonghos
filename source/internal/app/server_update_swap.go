package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

type serverUpdateSwap struct {
	OperationID  string
	Target       string
	Work         string
	Mount        string
	WorkIdentity moveDirectoryIdentity
	Before       moveDirectoryIdentity
	After        moveDirectoryIdentity
	Metadata     serverUpdateMetadata
	Rollback     *serverUpdateRollback
}

func (s *serverUpdateSwap) candidate() string { return filepath.Join(s.Work, "candidate") }

func updateIdentity(path string) (moveDirectoryIdentity, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return moveDirectoryIdentity{}, err
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return moveDirectoryIdentity{}, fmt.Errorf("%s is not a regular file or directory", path)
	}
	dev, ino, err := host.Identity(path, info)
	return moveDirectoryIdentity{Device: dev, Inode: ino}, err
}

func (a *App) saveServerUpdateSwap(id int64, txn *serverUpdateSwap) error {
	data, err := json.Marshal(txn)
	if err != nil {
		return err
	}
	path := config.ServerRuntimePath(a.Home, id, config.ServerUpdateJournal)
	if err := config.AtomicWrite(path, data, 0o600); err != nil {
		return err
	}
	return syncMoveDirectory(filepath.Dir(path), false)
}

func (a *App) beginServerUpdateSwap(id string, inst *instance.Instance, target string, next serverUpdateMetadata, rollback *serverUpdateRollback) (*serverUpdateSwap, error) {
	before, err := updateIdentity(target)
	if err != nil {
		return nil, err
	}
	parent := filepath.Dir(target)
	mount, err := mountFor(parent)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(parent, ".bonghos-update-")
	if err != nil {
		return nil, err
	}
	work, err := moveIdentity(dir)
	if err != nil {
		_ = os.Remove(dir)
		return nil, err
	}
	txn := &serverUpdateSwap{OperationID: id, Target: target, Work: dir, Mount: mount,
		WorkIdentity: work, Before: before, Metadata: next, Rollback: rollback}
	if err := a.saveServerUpdateSwap(inst.ID, txn); err != nil {
		// AtomicWrite may have succeeded even if syncing its parent failed.
		// Leave the journal and work directory together for recovery.
		if _, statErr := os.Lstat(config.ServerRuntimePath(a.Home, inst.ID, config.ServerUpdateJournal)); errors.Is(statErr, os.ErrNotExist) {
			_ = os.Remove(dir)
		}
		return nil, err
	}
	return txn, nil
}

func (a *App) publishServerUpdateSwap(inst *instance.Instance, txn *serverUpdateSwap) error {
	if err := verifyMoveMount(filepath.Dir(txn.Target), txn.Mount); err != nil {
		return err
	}
	current, err := updateIdentity(txn.Target)
	if err != nil || current != txn.Before {
		return errors.New("server files changed while preparing the update")
	}
	candidate, err := updateIdentity(txn.candidate())
	if err != nil {
		return err
	}
	if current.Device != candidate.Device {
		return errors.New("server and staged update must be on the same filesystem")
	}
	originalInfo, err := os.Lstat(txn.Target)
	if err != nil {
		return err
	}
	if err := os.Chmod(txn.candidate(), originalInfo.Mode().Perm()); err != nil {
		return err
	}
	if err := syncMoveDirectory(txn.Work, true); err != nil {
		return err
	}
	txn.After = candidate
	if err := a.saveServerUpdateSwap(inst.ID, txn); err != nil {
		return err
	}
	// Serialize the whole-tree swap with multi-file upload
	// publication: an upload validated against the old tree must
	// not rename into it after the swap and report success for a
	// file the update then removes.
	a.filePublishMu.Lock()
	defer a.filePublishMu.Unlock()
	if err := host.Swap(txn.Target, txn.candidate()); err != nil {
		return fmt.Errorf("could not atomically install the update: %w", err)
	}
	if err := a.finishServerUpdateSwapLocked(inst, txn); err != nil {
		return fmt.Errorf("files were exchanged, but finalizing the update failed: %w", err)
	}
	return nil
}

func (a *App) finishServerUpdateSwap(inst *instance.Instance, txn *serverUpdateSwap) error {
	a.filePublishMu.Lock()
	defer a.filePublishMu.Unlock()
	return a.finishServerUpdateSwapLocked(inst, txn)
}

func (a *App) finishServerUpdateSwapLocked(inst *instance.Instance, txn *serverUpdateSwap) error {
	root := inst.AbsoluteDir(a.Home)
	if (txn.Target != root && txn.Target != filepath.Join(root, "server.jar")) ||
		filepath.Dir(txn.Work) != filepath.Dir(txn.Target) ||
		!strings.HasPrefix(filepath.Base(txn.Work), ".bonghos-update-") {
		return errors.New("update journal does not match the registered server")
	}
	path := config.ServerRuntimePath(a.Home, inst.ID, config.ServerUpdateJournal)
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if err := verifyMoveMount(filepath.Dir(txn.Target), txn.Mount); err != nil {
		return err
	}
	current, err := updateIdentity(txn.Target)
	if errors.Is(err, os.ErrNotExist) && moveMatches(txn.Work, txn.WorkIdentity) {
		previous := txn.candidate() + ".previous"
		if old, e := updateIdentity(previous); e == nil && old == txn.Before {
			if e = host.Rename(previous, txn.Target); e != nil {
				return e
			}
			current, err = updateIdentity(txn.Target)
		}
	}
	if err != nil {
		return err
	}
	if current != txn.Before && current != txn.After {
		return errors.New("server files do not match the interrupted update")
	}
	work, err := moveIdentity(txn.Work)
	if err == nil && work != txn.WorkIdentity {
		return errors.New("the staging directory for this update was replaced")
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if current == txn.After {
		if err := syncMoveDirectory(filepath.Dir(txn.Target), false); err != nil {
			return err
		}
		if err == nil && work == txn.WorkIdentity {
			if err := syncMoveDirectory(txn.Work, false); err != nil {
				return err
			}
		}
		if err := a.commitServerUpdateMetadata(inst.ID, txn); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(txn.Work); err != nil {
		return err
	}
	if err := syncMoveDirectory(filepath.Dir(txn.Work), false); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return syncMoveDirectory(filepath.Dir(path), false)
}

func (a *App) commitServerUpdateMetadata(id int64, swap *serverUpdateSwap) error {
	db, err := a.DB.Begin()
	if err != nil {
		return err
	}
	defer db.Rollback()
	m := swap.Metadata
	result, err := db.Exec(`UPDATE instances SET minecraft_version=?, modloader=?, modloader_version=?, startup_script=?,
		java_selection=?, jvm_configuration_source=?, updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=?`,
		m.MinecraftVersion, m.Modloader, m.ModloaderVersion, m.StartupScript, m.JavaSelection, m.JVMSource, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return sql.ErrNoRows
	}
	if swap.Rollback == nil {
		_, err = db.Exec(`DELETE FROM server_update_rollback WHERE instance_id=?`, id)
	} else {
		data, jsonErr := json.Marshal(swap.Rollback.Previous)
		if jsonErr != nil {
			return jsonErr
		}
		_, err = db.Exec(`INSERT INTO server_update_rollback (instance_id, backup_id, metadata_json, installed_version, created_at)
			VALUES (?,?,?,?,?) ON CONFLICT(instance_id) DO UPDATE SET backup_id=excluded.backup_id,
			metadata_json=excluded.metadata_json, installed_version=excluded.installed_version, created_at=excluded.created_at`,
			id, swap.Rollback.BackupID, data, swap.Rollback.InstalledVersion, swap.Rollback.CreatedAt)
	}
	if err != nil {
		return err
	}
	return db.Commit()
}

// recoveryRetryLoop retries journal recovery that could not run at
// startup (for example a server still online, or the updater lease
// window), instead of leaving move/update journals blocked until
// the next panel restart. Staging cleanup stays startup-only: a
// retry must never delete a live update's staging directory.
func (a *App) recoveryRetryLoop(ctx context.Context) {
	// Fast retries first: the updater releases its lease right
	// before restarting games, and recovery should land before a
	// restarted game makes its journal unrecoverable.
	start := time.Now()
	for {
		interval := 30 * time.Second
		if time.Since(start) < 2*time.Minute {
			interval = 2 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
		pending := map[int64]bool{}
		for _, move := range a.pendingServerMoves() {
			pending[move.InstanceID] = true
		}
		if len(pending) > 0 {
			a.recoverServerMoves()
		}
		entries, err := os.ReadDir(filepath.Join(a.Home, config.DirRuntime))
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name, ok := strings.CutSuffix(entry.Name(), config.ServerUpdateJournal)
			if !ok {
				continue
			}
			if id, err := strconv.ParseInt(name, 10, 64); err == nil && id > 0 {
				pending[id] = true
				if err := a.recoverServerUpdate(id); err != nil {
					a.Logf("recover server update %d: %v", id, err)
				}
			}
		}
		// Games the updater meant to resume may have failed
		// their single start attempt while a journal was
		// pending, or transiently after it cleared. Keep
		// retrying every recorded game until all are online,
		// and only then acknowledge the whole journal.
		resume, phase := a.updaterResume()
		if len(resume) > 0 && (phase == "healthy" || phase == "recovered") {
			allOnline := true
			for id := range resume {
				blocked := false
				for _, suffix := range []string{serverMoveSuffix, config.ServerUpdateJournal} {
					if _, err := os.Lstat(config.ServerRuntimePath(a.Home, id, suffix)); err == nil {
						blocked = true
					}
				}
				if blocked {
					allOnline = false
					continue
				}
				if a.RunnerFor(id).Online() {
					continue
				}
				if err := a.RunnerFor(id).Start(ctx); err != nil {
					a.Logf("restart server %d after recovery: %v", id, err)
					allOnline = false
				}
			}
			if allOnline {
				_ = os.Remove(filepath.Join(a.Home, config.DirRuntime, "update-journal.json"))
			}
		}
	}
}

// updaterResumeIDs reads the games the panel updater recorded for
// restart, so deferred journal recovery can resume any whose start
// attempt raced recovery.
func (a *App) updaterResume() (map[int64]bool, string) {
	ids := map[int64]bool{}
	data, err := os.ReadFile(filepath.Join(a.Home, config.DirRuntime, "update-journal.json"))
	if err != nil {
		return ids, ""
	}
	var journal struct {
		Phase     string        `json:"phase"`
		Games     []RunningGame `json:"games"`
		GameUnits []string      `json:"game_units"`
	}
	if json.Unmarshal(data, &journal) == nil {
		for _, game := range journal.Games {
			ids[game.ID] = true
		}
		// Linux updater records systemd units, not game ids.
		for _, unit := range journal.GameUnits {
			if unit == "bonghos-minecraft.service" {
				// Legacy single-server unit: its instance is
				// the persisted supervisor state.
				if legacy, err := supervisor.LoadPersisted(a.Home); err == nil && legacy.InstanceID > 0 {
					ids[legacy.InstanceID] = true
				}
				continue
			}
			name, ok := strings.CutPrefix(unit, "bonghos-server@")
			if !ok {
				continue
			}
			name, ok = strings.CutSuffix(name, ".service")
			if id, err := strconv.ParseInt(name, 10, 64); ok && err == nil && id > 0 {
				ids[id] = true
			}
		}
	}
	return ids, journal.Phase
}

func (a *App) recoverServerUpdates() {
	entries, err := os.ReadDir(filepath.Join(a.Home, config.DirRuntime))
	if err != nil {
		a.Logf("read server update journals: %v", err)
		return
	}
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), config.ServerUpdateJournal)
		if !ok {
			continue
		}
		id, err := strconv.ParseInt(name, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		if err := a.recoverServerUpdate(id); err != nil {
			a.Logf("recover server update %d: %v", id, err)
		}
	}
	entries, err = os.ReadDir(filepath.Join(a.Home, config.DirStaging))
	if err != nil {
		a.Logf("read server update staging: %v", err)
		return
	}
	for _, entry := range entries {
		id, ok := strings.CutPrefix(entry.Name(), "server-update-")
		if ok && entry.IsDir() && id != "" {
			if err := os.RemoveAll(a.updateStage(id)); err != nil {
				a.Logf("remove interrupted update staging %s: %v", id, err)
			}
		}
	}
}

func (a *App) recoverServerUpdate(id int64) error {
	release, err := operations.RuntimeLock(a.Home, id, ".operation.lock")
	if err != nil {
		return err
	}
	defer release()
	offline, err := a.lockOfflineRecovery(id)
	if err != nil {
		return err
	}
	defer offline()
	inst, err := a.Instances.ByID(id)
	if err != nil {
		return err
	}
	if inst.ServerType == game.Hytale {
		if err := a.checkStorage(inst); err != nil {
			return err
		}
		if err := a.checkDirectoryOwnership(inst); err != nil {
			return err
		}
	} else if err := a.checkUpdateStorage(inst); err != nil {
		return err
	}
	data, err := os.ReadFile(config.ServerRuntimePath(a.Home, id, config.ServerUpdateJournal))
	if err != nil {
		return err
	}
	var txn serverUpdateSwap
	if err := json.Unmarshal(data, &txn); err != nil {
		return err
	}
	current, err := updateIdentity(txn.Target)
	if errors.Is(err, os.ErrNotExist) && moveMatches(txn.Work, txn.WorkIdentity) {
		previous := txn.candidate() + ".previous"
		if old, e := updateIdentity(previous); e == nil && old == txn.Before {
			if e = host.Rename(previous, txn.Target); e != nil {
				return e
			}
			current, err = updateIdentity(txn.Target)
		}
	}
	if err != nil {
		return err
	}
	if err := a.finishServerUpdateSwap(inst, &txn); err != nil {
		return err
	}
	if current == txn.After {
		a.Operations.SetStage(txn.OperationID, operations.StageCompleted, "Recovered an applied server update")
		a.Operations.Finish(txn.OperationID, operations.StageCompleted, "")
	}
	return nil
}

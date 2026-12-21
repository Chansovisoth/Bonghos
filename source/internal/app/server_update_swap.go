package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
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
	if err := host.Swap(txn.Target, txn.candidate()); err != nil {
		return fmt.Errorf("could not atomically install the update: %w", err)
	}
	if err := a.finishServerUpdateSwap(inst, txn); err != nil {
		return fmt.Errorf("files were exchanged, but finalizing the update failed: %w", err)
	}
	return nil
}

func (a *App) finishServerUpdateSwap(inst *instance.Instance, txn *serverUpdateSwap) error {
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
	offline, err := a.lockOffline(id)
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

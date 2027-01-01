package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

type retentionSettings struct {
	Count   int   `json:"max_count"`
	Days    int   `json:"max_age_days"`
	Storage int64 `json:"max_storage_mb"`
}

func (a *App) retention(id int64) (retentionSettings, error) {
	var p retentionSettings
	err := a.DB.QueryRow(`SELECT max_count,max_age_days,max_storage_mb FROM retention_policies WHERE instance_id=? ORDER BY id DESC LIMIT 1`, id).
		Scan(&p.Count, &p.Days, &p.Storage)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	return p, err
}

func (a *App) handleRetention(w http.ResponseWriter, r *http.Request) {
	id := a.requestServerID(r)
	if id == 0 {
		writeErr(w, 404, errors.New("server not found"))
		return
	}
	if isReadMethod(r) {
		p, err := a.retention(id)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, p)
		return
	}
	if r.Method != http.MethodPatch {
		methodNotAllowed(w)
		return
	}
	var p retentionSettings
	if err := readJSON(r, &p, 1<<14); err != nil || p.Count < 0 || p.Days < 0 || p.Days > 36500 || p.Storage < 0 || p.Storage > 1<<30 {
		writeErr(w, 400, errors.New("invalid retention limits"))
		return
	}
	release, err := operations.WaitServerLock(r.Context(), a.Home, id)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer release()
	tx, err := a.DB.Begin()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM retention_policies WHERE instance_id=?`, id); err != nil {
		writeErr(w, 500, err)
		return
	}
	if _, err := tx.Exec(`INSERT INTO retention_policies(instance_id,max_count,max_age_days,max_storage_mb) VALUES(?,?,?,?)`,
		id, p.Count, p.Days, p.Storage); err != nil {
		writeErr(w, 500, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeErr(w, 500, err)
		return
	}
	u := currentUser(r)
	a.auditServer(id, u.ID, u.Username, "backup_retention_updated", "", "", remoteIP(r))
	writeJSON(w, 200, p)
}

func (a *App) pruneBackups(id int64) {
	p, err := a.retention(id)
	if err != nil {
		a.Logf("read retention for %d: %v", id, err)
		return
	}
	if p.Count == 0 && p.Days == 0 && p.Storage == 0 {
		return
	}
	deleted, err := a.Backups.Prune(id, backup.RetentionPolicy{MaxCount: p.Count, MaxAgeDays: p.Days, MaxStorageMB: p.Storage})
	if err != nil {
		a.Logf("prune backups for %d: %v", id, err)
		return
	}
	for _, archive := range deleted {
		a.auditServer(id, 0, "system", "backup_pruned", archive, "", "")
	}
}

func (a *App) lockBackupRecord(r *http.Request) (*backup.Record, func(), error) {
	return a.lockBackupRecordClassified(r, false)
}

// lockBackupRecordClassified locks a backup for a handler; only the
// download handler needs the classified secret flag (classify=true),
// which may scan a legacy archive once. Other handlers get metadata
// only and never trigger decompression.
func (a *App) lockBackupRecordClassified(r *http.Request, classify bool) (*backup.Record, func(), error) {
	id := int64(0)
	if r.PathValue("serverID") != "" {
		id = a.requestServerID(r)
		if id == 0 {
			return nil, nil, errors.New("server not found")
		}
	}
	return a.lockBackup(r.PathValue("id"), id, classify)
}

func (a *App) handleBackupDownload(w http.ResponseWriter, r *http.Request) {
	rec, release, err := a.lockBackupRecordClassified(r, r.URL.Query().Get("preview") != "true")
	if err != nil {
		writeErr(w, backupLockStatus(err), err)
		return
	}
	// Secret-bearing archives are owner-only to download. The file-list
	// preview stays available: names are not credentials.
	if rec.SecretBearing && !isOwnerRole(r) && r.URL.Query().Get("preview") != "true" {
		release()
		writeErr(w, http.StatusForbidden, errors.New("this backup contains secrets and is owner-only to download"))
		return
	}
	file, err := a.Backups.OpenArchive(rec)
	release()
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("backup archive is unavailable"))
		return
	}
	defer file.Close()
	if r.URL.Query().Get("preview") == "true" {
		preview, err := a.Backups.StoredPreview(rec)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, errors.New("could not read the backup's file list"))
			return
		}
		writeJSON(w, http.StatusOK, preview)
		return
	}
	info, err := file.Stat()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not read backup archive"))
		return
	}
	name := filepath.Base(rec.ArchivePath)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, name, info.ModTime(), file)
}

func (a *App) lockBackup(backupID string, id int64, classify bool) (*backup.Record, func(), error) {
	rec, err := a.Backups.GetMetadata(backupID)
	if err != nil || (id > 0 && rec.InstanceID != id) {
		return nil, nil, errors.New("backup not found for this server")
	}
	release, err := operations.WaitServerLock(context.Background(), a.Home, rec.InstanceID)
	if err != nil {
		return nil, nil, err
	}
	var current *backup.Record
	if classify {
		current, err = a.Backups.Get(backupID)
	} else {
		current, err = a.Backups.GetMetadata(backupID)
	}
	if err != nil || current.InstanceID != rec.InstanceID {
		release()
		return nil, nil, errors.New("backup not found for this server")
	}
	return current, release, nil
}

func (a *App) VerifyBackup(ctx context.Context, id string, serverID int64) error {
	rec, release, err := a.lockBackup(id, serverID, false)
	if err != nil {
		return err
	}
	defer release()
	slot, err := a.workSlot(ctx)
	if err != nil {
		return err
	}
	defer slot()
	return a.Backups.Verify(rec.BackupID)
}

func (a *App) handleRestoreAsNew(w http.ResponseWriter, r *http.Request) {
	source, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	rec, releaseSource, err := a.lockBackup(r.PathValue("id"), source.ID, false)
	if err != nil {
		writeErr(w, backupLockStatus(err), err)
		return
	}
	defer releaseSource()
	if rec.BackupType != string(backup.TypeFull) {
		writeErr(w, 409, errors.New("restoring as a new server requires a full-server archive"))
		return
	}
	var req struct {
		Name string `json:"display_name"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, err)
		return
	}
	target, err := a.createProjectForImport(req.Name, "", "backup-restore", "", source.ServerType)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	success, recoverable := false, false
	dir := target.AbsoluteDir(a.Home)
	defer func() {
		if !success && !recoverable {
			_ = a.Instances.Delete(target.ID)
		}
	}()
	user := currentUser(r)
	release, err := operations.WaitServerLock(r.Context(), a.Home, target.ID)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer release()
	offline, err := a.lockOffline(target.ID)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer offline()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	slot, err := a.workSlot(ctx)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer slot()
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		writeErr(w, 500, err)
		return
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		writeErr(w, 409, fmt.Errorf("new server directory: %w", err))
		return
	}
	if _, err := a.Backups.Restore(ctx, rec, target, backup.ScopeFull); err != nil {
		// Remove only the empty directory reserved by this operation. Keep a
		// project whose files need manual recovery.
		recoverable = os.Remove(dir) != nil
		writeErr(w, 500, err)
		return
	}
	recoverable = true
	inheritLaunch(target, source)
	if err := a.Instances.Update(target); err != nil {
		writeErr(w, 500, err)
		return
	}
	success = true
	a.auditServer(target.ID, user.ID, user.Username, "backup_restored_as_new", target.Slug, rec.BackupID, remoteIP(r))
	a.broadcastStatus(target.ID)
	writeJSON(w, 201, target)
}

func inheritLaunch(dst, src *instance.Instance) {
	dst.StartupScript = src.StartupScript
	dst.JavaSelection = src.JavaSelection
	dst.JVMXms = src.JVMXms
	dst.JVMXmx = src.JVMXmx
	dst.MinecraftVersion = src.MinecraftVersion
	dst.Modloader = src.Modloader
	dst.ModloaderVersion = src.ModloaderVersion
}

// RestoreBackup restores an archive to its owning server with the same lock
// and emergency backup policy used by web restores.
func (a *App) RestoreBackup(ctx context.Context, inst *instance.Instance, rec *backup.Record, scope string) (*backup.RestoreResult, error) {
	release, err := operations.WaitServerLock(ctx, a.Home, inst.ID)
	if err != nil {
		return nil, err
	}
	defer release()
	if rec.InstanceID != inst.ID {
		return nil, errors.New("this backup belongs to a different server")
	}
	scope, err = backup.ResolveRestoreScope(rec.BackupType, scope)
	if err != nil {
		return nil, err
	}
	offline, err := a.lockOffline(inst.ID)
	if err != nil {
		return nil, err
	}
	defer offline()
	if err := a.checkStorage(inst); err != nil {
		return nil, err
	}
	safety, err := a.runBackupLocked(ctx, inst, backup.TypeFull, "emergency-pre-restore", 0, true)
	if err == nil {
		err = a.Backups.Verify(safety.BackupID)
	}
	if err == nil {
		err = a.Backups.SetProtected(safety.BackupID, true)
	}
	if err != nil {
		return nil, errors.New("emergency backup failed: " + err.Error())
	}
	slot, err := a.workSlot(ctx)
	if err != nil {
		return nil, err
	}
	defer slot()
	return a.Backups.Restore(ctx, rec, inst, scope)
}

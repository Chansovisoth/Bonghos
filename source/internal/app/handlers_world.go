package app

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

func (a *App) javaWorld(inst *instance.Instance) (string, error) {
	profile, err := game.Lookup(inst.ServerType)
	if err != nil || !profile.MinecraftJava {
		return "", errors.New("this action is available for Minecraft Java worlds")
	}
	if err := a.checkStorage(inst); err != nil {
		return "", err
	}
	server, err := filepath.EvalSymlinks(inst.AbsoluteDir(a.Home))
	if err != nil {
		return "", err
	}
	world := filepath.Join(server, minecraft.WorldDir(server))
	if world == server || !security.WithinRoot(server, world) {
		return "", errors.New("world path must be inside the server directory")
	}
	resolved, err := filepath.EvalSymlinks(world)
	if err != nil || resolved != world {
		return "", errors.New("world directory is missing or uses a symbolic link")
	}
	level, err := os.Lstat(filepath.Join(world, "level.dat"))
	if err != nil || !level.Mode().IsRegular() {
		return "", errors.New("world directory does not contain level.dat")
	}
	return world, nil
}

func (a *App) handleWorldReset(w http.ResponseWriter, r *http.Request) {
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	var req struct {
		Confirm bool `json:"confirm"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil || !req.Confirm {
		writeErr(w, http.StatusBadRequest, errors.New("world reset requires explicit confirmation"))
		return
	}
	release, err := operations.WaitServerLock(r.Context(), a.Home, inst.ID)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	defer release()
	offline, err := a.lockOffline(inst.ID)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	defer offline()
	world, err := a.javaWorld(inst)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	actor := currentUser(r)
	backupRecord, err := a.runBackupLocked(r.Context(), inst, backup.TypeWorld, "emergency-pre-world-reset", actor.ID, true)
	if err == nil {
		err = a.Backups.Verify(backupRecord.BackupID)
	}
	if err == nil {
		err = a.Backups.SetProtected(backupRecord.BackupID, true)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, fmt.Errorf("safety backup failed; the world was not reset: %w", err))
		return
	}
	if err := a.checkStorage(inst); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if err := os.RemoveAll(world); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	a.auditServer(inst.ID, actor.ID, actor.Username, "world_reset", inst.Slug, "safety_backup="+backupRecord.BackupID, remoteIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "backup_id": backupRecord.BackupID})
}

func (a *App) handleWorldDownload(w http.ResponseWriter, r *http.Request) {
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if r.URL.Query().Get("preview") == "true" {
		world, err := a.worldDownloadDirectory(inst)
		if err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		root, err := filepath.EvalSymlinks(inst.AbsoluteDir(a.Home))
		if err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		path, err := filepath.Rel(root, world)
		if err != nil || !security.WithinRoot(root, world) {
			writeErr(w, http.StatusConflict, errors.New("world path must be inside the server directory"))
			return
		}
		isDir := inst.ServerType != game.Terraria
		writeJSON(w, http.StatusOK, files.ArchivePreview{
			Root: inst.ServerDirectory, Entries: []files.ArchiveEntry{{Path: filepath.ToSlash(path), IsDir: &isDir}},
		})
		return
	}
	archive, err := a.createWorldZIP(r, inst)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	actor := currentUser(r)
	filename := inst.Slug + "-world.zip"
	a.auditServer(inst.ID, actor.ID, actor.Username, "world_downloaded", inst.Slug, "", remoteIP(r))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, filename, time.Time{}, archive)
}

func (a *App) worldDownloadDirectory(inst *instance.Instance) (string, error) {
	if inst.ServerType == game.Terraria {
		if err := a.checkStorage(inst); err != nil {
			return "", err
		}
		return game.TerrariaWorld(inst.AbsoluteDir(a.Home))
	}
	if inst.ServerType != game.Hytale {
		return a.javaWorld(inst)
	}
	if err := a.checkStorage(inst); err != nil {
		return "", err
	}
	return game.HytaleUniverseDirectory(inst.AbsoluteDir(a.Home))
}

func (a *App) createWorldZIP(r *http.Request, inst *instance.Instance) (*os.File, error) {
	release, err := operations.WaitServerLock(r.Context(), a.Home, inst.ID)
	if err != nil {
		return nil, err
	}
	defer release()
	slot, err := a.workSlot(r.Context())
	if err != nil {
		return nil, err
	}
	defer slot()
	runner := a.RunnerFor(inst.ID)
	state, before := runner.State()
	live := state == "running"
	if inst.ServerType == game.Terraria && runtimeOnline(state) {
		return nil, errors.New("stop the Terraria server before downloading its world")
	}
	if inst.ServerType == game.Hytale && runtimeOnline(state) {
		return nil, errors.New("stop the Hytale server before downloading its world")
	}
	world, err := a.worldDownloadDirectory(inst)
	if err != nil {
		return nil, err
	}
	if live {
		resume, err := a.pauseJavaSaves(runner)
		if err != nil {
			return nil, err
		}
		defer resume()
	} else {
		offline, err := a.lockOffline(inst.ID)
		if err != nil {
			return nil, err
		}
		defer offline()
	}
	archive, err := os.CreateTemp(filepath.Join(a.Home, config.DirStaging), "world-download-*.zip")
	if err != nil {
		return nil, err
	}
	keep := false
	defer func() {
		if !keep {
			archive.Close()
			os.Remove(archive.Name())
		}
	}()
	if err := writeProjectZip(r, archive, world, filepath.Base(world), a.archiveLimits()); err != nil {
		return nil, err
	}
	if err := a.checkStorage(inst); err != nil {
		return nil, err
	}
	if live {
		state, after := runner.State()
		if state != "running" || before == nil || after == nil || before.StartedAt != after.StartedAt {
			return nil, errors.New("server stopped or restarted during the download")
		}
	}
	keep = true
	return archive, nil
}

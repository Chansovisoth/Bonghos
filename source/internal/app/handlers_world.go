package app

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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

// javaWorldScope resolves every directory in the world scope (main
// world, exact Paper dimension siblings, bukkit.yml custom worlds),
// each validated like javaWorld. Reset and download use the whole
// scope so old dimensions cannot resurrect or be left behind.
func (a *App) javaWorldScope(inst *instance.Instance) ([]string, error) {
	if _, err := a.javaWorld(inst); err != nil {
		return nil, err
	}
	server, err := filepath.EvalSymlinks(inst.AbsoluteDir(a.Home))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, name := range minecraft.WorldScope(server) {
		world := filepath.Join(server, name)
		if world == server || !security.WithinRoot(server, world) {
			return nil, errors.New("world path must be inside the server directory")
		}
		resolved, err := filepath.EvalSymlinks(world)
		if err != nil || resolved != world {
			return nil, errors.New("world directory is missing or uses a symbolic link")
		}
		out = append(out, world)
	}
	if len(out) == 0 {
		return nil, errors.New("world directory is missing")
	}
	return out, nil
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
	scope, err := a.javaWorldScope(inst)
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
	// From here the protected safety backup exists. Any failure must
	// return its ID so the user can restore from it.
	partial := func(status int, err error, removed []string) {
		writeJSON(w, status, map[string]any{
			"error":     fmt.Sprintf("World reset stopped partway: %v. Safety backup: %s", err, backupRecord.BackupID),
			"backup_id": backupRecord.BackupID,
			"partial":   true,
			"removed":   removed,
		})
	}
	if err := a.checkStorage(inst); err != nil {
		partial(http.StatusConflict, err, nil)
		return
	}
	removed := make([]string, 0, len(scope))
	for _, world := range scope {
		if err := os.RemoveAll(world); err != nil {
			partial(http.StatusInternalServerError, err, removed)
			return
		}
		removed = append(removed, filepath.Base(world))
	}
	a.auditServer(inst.ID, actor.ID, actor.Username, "world_reset", inst.Slug, "safety_backup="+backupRecord.BackupID, remoteIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "backup_id": backupRecord.BackupID, "removed": removed})
}

func (a *App) handleWorldDownload(w http.ResponseWriter, r *http.Request) {
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if r.URL.Query().Get("preview") == "true" {
		dirs, err := a.worldDownloadDirectories(inst)
		if err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		root, err := filepath.EvalSymlinks(inst.AbsoluteDir(a.Home))
		if err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		isDir := inst.ServerType != game.Terraria
		preview := files.ArchivePreview{Root: inst.ServerDirectory}
		for _, world := range dirs {
			path, err := filepath.Rel(root, world)
			if err != nil || !security.WithinRoot(root, world) {
				writeErr(w, http.StatusConflict, errors.New("world path must be inside the server directory"))
				return
			}
			dir := isDir
			preview.Entries = append(preview.Entries, files.ArchiveEntry{Path: filepath.ToSlash(path), IsDir: &dir})
		}
		writeJSON(w, http.StatusOK, preview)
		return
	}
	// Secret classification happens inside the locked zip walk by
	// project-relative path, selected root included.
	archive, err := a.createWorldZIP(r, inst, isOwnerRole(r))
	if err != nil {
		if errors.Is(err, errSecretDownload) {
			writeErr(w, http.StatusForbidden, errors.New("this world contains secret files; the world download is owner-only"))
			return
		}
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

// worldDownloadDirectories returns every directory in the download
// scope: the full resolved world scope for Java, one directory for
// Terraria/Hytale.
func (a *App) worldDownloadDirectories(inst *instance.Instance) ([]string, error) {
	if profile, err := game.Lookup(inst.ServerType); err == nil && profile.MinecraftJava {
		return a.javaWorldScope(inst)
	}
	dir, err := a.worldDownloadDirectory(inst)
	if err != nil {
		return nil, err
	}
	return []string{dir}, nil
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

func (a *App) createWorldZIP(r *http.Request, inst *instance.Instance, allowSecrets bool) (*os.File, error) {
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
	dirs, err := a.worldDownloadDirectories(inst)
	if err != nil {
		return nil, err
	}
	projectRoot, err := filepath.EvalSymlinks(inst.AbsoluteDir(a.Home))
	if err != nil {
		return nil, err
	}
	roots := make([]zipRoot, 0, len(dirs))
	for _, dir := range dirs {
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return nil, err
		}
		projectRel, err := filepath.Rel(projectRoot, resolved)
		if err != nil || projectRel == ".." ||
			strings.HasPrefix(projectRel, ".."+string(filepath.Separator)) {
			return nil, errors.New("world path must be inside the server directory")
		}
		// Reject a known secret scope before pausing live saves;
		// the locked zip walk re-checks every entry regardless.
		if !allowSecrets && selectedContainsSecrets(projectRoot, resolved) {
			return nil, errSecretDownload
		}
		roots = append(roots, zipRoot{dir, filepath.Base(dir), projectRel, projectRoot})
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
	if err := writeZipRoots(r, archive, roots, a.archiveLimits(), allowSecrets); err != nil {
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

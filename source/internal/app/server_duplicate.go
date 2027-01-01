package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/limits"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

func (a *App) handleServerDuplicate(w http.ResponseWriter, r *http.Request) {
	// Serialize reservation with directory moves, links, and discovery.
	releaseDirectory, err := operations.WaitRuntimeLock(r.Context(), a.Home, 0, ".link.lock")
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	defer releaseDirectory()
	source, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	var req struct {
		DisplayName string `json:"display_name"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	name := strings.TrimSpace(req.DisplayName)
	if name == "" {
		name = source.DisplayName + " Copy"
	}
	if utf8.RuneCountInString(name) > 120 {
		writeErr(w, http.StatusBadRequest, errors.New("display name must be 120 characters or fewer"))
		return
	}
	sourceLock, err := operations.WaitServerLock(r.Context(), a.Home, source.ID)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	offline, err := a.lockOffline(source.ID)
	if err != nil {
		sourceLock()
		writeErr(w, http.StatusConflict, err)
		return
	}
	background := false
	defer func() {
		if !background {
			offline()
			sourceLock()
		}
	}()
	if err := a.checkStorage(source); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	sourcePath, err := filepath.EvalSymlinks(source.AbsoluteDir(a.Home))
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	sourceIdentity, err := moveIdentity(sourcePath)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	parent, err := a.duplicateParent(source)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	parentMount, err := mountFor(parent)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	clone, err := a.reserveDuplicate(source, parent, name)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	cloneLock, err := operations.ServerLock(a.Home, clone.ID)
	if err != nil {
		_ = a.Instances.Delete(clone.ID)
		writeErr(w, http.StatusConflict, err)
		return
	}
	actor := currentUser(r)
	op, err := a.Operations.Create("duplicate-server", clone.ID, actor.ID, map[string]any{
		"source_instance_id": source.ID, "display_name": clone.DisplayName,
	})
	if err != nil {
		_ = a.Instances.Delete(clone.ID)
		cloneLock()
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	a.auditServer(source.ID, actor.ID, actor.Username, "server_duplicate_started", source.Slug, clone.Slug, remoteIP(r))
	background = true
	go func() {
		defer sourceLock()
		defer offline()
		defer cloneLock()
		a.duplicateServer(op.ID, source, clone, sourcePath, sourceIdentity, parentMount)
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"operation_id": op.ID, "server": clone})
}

func (a *App) duplicateParent(source *instance.Instance) (string, error) {
	parent, err := filepath.EvalSymlinks(filepath.Dir(source.AbsoluteDir(a.Home)))
	if err != nil {
		return "", err
	}
	if source.ServerDirectoryID != 0 {
		var dir linkedDirectory
		err := dir.scan(a.DB.QueryRow("SELECT "+directoryColumns+" FROM server_directories WHERE id=? AND linked=1", source.ServerDirectoryID))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return "", errors.New("linked directory not found")
			}
			return "", err
		}
		if err := a.checkLinkedRoot(dir); err != nil {
			return "", err
		}
		if !security.WithinRoot(dir.Path, parent) {
			return "", errors.New("the server folder is outside its linked directory")
		}
	}
	return parent, nil
}

func (a *App) reserveDuplicate(source *instance.Instance, parent, name string) (*instance.Instance, error) {
	base := instance.GenerateSlug(name)
	if base == "" {
		base = instance.GenerateSlug(source.Slug + "-copy")
	}
	storedParent := parent
	if !source.ExternalDirectory {
		home, err := filepath.EvalSymlinks(a.Home)
		if err != nil {
			return nil, err
		}
		if !security.WithinRoot(home, parent) {
			return nil, errors.New("the managed server's parent folder is outside Bonghos storage")
		}
		storedParent, err = filepath.Rel(home, parent)
		if err != nil {
			return nil, err
		}
	}
	for attempt := 1; attempt <= 100; attempt++ {
		slug := base
		if attempt > 1 {
			suffix := fmt.Sprintf("-%d", attempt)
			slug = strings.TrimRight(base[:min(len(base), 64-len(suffix))], "-") + suffix
		}
		if _, err := a.Instances.BySlug(source.ServerType, slug); err == nil {
			continue
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		destination := filepath.Join(parent, slug)
		if _, err := os.Lstat(destination); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		validated, err := a.validateCustomServerDirectory(destination)
		if err != nil {
			return nil, err
		}
		if validated != destination {
			return nil, errors.New("the parent directory path changed")
		}
		clone := &instance.Instance{
			Slug: slug, DisplayName: name, ServerType: source.ServerType, SourceType: "duplicate",
			MinecraftVersion: source.MinecraftVersion, Modloader: source.Modloader, ModloaderVersion: source.ModloaderVersion,
			ServerDirectory: filepath.Join(storedParent, slug), ExternalDirectory: source.ExternalDirectory,
			ServerDirectoryID: source.ServerDirectoryID, StartupScript: source.StartupScript, JavaSelection: source.JavaSelection,
			JVMConfigurationSource: source.JVMConfigurationSource, JVMXms: source.JVMXms, JVMXmx: source.JVMXmx,
			IconRevision: source.IconRevision, BootDelaySeconds: source.BootDelaySeconds,
			RestartPolicy: source.RestartPolicy, RestartDelaySeconds: source.RestartDelaySeconds,
		}
		if err := a.Instances.Create(clone); err != nil {
			if errors.Is(err, instance.ErrSlugTaken) {
				continue
			}
			return nil, err
		}
		clone.RecoverAfterUncleanShutdown = source.RecoverAfterUncleanShutdown
		// Limits/idle are operator intent for the server, so a duplicate
		// inherits them (idle stays opt-in exactly as configured).
		_ = limits.Save(a.DB, clone.ID, limits.Get(a.DB, source.ID))
		return clone, nil
	}
	return nil, errors.New("could not allocate a unique duplicate slug")
}

func (a *App) duplicateServer(opID string, source, clone *instance.Instance, sourcePath string, sourceIdentity moveDirectoryIdentity, parentMount string) {
	destination := clone.AbsoluteDir(a.Home)
	parent := filepath.Dir(destination)
	var copyPath string
	var copyIdentity moveDirectoryIdentity
	fail := func(err error) {
		if copyPath != "" && verifyMoveMount(parent, parentMount) == nil {
			if identity, identityErr := moveIdentity(copyPath); identityErr == nil && identity == copyIdentity {
				err = errors.Join(err, os.RemoveAll(copyPath))
			}
		}
		_ = a.Instances.Delete(clone.ID)
		a.Operations.Finish(opID, operations.StageFailed, err.Error())
	}
	slot, err := a.workSlot(context.Background())
	if err != nil {
		fail(err)
		return
	}
	defer slot()
	checkSource := func() error {
		if err := verifyMoveMount(parent, parentMount); err != nil {
			return err
		}
		if err := a.checkStorage(source); err != nil {
			return err
		}
		currentPath, err := filepath.EvalSymlinks(source.AbsoluteDir(a.Home))
		if err != nil || currentPath != sourcePath {
			return errors.New("the source folder path changed")
		}
		if identity, err := moveIdentity(sourcePath); err != nil || identity != sourceIdentity {
			return errors.New("the source folder changed")
		}
		return nil
	}
	if err := checkSource(); err != nil {
		fail(err)
		return
	}
	if err := files.CheckSpace(parent, files.DirSize(sourcePath), a.Cfg.FreeSpaceReserveMB<<20); err != nil {
		fail(err)
		return
	}
	// Keep a partial copy out of directory discovery and publish it only when
	// copying succeeds. Renaming must never overwrite a newly occupied path.
	copyPath, err = os.MkdirTemp(parent, ".bonghos-duplicate-*")
	if err != nil {
		fail(err)
		return
	}
	copyIdentity, err = moveIdentity(copyPath)
	if err != nil {
		fail(err)
		return
	}
	a.Operations.SetStage(opID, operations.StageMoving, "Copying server files")
	var exclude func(string) bool
	if source.ServerType == game.Hytale {
		exclude = excludeHytaleIdentity
	}
	if err := files.StageIntoEmpty(context.Background(), sourcePath, copyPath, a.archiveLimits(), nil, exclude); err != nil {
		fail(err)
		return
	}
	if err := checkSource(); err != nil {
		fail(err)
		return
	}
	if identity, err := moveIdentity(copyPath); err != nil || identity != copyIdentity {
		fail(errors.New("the temporary copy changed"))
		return
	}
	if err := os.Chmod(copyPath, 0o750); err != nil {
		fail(err)
		return
	}
	if err := renameMoveDirectory(copyPath, destination); err != nil {
		fail(err)
		return
	}
	copyPath = destination
	if err := verifyMoveMount(destination, parentMount); err != nil {
		fail(err)
		return
	}
	if err := a.recordMount(clone); err != nil {
		fail(err)
		return
	}
	if err := a.finishInstall(opID, clone); err != nil {
		fail(err)
		return
	}
}

// Keep credentials and previous update payloads out of the new installation.
func excludeHytaleIdentity(rel string) bool {
	name := strings.ToLower(filepath.Base(rel))
	return name == "auth.enc" || name == "auth.key" || strings.HasPrefix(name, "auth.enc.") || strings.HasPrefix(name, "auth.key.") ||
		name == ".hytale-downloader-credentials.json" || name == "hytale_discoverymodule" ||
		name == "discoverymodule.json" || strings.HasPrefix(name, "discoverymodule.json.") || rel == "updater"
}

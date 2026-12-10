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
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

func (a *App) handleServerDuplicate(w http.ResponseWriter, r *http.Request) {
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
	sourceLock, err := operations.ServerLock(a.Home, source.ID)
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
	clone, err := a.reserveDuplicate(source, name)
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
		a.duplicateServer(op.ID, source, clone)
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"operation_id": op.ID, "server": clone})
}

func (a *App) reserveDuplicate(source *instance.Instance, name string) (*instance.Instance, error) {
	base := instance.GenerateSlug(name)
	if base == "" {
		base = source.Slug + "-copy"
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
		directory := instance.DirectoryFor(source.ServerType, slug)
		destination := filepath.Join(a.Home, directory)
		if _, err := os.Lstat(destination); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o750); err != nil {
			return nil, err
		}
		if _, err := a.validateCustomServerDirectory(destination); err != nil {
			return nil, err
		}
		clone := &instance.Instance{
			Slug: slug, DisplayName: name, ServerType: source.ServerType, SourceType: "duplicate",
			MinecraftVersion: source.MinecraftVersion, Modloader: source.Modloader, ModloaderVersion: source.ModloaderVersion,
			ServerDirectory: directory, StartupScript: source.StartupScript, JavaSelection: source.JavaSelection,
			JVMConfigurationSource: source.JVMConfigurationSource, JVMXms: source.JVMXms, JVMXmx: source.JVMXmx, JVMExtraArgs: source.JVMExtraArgs,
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
		return clone, nil
	}
	return nil, errors.New("could not allocate a unique duplicate slug")
}

func (a *App) duplicateServer(opID string, source, clone *instance.Instance) {
	destination := clone.AbsoluteDir(a.Home)
	created := false
	fail := func(err error) {
		if created {
			_ = os.RemoveAll(destination)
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
	if err := os.Mkdir(destination, 0o750); err != nil {
		fail(err)
		return
	}
	created = true
	a.Operations.SetStage(opID, operations.StageMoving, "Copying server files")
	if err := files.CopyTree(source.AbsoluteDir(a.Home), destination); err != nil {
		fail(err)
		return
	}
	a.finishInstall(opID, clone)
}

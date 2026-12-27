package app

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

// Work on a separate installation, then use the existing crash-recoverable
// directory exchange. A failed conversion must never leave a split universe.
func (a *App) hytaleMaintenance(w http.ResponseWriter, r *http.Request, inst *instance.Instance, action string) {
	u := currentUser(r)
	if !a.hasPermission(u.Role, authorization.PermImportManage) {
		writeErr(w, 403, errors.New("server import permission required"))
		return
	}
	var req struct {
		Confirm bool   `json:"confirm"`
		Version string `json:"version"`
	}
	if readJSON(r, &req, 4096) != nil || !req.Confirm {
		writeErr(w, 400, errors.New("confirm the Hytale installation change"))
		return
	}
	unlock, err := operations.WaitServerLock(r.Context(), a.Home, inst.ID)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	offline, err := a.lockOffline(inst.ID)
	if err != nil {
		unlock()
		writeErr(w, 409, err)
		return
	}
	release := func() { offline(); unlock() }
	dir := inst.AbsoluteDir(a.Home)
	if err := a.checkHytaleMaintenance(inst); err != nil {
		release()
		writeErr(w, 409, err)
		return
	}
	if action == "rollback" {
		if req.Version == "" || req.Version != game.HytaleRollbackVersion(dir) {
			release()
			writeErr(w, 409, errors.New("the previous Hytale release is unavailable or changed"))
			return
		}
	} else if game.HytaleUpdateLayout(dir) {
		release()
		writeErr(w, 409, errors.New("the Hytale layout is already up to date"))
		return
	}
	op, err := a.Operations.Create("hytale-"+action, inst.ID, u.ID, map[string]string{"display_name": inst.DisplayName})
	if err != nil {
		release()
		writeErr(w, 500, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "hytale_"+action, inst.Slug, req.Version, remoteIP(r))
	go func() {
		defer release()
		err := a.prepareHytaleMaintenance(inst, op.ID, action, req.Version)
		if err != nil {
			a.Operations.Finish(op.ID, operations.StageFailed, err.Error())
			return
		}
		a.Operations.Finish(op.ID, operations.StageCompleted, "")
	}()
	writeJSON(w, 202, map[string]string{"operation_id": op.ID})
}

func (a *App) checkHytaleMaintenance(inst *instance.Instance) error {
	if err := a.checkStorage(inst); err != nil {
		return err
	}
	if err := a.checkDirectoryOwnership(inst); err != nil {
		return err
	}
	dir := inst.AbsoluteDir(a.Home)
	if err := checkMoveMounts(dir); err != nil {
		return err
	}
	for _, name := range []string{"updater/.bonghos-apply.json", "updater/staging"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
			return errors.New("finish or cancel the staged Hytale update first")
		}
	}
	return game.ValidateHytaleInstall(dir)
}

func (a *App) prepareHytaleMaintenance(inst *instance.Instance, id, action, version string) error {
	slot, err := a.workSlot(context.Background())
	if err != nil {
		return err
	}
	defer slot()
	if err := a.checkHytaleMaintenance(inst); err != nil {
		return err
	}
	dir := inst.AbsoluteDir(a.Home)
	var total int64
	// A whole-tree swap must never skip special files or relocate links.
	if err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("cannot safely migrate linked or special file %s", filepath.Base(path))
		}
		total += info.Size()
		return nil
	}); err != nil {
		return err
	}
	reserve := max(1, a.Cfg.FreeSpaceReserveMB<<20)
	if err := files.CheckSpace(filepath.Dir(dir), 0, reserve); err != nil {
		return err
	}
	txn, err := a.beginServerUpdateSwap(id, inst, dir, updateMetadata(inst), nil)
	if err != nil {
		return err
	}
	defer func() {
		if err := a.finishServerUpdateSwap(inst, txn); err != nil {
			a.Logf("Hytale maintenance recovery: %v", err)
		}
	}()
	root := txn.candidate()
	a.Operations.SetStage(id, "copying_update_source", "Preparing Hytale files")
	var done int64
	var last time.Time
	// Both operations only rename files or create new ones. Stage independent
	// directories with hard links so large worlds and Assets.zip need no second
	// copy. Never write through an existing file in this candidate.
	err = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		dest := filepath.Join(root, rel)
		if info.IsDir() {
			return os.Mkdir(dest, info.Mode().Perm())
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unexpected file %s", rel)
		}
		if err := os.Link(path, dest); err != nil {
			if _, statErr := os.Lstat(dest); !errors.Is(statErr, os.ErrNotExist) {
				return err
			}
			if err := files.CheckSpace(root, info.Size(), reserve); err != nil {
				return err
			}
			if err := files.CopyTree(path, dest); err != nil {
				return err
			}
		}
		done += info.Size()
		if time.Since(last) >= 500*time.Millisecond || done == total {
			a.Operations.Progress(id, done, total)
			last = time.Now()
		}
		return nil
	})
	if err != nil {
		return err
	}
	a.Operations.SetStage(id, "applying_update", "Preparing Hytale installation")
	if action == "rollback" {
		err = game.RollbackHytale(root, version)
	} else {
		err = normalizeHytaleLayout(root)
	}
	if err != nil {
		return err
	}
	if !game.HytaleUpdateLayout(root) {
		return errors.New("could not verify the new Hytale layout")
	}
	if err := a.checkHytaleMaintenance(inst); err != nil {
		return err
	}
	a.Operations.SetStage(id, "finalizing_update", "Installing Hytale files")
	return a.publishServerUpdateSwap(inst, txn)
}

func normalizeHytaleLayout(dir string) error {
	p, _ := game.Lookup(game.Hytale)
	server := filepath.Join(dir, "Server")
	if err := os.Mkdir(server, 0o750); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if info, err := os.Lstat(server); err != nil || !info.IsDir() {
		return errors.New("expected a real Server directory")
	}
	if p.RuntimeDirectory(dir) == dir {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			name := e.Name()
			switch name {
			case "Assets.zip", "Server", "start.sh", "start.bat", "jvm.options", "hytale-network.properties", "updater", "server-icon.png":
				continue
			}
			// Only relocate recognized game data. Leave unrelated host files alone.
			base := strings.TrimSuffix(name, ".bak")
			switch base {
			case "HytaleServer.jar", "HytaleServer.aot", "HytaleServer.aot.config", "Licenses", "config.json", "auth.enc", "auth.key", "permissions.json", "bans.json", "whitelist.json", "universe", "mods", "earlyplugins", "backups", "logs", "telemetry", ".cache":
			default:
				continue
			}
			if e.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("cannot relocate linked %s", name)
			}
			dest := filepath.Join(server, name)
			if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("both locations contain %s. Resolve the conflict before repairing", name)
			}
			if err := os.Rename(filepath.Join(dir, name), dest); err != nil {
				return err
			}
		}
	}
	// Read only the official launchers. Never run the supplied JAR or scripts.
	if game.HytaleUpdateLayout(dir) {
		return nil
	}
	jar, err := zip.OpenReader(filepath.Join(server, "HytaleServer.jar"))
	if err != nil {
		return errors.New("the Hytale JAR cannot supply launcher scripts")
	}
	defer jar.Close()
	for _, name := range []string{"start.sh", "start.bat"} {
		dest := filepath.Join(dir, name)
		if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
			continue
		}
		f, err := jar.Open("update/" + name)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, 256<<10))
		f.Close()
		if err != nil || len(data) == 0 || len(data) >= 256<<10 {
			return errors.New("invalid Hytale launcher")
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o750)
		if err != nil {
			return err
		}
		_, err = out.Write(data)
		if err = errors.Join(err, out.Close()); err != nil {
			return err
		}
	}
	if !game.HytaleUpdateLayout(dir) {
		return errors.New("this Hytale release does not contain a launcher. Add the official launcher and retry")
	}
	return nil
}

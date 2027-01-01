package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

const serverMoveSuffix = ".move.json"

type moveDirectoryIdentity struct {
	Device uint64
	Inode  uint64
}

func moveIdentity(path string) (moveDirectoryIdentity, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return moveDirectoryIdentity{}, err
	}
	if !info.IsDir() {
		return moveDirectoryIdentity{}, fmt.Errorf("%s must be a directory", path)
	}
	dev, ino, err := host.Identity(path, info)
	return moveDirectoryIdentity{Device: dev, Inode: ino}, err
}

type serverMove struct {
	InstanceID     int64
	OperationID    string
	Source         string
	Destination    string
	SourceMount    string
	TargetMount    string
	SourceIdentity moveDirectoryIdentity
	CopyIdentity   moveDirectoryIdentity
}

func (m serverMove) stage() string {
	return filepath.Join(filepath.Dir(m.Destination), ".bonghos-move-"+m.OperationID)
}

func (m serverMove) retired() string {
	return filepath.Join(filepath.Dir(m.Source), ".bonghos-moved-"+m.OperationID)
}

func (a *App) saveServerMove(m serverMove) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	path := config.ServerRuntimePath(a.Home, m.InstanceID, serverMoveSuffix)
	if err := config.AtomicWrite(path, data, 0o600); err != nil {
		return err
	}
	return syncMoveDirectory(filepath.Dir(path), false)
}

func syncMoveDirectory(path string, filesystem bool) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return host.SyncDir(dir, filesystem)
}

func renameMoveDirectory(from, to string) error {
	return host.Rename(from, to)
}

func verifyMoveMount(parent, expected string) error {
	current, err := mountFor(parent)
	if err != nil {
		return err
	}
	if current != expected {
		return fmt.Errorf("the filesystem for %s changed", parent)
	}
	return nil
}

// A mounted directory cannot be retired safely, including a bind mount on
// the same filesystem. Leave its files in place.
func checkMoveMounts(source string) error {
	if runtime.GOOS == "windows" {
		return filepath.WalkDir(source, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("linked path: %s", path)
			}
			return nil
		})
	}
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return err
	}
	for _, row := range strings.Split(string(data), "\n") {
		fields := strings.Fields(row)
		if len(fields) < 6 {
			continue
		}
		mount := mountPathDecoder.Replace(fields[4])
		if security.WithinRoot(source, mount) {
			return fmt.Errorf("unmount %s before moving this server", mount)
		}
	}
	return nil
}

func (a *App) handleServerMove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DirectoryID int64 `json:"directory_id"`
	}
	if err := readJSON(r, &req, 1<<12); err != nil || req.DirectoryID < 0 {
		writeErr(w, http.StatusBadRequest, errors.New("choose Bonghos storage or a linked directory"))
		return
	}
	linkLock, err := operations.WaitRuntimeLock(r.Context(), a.Home, 0, ".link.lock")
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	releases := []func(){linkLock}
	release := func() {
		for i := len(releases) - 1; i >= 0; i-- {
			releases[i]()
		}
	}
	background := false
	defer func() {
		if !background {
			release()
		}
	}()
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	for _, lock := range []func() (func(), error){
		func() (func(), error) { return operations.WaitServerLock(r.Context(), a.Home, inst.ID) },
		func() (func(), error) { return a.lockOffline(inst.ID) },
	} {
		unlock, err := lock()
		if err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		releases = append(releases, unlock)
	}

	move, updated, err := a.prepareServerMove(inst, req.DirectoryID)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	actor := currentUser(r)
	op, err := a.Operations.Create("move-server", inst.ID, actor.ID, map[string]any{
		"display_name": inst.DisplayName, "destination": move.Destination,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	move.OperationID = op.ID
	a.auditServer(inst.ID, actor.ID, actor.Username, "server_move_requested", inst.Slug, move.Destination, remoteIP(r))
	background = true
	// Release the global directory lock before the long copy so other
	// servers can move/duplicate in parallel (disk work stays bounded
	// to two by workSlot; this server stays locked until done).
	releases = releases[1:]
	linkLock()
	go func() {
		defer release()
		a.runServerMove(move, updated)
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"operation_id": op.ID, "operation": op})
}

func (a *App) prepareServerMove(inst *instance.Instance, directoryID int64) (serverMove, *instance.Instance, error) {
	var move serverMove
	if _, err := os.Lstat(config.ServerRuntimePath(a.Home, inst.ID, serverMoveSuffix)); !errors.Is(err, os.ErrNotExist) {
		return move, nil, errors.New("this server has an unfinished move")
	}
	for _, check := range []func(*instance.Instance) error{a.checkStorage, a.checkDirectoryOwnership} {
		if err := check(inst); err != nil {
			return move, nil, err
		}
	}
	source, err := filepath.EvalSymlinks(inst.AbsoluteDir(a.Home))
	if err != nil {
		return move, nil, err
	}
	if source != inst.AbsoluteDir(a.Home) {
		return move, nil, errors.New("the server folder must use its real path before it can be moved")
	}
	if len(minecraft.FindRunningJavaIn(source)) != 0 {
		return move, nil, errors.New("stop the Java process using this folder before moving the server")
	}
	if err := checkMoveMounts(source); err != nil {
		return move, nil, err
	}

	updated := *inst
	updated.ExternalDirectory = directoryID != 0
	updated.ServerDirectoryID = directoryID
	if directoryID == 0 {
		updated.ServerDirectory = instance.DirectoryFor(inst.ServerType, inst.Slug)
		if err := os.MkdirAll(filepath.Dir(updated.AbsoluteDir(a.Home)), 0o750); err != nil {
			return move, nil, err
		}
	} else {
		var dir linkedDirectory
		if err := dir.scan(a.DB.QueryRow("SELECT "+directoryColumns+" FROM server_directories WHERE id=? AND linked=1", directoryID)); err != nil {
			return move, nil, errors.New("linked directory not found")
		}
		if err := a.checkLinkedRoot(dir); err != nil {
			return move, nil, err
		}
		updated.ServerDirectory = filepath.Join(dir.Path, inst.Slug)
	}
	path := updated.AbsoluteDir(a.Home)
	if path == source || (directoryID != 0 && inst.ServerDirectoryID == directoryID) {
		return move, nil, errors.New("this server is already in the selected directory")
	}
	destination, err := a.validateCustomServerDirectory(path)
	if err != nil {
		return move, nil, err
	}
	if destination != path {
		return move, nil, errors.New("the destination directory path changed")
	}
	move = serverMove{InstanceID: inst.ID, Source: source, Destination: destination}
	move.SourceIdentity, err = moveIdentity(source)
	if err != nil {
		return move, nil, err
	}
	move.SourceMount, err = mountFor(filepath.Dir(source))
	if err != nil {
		return move, nil, err
	}
	move.TargetMount, err = mountFor(filepath.Dir(destination))
	return move, &updated, err
}

func (a *App) runServerMove(move serverMove, updated *instance.Instance) {
	if err := a.saveServerMove(move); err != nil {
		a.Operations.Finish(move.OperationID, operations.StageFailed, err.Error())
		return
	}
	a.Operations.SetStage(move.OperationID, operations.StagePreparingMove, "Preparing server transfer")
	err := a.relocateServerDirectory(&move, updated)
	// Resolve interrupted or failed moves using the persisted server path.
	recoveryErr := a.finishServerMove(move)
	if err != nil {
		a.Operations.Finish(move.OperationID, operations.StageFailed, errors.Join(err, recoveryErr).Error())
		return
	}
	if recoveryErr != nil {
		a.Logf("Server move %s completed with cleanup pending: %v", move.OperationID, recoveryErr)
	}
	a.Operations.Finish(move.OperationID, operations.StageCompleted, "")
	a.Hub.Broadcast("servers", "directories_changed", map[string]int64{"instance_id": move.InstanceID})
}

func (a *App) relocateServerDirectory(move *serverMove, updated *instance.Instance) error {
	sourceParent, destinationParent := filepath.Dir(move.Source), filepath.Dir(move.Destination)
	if err := verifyMoveMount(sourceParent, move.SourceMount); err != nil {
		return err
	}
	if err := verifyMoveMount(destinationParent, move.TargetMount); err != nil {
		return err
	}
	if identity, err := moveIdentity(move.Source); err != nil || identity != move.SourceIdentity {
		return errors.New("the source folder changed")
	}
	if _, err := a.validateCustomServerDirectory(move.Destination); err != nil {
		return err
	}
	if err := checkMoveMounts(move.Source); err != nil {
		return err
	}
	if err := renameMoveDirectory(move.Source, move.Destination); errors.Is(err, syscall.EXDEV) {
		if err := a.copyServerForMove(move); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else {
		a.Operations.SetStage(move.OperationID, operations.StageFinalizingMove, "Updating the server location")
	}
	if err := syncMoveDirectory(sourceParent, false); err != nil {
		return err
	}
	if err := syncMoveDirectory(destinationParent, false); err != nil {
		return err
	}
	if err := a.recordMount(updated); err != nil {
		return err
	}
	return a.Instances.SetDirectory(updated)
}

func (a *App) copyServerForMove(move *serverMove) error {
	a.Operations.SetStage(move.OperationID, operations.StagePreparingMove, "Calculating transfer size")
	slot, err := a.workSlot(context.Background())
	if err != nil {
		return err
	}
	defer slot()
	var size int64
	if err := filepath.WalkDir(move.Source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return err
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("cannot copy special file %s", path)
		}
		info, err := entry.Info()
		if err == nil {
			size += info.Size()
		}
		return err
	}); err != nil {
		return err
	}
	parent := filepath.Dir(move.Destination)
	if err := files.CheckSpace(parent, size, a.Cfg.FreeSpaceReserveMB<<20); err != nil {
		return err
	}
	if err := os.Mkdir(move.stage(), 0o700); err != nil {
		return err
	}
	a.Operations.Progress(move.OperationID, 0, size)
	a.Operations.SetStage(move.OperationID, operations.StageCopyingMove, "Copying server files")
	var copied int64
	lastUpdate := time.Now()
	err = files.StageIntoEmpty(context.Background(), move.Source, move.stage(), a.archiveLimits(), func(written int64) {
		copied = written
		now := time.Now()
		if now.Sub(lastUpdate) >= 500*time.Millisecond {
			a.Operations.Progress(move.OperationID, copied, size)
			lastUpdate = now
		}
	}, nil)
	a.Operations.Progress(move.OperationID, copied, size)
	if err != nil {
		return err
	}
	a.Operations.SetStage(move.OperationID, operations.StageFinalizingMove, "Saving files and updating the server location")
	info, err := os.Stat(move.Source)
	if err != nil {
		return err
	}
	if err := os.Chmod(move.stage(), info.Mode().Perm()); err != nil {
		return err
	}
	if err := syncMoveDirectory(move.stage(), true); err != nil {
		return err
	}
	move.CopyIdentity, err = moveIdentity(move.stage())
	if err != nil {
		return err
	}
	if err := a.saveServerMove(*move); err != nil {
		return err
	}
	if err := verifyMoveMount(filepath.Dir(move.Source), move.SourceMount); err != nil {
		return err
	}
	if err := verifyMoveMount(parent, move.TargetMount); err != nil {
		return err
	}
	if err := checkMoveMounts(move.Source); err != nil {
		return err
	}
	if !moveMatches(move.Source, move.SourceIdentity) {
		return errors.New("the source folder changed")
	}
	if _, err := a.validateCustomServerDirectory(move.Destination); err != nil {
		return err
	}
	if err := renameMoveDirectory(move.stage(), move.Destination); err != nil {
		return err
	}
	return renameMoveDirectory(move.Source, move.retired())
}

func moveMatches(path string, expected moveDirectoryIdentity) bool {
	identity, err := moveIdentity(path)
	return err == nil && identity == expected
}

// Before committing the database row the source is authoritative. After
// commit the destination is authoritative and any retired copy may be removed.
func (a *App) finishServerMove(move serverMove) error {
	inst, err := a.Instances.ByID(move.InstanceID)
	if err != nil {
		return err
	}
	if err := verifyMoveMount(filepath.Dir(move.Source), move.SourceMount); err != nil {
		return err
	}
	if err := verifyMoveMount(filepath.Dir(move.Destination), move.TargetMount); err != nil {
		return err
	}
	if inst.AbsoluteDir(a.Home) == move.Destination {
		if !moveMatches(move.Destination, move.SourceIdentity) && !moveMatches(move.Destination, move.CopyIdentity) {
			return errors.New("the moved server folder is unavailable")
		}
		if moveMatches(move.retired(), move.SourceIdentity) {
			if err := checkMoveMounts(move.retired()); err != nil {
				return err
			}
			if err := os.RemoveAll(move.retired()); err != nil {
				return err
			}
		}
	} else if inst.AbsoluteDir(a.Home) == move.Source {
		switch {
		case moveMatches(move.Source, move.SourceIdentity):
		case moveMatches(move.retired(), move.SourceIdentity):
			if err := renameMoveDirectory(move.retired(), move.Source); err != nil {
				return err
			}
		case moveMatches(move.Destination, move.SourceIdentity):
			if err := renameMoveDirectory(move.Destination, move.Source); err != nil {
				return err
			}
		default:
			return errors.New("could not locate the original server folder to recover the move")
		}
		if err := a.recordMount(inst); err != nil {
			return err
		}
		if moveMatches(move.Destination, move.CopyIdentity) {
			if err := checkMoveMounts(move.Destination); err != nil {
				return err
			}
			if err := os.RemoveAll(move.Destination); err != nil {
				return err
			}
		}
	} else {
		return errors.New("the server directory changed during the move")
	}
	if err := checkMoveMounts(move.stage()); err != nil {
		return err
	}
	if err := os.RemoveAll(move.stage()); err != nil {
		return err
	}
	for _, dir := range []string{filepath.Dir(move.Source), filepath.Dir(move.Destination)} {
		if err := syncMoveDirectory(dir, false); err != nil {
			return err
		}
	}
	return os.Remove(config.ServerRuntimePath(a.Home, move.InstanceID, serverMoveSuffix))
}

func (a *App) pendingServerMoves() []serverMove {
	paths, _ := filepath.Glob(filepath.Join(a.Home, config.DirRuntime, "*"+serverMoveSuffix))
	var moves []serverMove
	for _, path := range paths {
		var move serverMove
		data, err := os.ReadFile(path)
		if err == nil && json.Unmarshal(data, &move) == nil {
			moves = append(moves, move)
		}
	}
	return moves
}

func (a *App) recoverServerMoves() {
	release, err := operations.RuntimeLock(a.Home, 0, ".link.lock")
	if err != nil {
		a.Logf("Server move recovery: %v", err)
		return
	}
	defer release()
	for _, move := range a.pendingServerMoves() {
		if err := a.recoverServerMove(move); err != nil {
			a.Logf("Server move %s recovery: %v", move.OperationID, err)
		} else if inst, err := a.Instances.ByID(move.InstanceID); err == nil && inst.AbsoluteDir(a.Home) == move.Destination {
			a.Operations.Finish(move.OperationID, operations.StageCompleted, "")
		}
	}
}

func (a *App) recoverServerMove(move serverMove) error {
	release, err := operations.ServerLock(a.Home, move.InstanceID)
	if err != nil {
		return err
	}
	defer release()
	offline, err := a.lockOfflineRecovery(move.InstanceID)
	if err != nil {
		return err
	}
	defer offline()
	return a.finishServerMove(move)
}

package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/instance"
)

var errHytaleBackupSupervisor = errors.New("stop and start Hytale once to enable online world backups")

// hytaleSnapshot asks the game to flush and zip the universe. Never substitute
// a previous ZIP or live RocksDB files if either command fails.
func (a *App) hytaleSnapshot(ctx context.Context, r *Runner, inst *instance.Instance) (string, func(), error) {
	dir := config.ServerRuntimePath(a.Home, inst.ID, ".hytale-backups")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", nil, err
	}
	old := make(map[string]bool)
	for _, entry := range entries {
		old[entry.Name()] = true
	}
	p, err := r.profile()
	if err != nil {
		return "", nil, err
	}
	if err := r.request("command", p.Save, "Finished saving all worlds", 47*time.Second); err != nil {
		return "", nil, err
	}
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	if err := r.request("command", "backup", "Backup completed!", 10*time.Minute+2*time.Second); err != nil {
		return "", nil, err
	}
	entries, err = os.ReadDir(dir)
	if err != nil {
		return "", nil, err
	}
	var src string
	for _, entry := range entries {
		if old[entry.Name()] || !strings.HasSuffix(entry.Name(), ".zip") || !entry.Type().IsRegular() {
			continue
		}
		if src != "" {
			return "", nil, errors.New("multiple Hytale snapshots appeared, retry the backup")
		}
		src = filepath.Join(dir, entry.Name())
	}
	if src == "" {
		return "", nil, errors.New("Hytale did not produce a new world snapshot")
	}
	tmp, err := os.MkdirTemp(filepath.Join(a.Home, config.DirStaging), "hytale-universe-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = files.RemoveTree(tmp) }
	limits := files.Limits{MaxBytes: a.Cfg.MaxArchiveBytes, MaxFiles: a.Cfg.MaxArchiveFiles, FreeSpaceReserve: a.Cfg.FreeSpaceReserveMB << 20}
	if err := files.ExtractContext(ctx, src, tmp, limits, nil); err != nil {
		cleanup()
		return "", nil, err
	}
	if worlds, err := os.ReadDir(filepath.Join(tmp, "worlds")); err != nil || len(worlds) == 0 {
		cleanup()
		return "", nil, errors.New("Hytale snapshot contains no worlds")
	}
	return tmp, func() { cleanup(); _ = os.Remove(src) }, nil
}

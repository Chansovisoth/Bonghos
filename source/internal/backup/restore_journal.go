package backup

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/instance"
)

const restoreWorkDir = ".bonghos-restore"

type restoreEntry struct {
	Name        string
	HadOriginal bool
	// RemoveOnly marks a live scope entry a replacement-restore removes
	// because the archive does not contain it. Rollback restores it from
	// the original tree exactly like a replaced entry.
	RemoveOnly bool
}

type restoreJournal struct {
	Root, Work string
	Inode      uint64
	Entries    []restoreEntry
	Committed  bool
}

func saveRestoreJournal(path string, j restoreJournal) error {
	data, err := json.Marshal(j)
	if err != nil {
		return err
	}
	return config.AtomicWrite(path, data, 0o600)
}

// IsRestoreWorkspace reports whether a path component is reserved for restoring backups.
func IsRestoreWorkspace(name string) bool {
	return name == restoreWorkDir || strings.HasPrefix(name, restoreWorkDir+"-")
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return host.SyncDir(dir, false)
}

// RecoverRestore uses only journals created by the control plane. Game
// storage contains the payload and rollback data for same-volume renames.
func (m *Manager) RecoverRestore(target *instance.Instance) error {
	path := config.ServerRuntimePath(m.Home, target.ID, ".restore.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var journal restoreJournal
	if err := json.Unmarshal(data, &journal); err != nil {
		return err
	}
	root, err := filepath.EvalSymlinks(target.AbsoluteDir(m.Home))
	if err != nil {
		return err
	}
	info, err := os.Stat(root)
	if err != nil {
		return err
	}
	_, ino, err := host.Identity(root, info)
	if err != nil {
		return err
	}
	if !info.IsDir() || root != journal.Root || ino != journal.Inode ||
		!strings.HasPrefix(journal.Work, restoreWorkDir+"-") || filepath.Base(journal.Work) != journal.Work {
		return errors.New("restore staging is on a different server volume or path")
	}
	work := filepath.Join(root, journal.Work)
	if info, err := os.Lstat(work); err == nil && info.IsDir() {
		original, err := os.Lstat(filepath.Join(work, "original"))
		if !journal.Committed && (err != nil || !original.IsDir()) {
			return errors.New("restore rollback directory is missing or invalid")
		}
	} else if !journal.Committed || !errors.Is(err, os.ErrNotExist) {
		return errors.New("restore staging directory is missing or invalid")
	}
	if !journal.Committed {
		if err := rollbackRestore(root, work, journal.Entries, target.ServerType == game.Terraria); err != nil {
			return err
		}
		journal.Committed = true
		if err := saveRestoreJournal(path, journal); err != nil {
			return err
		}
		if err := syncDirectory(filepath.Dir(path)); err != nil {
			return err
		}
	}
	if err := files.RemoveTree(work); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(path))
}

func terrariaSaveName(name string) bool {
	if strings.HasSuffix(name, ".wld") {
		return true
	}
	_, suffix, ok := strings.Cut(name, ".wld.bak")
	return ok && strings.Trim(suffix, "0123456789") == ""
}

// Terraria can store worlds and ban lists below custom directories.
// Validate every ancestor before creating, replacing or rolling back files.
func ensureRestoreParent(root, name string, allowCreate bool) error {
	if !filepath.IsLocal(name) || filepath.Clean(name) != name || name == "." {
		return errors.New("invalid restore journal entry")
	}
	parent := root
	parts := strings.Split(name, string(filepath.Separator))
	if IsRestoreWorkspace(parts[0]) {
		return errors.New("reserved restore path")
	}
	for _, part := range parts[:len(parts)-1] {
		parent = filepath.Join(parent, part)
		info, err := os.Lstat(parent)
		if allowCreate && errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(parent, 0750); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return errors.New("restore entry parent must be a directory without symbolic links")
		}
	}
	return nil
}

func createStagedRestoreParent(root, name string) error {
	if filepath.Dir(name) == "Server" {
		if err := os.Mkdir(filepath.Join(root, "Server"), 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	}
	return ensureRestoreParent(root, name, false)
}

func syncRestoreDirectories(root string, entries []restoreEntry) error {
	if err := syncDirectory(root); err != nil {
		return err
	}
	synced := map[string]bool{}
	for _, entry := range entries {
		parent := filepath.Dir(entry.Name)
		for parent != "." && !synced[parent] {
			if err := syncDirectory(filepath.Join(root, parent)); err != nil {
				return err
			}
			synced[parent] = true
			parent = filepath.Dir(parent)
		}
	}
	return nil
}

func rollbackRestore(root, work string, entries []restoreEntry, terraria bool) error {
	original := filepath.Join(work, "original")
	for _, entry := range entries {
		if dir := filepath.Dir(entry.Name); dir != "." && dir != "Server" && dir != "worlds" && !terraria {
			return errors.New("invalid nested restore journal entry")
		}
		if err := ensureRestoreParent(root, entry.Name, false); err != nil {
			return err
		}
		if err := ensureRestoreParent(original, entry.Name, false); err != nil {
			return err
		}
	}
	for _, entry := range entries {
		dest := filepath.Join(root, entry.Name)
		if !entry.HadOriginal {
			if err := files.RemoveTree(dest); err != nil {
				return err
			}
			continue
		}
		old := filepath.Join(original, entry.Name)
		if _, err := os.Lstat(old); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		if err := files.RemoveTree(dest); err != nil {
			return err
		}
		if err := os.Rename(old, dest); err != nil {
			return err
		}
	}
	return errors.Join(syncRestoreDirectories(root, entries), syncRestoreDirectories(original, entries))
}

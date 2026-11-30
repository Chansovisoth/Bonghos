package backup

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/instance"
)

const restoreWorkDir = ".bonghos-restore"

type restoreEntry struct {
	Name        string
	HadOriginal bool
}

type restoreJournal struct {
	Root, Work string
	Inode      uint64
	Entries    []restoreEntry
	Committed  bool
}

func inode(info os.FileInfo) uint64 { return info.Sys().(*syscall.Stat_t).Ino }

func saveRestoreJournal(path string, j restoreJournal) error {
	data, err := json.Marshal(j)
	if err != nil {
		return err
	}
	return config.AtomicWrite(path, data, 0o600)
}

func restoreReserved(name string) bool {
	return name == restoreWorkDir || strings.HasPrefix(name, restoreWorkDir+"-")
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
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
	if !info.IsDir() || root != journal.Root || inode(info) != journal.Inode ||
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
		if err := rollbackRestore(root, work, journal.Entries); err != nil {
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
	if err := os.RemoveAll(work); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(path))
}

// Restore names are either top-level entries or scoped Hytale state in
// Server/. A symlink can be replaced as an entry but cannot be its parent.
func checkRestoreParent(root, name string) error {
	base := filepath.Base(name)
	parent := filepath.Dir(name)
	if name == "" || base == "." || base == ".." || restoreReserved(base) ||
		filepath.Clean(name) != name || (parent != "." && parent != "Server") {
		return errors.New("invalid restore journal entry")
	}
	info, err := os.Lstat(filepath.Join(root, parent))
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("restore entry parent must be a directory")
	}
	return nil
}

func createStagedRestoreParent(root, name string) error {
	if filepath.Dir(name) == "Server" {
		if err := os.Mkdir(filepath.Join(root, "Server"), 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	}
	return checkRestoreParent(root, name)
}

func syncRestoreDirectories(root string, entries []restoreEntry) error {
	if err := syncDirectory(root); err != nil {
		return err
	}
	for _, entry := range entries {
		if filepath.Dir(entry.Name) == "Server" {
			return syncDirectory(filepath.Join(root, "Server"))
		}
	}
	return nil
}

func rollbackRestore(root, work string, entries []restoreEntry) error {
	original := filepath.Join(work, "original")
	for _, entry := range entries {
		if err := checkRestoreParent(root, entry.Name); err != nil {
			return err
		}
		if err := checkRestoreParent(original, entry.Name); err != nil {
			return err
		}
	}
	for _, entry := range entries {
		dest := filepath.Join(root, entry.Name)
		if !entry.HadOriginal {
			if err := os.RemoveAll(dest); err != nil {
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
		if err := os.RemoveAll(dest); err != nil {
			return err
		}
		if err := os.Rename(old, dest); err != nil {
			return err
		}
	}
	return errors.Join(syncRestoreDirectories(root, entries), syncRestoreDirectories(original, entries))
}

package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/sys/unix"
)

const HytaleUpdateExitCode = 8
const hytaleStaging = "updater/staging"
const hytaleUpdateJournal = "updater/.bonghos-apply.json"
const hytaleLicenses = "Server/Licenses"

var hytaleUpdateFiles = []string{
	"Assets.zip", "Server/HytaleServer.jar", "Server/HytaleServer.aot", "Server/HytaleServer.aot.config",
	"start.sh", "start.bat", hytaleLicenses,
}

// Native updating requires the official nested server layout.
func HytaleUpdateLayout(root string) bool {
	profile, _ := Lookup(Hytale)
	if profile.RuntimeDirectory(root) != filepath.Join(root, "Server") {
		return false
	}
	for _, name := range []string{"Server/HytaleServer.jar", "Assets.zip", "start.sh"} {
		info, err := os.Lstat(filepath.Join(root, name))
		if err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}

func HytaleStagedVersion(root string) string {
	stage := filepath.Join(root, hytaleStaging)
	if _, err := regular(root, filepath.Join(hytaleStaging, "Assets.zip")); err != nil {
		return ""
	}
	if _, err := regular(root, filepath.Join(hytaleStaging, "Server/HytaleServer.jar")); err != nil {
		return ""
	}
	return HytaleVersion(stage)
}

type hytaleUpdateFile struct {
	Name string
	Dev  uint64
	Ino  uint64
}

func hytaleFileIdentity(root *os.Root, path string, directory bool) (uint64, uint64, error) {
	info, err := root.Lstat(path)
	if err != nil {
		return 0, 0, err
	}
	if directory && !info.IsDir() {
		return 0, 0, fmt.Errorf("%s must be a real directory", path)
	}
	if !directory && (!info.Mode().IsRegular() || info.Size() == 0) {
		return 0, 0, fmt.Errorf("%s must be a nonempty regular file", path)
	}
	var stat unix.Stat_t
	file, err := root.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return 0, 0, err
	}
	defer file.Close()
	if err := unix.Fstat(int(file.Fd()), &stat); err != nil {
		return 0, 0, err
	}
	return stat.Dev, stat.Ino, nil
}

// ApplyHytaleUpdate is called under the supervisor launch lock. A new
// installation requires Hytale's update shutdown. A journal left by an
// interrupted installation is always finished before another launch.
func ApplyHytaleUpdate(dir string, confirmed bool) (bool, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false, err
	}
	defer root.Close()
	journal, err := root.OpenFile(hytaleUpdateJournal, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	var files []hytaleUpdateFile
	switch {
	case err == nil:
		data, readErr := io.ReadAll(io.LimitReader(journal, 8192))
		journal.Close()
		if readErr != nil {
			return false, readErr
		}
		if err := json.Unmarshal(data, &files); err != nil || len(files) < 2 {
			return false, errors.New("invalid Hytale update journal")
		}
	case !errors.Is(err, fs.ErrNotExist):
		return false, err
	case !confirmed:
		return false, nil
	default:
		if !HytaleUpdateLayout(dir) || HytaleStagedVersion(dir) == "" {
			return false, errors.New("Hytale did not stage a complete update")
		}
		for _, name := range []string{"Server", "updater", hytaleStaging, hytaleStaging + "/Server"} {
			info, err := root.Lstat(name)
			if err != nil || !info.IsDir() {
				return false, fmt.Errorf("Hytale update requires a real %s directory", name)
			}
		}
		for i, name := range hytaleUpdateFiles {
			dev, ino, err := hytaleFileIdentity(root, filepath.Join(hytaleStaging, name), name == hytaleLicenses)
			if i >= 2 && errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return false, err
			}
			parent, err := root.Open(filepath.Dir(name))
			if err != nil {
				return false, err
			}
			var stat unix.Stat_t
			err = unix.Fstat(int(parent.Fd()), &stat)
			parent.Close()
			if err != nil || dev != stat.Dev {
				return false, fmt.Errorf("Hytale update file %s is on a different filesystem", name)
			}
			files = append(files, hytaleUpdateFile{Name: name, Dev: dev, Ino: ino})
		}
		data, err := json.Marshal(files)
		if err != nil {
			return false, err
		}
		temp, err := os.CreateTemp(filepath.Join(dir, "updater"), ".bonghos-update-*")
		if err != nil {
			return false, err
		}
		defer os.Remove(temp.Name())
		_, writeErr := temp.Write(data)
		if err := errors.Join(writeErr, temp.Sync(), temp.Close()); err != nil {
			return false, err
		}
		if err := root.Rename(filepath.Join("updater", filepath.Base(temp.Name())), hytaleUpdateJournal); err != nil {
			return false, err
		}
		if err := syncHytaleDirectory(root, "updater"); err != nil {
			return false, err
		}
	}
	for _, file := range files {
		if !slices.Contains(hytaleUpdateFiles, file.Name) {
			return false, errors.New("unknown file in Hytale update journal")
		}
		source := filepath.Join(hytaleStaging, file.Name)
		directory := file.Name == hytaleLicenses
		// The target may already contain this inode after a restart, including
		// when the previous Licenses directory was exchanged into staging.
		targetDev, targetIno, targetErr := hytaleFileIdentity(root, file.Name, directory)
		if targetErr == nil && targetDev == file.Dev && targetIno == file.Ino {
			continue
		}
		dev, ino, err := hytaleFileIdentity(root, source, directory)
		if err != nil || dev != file.Dev || ino != file.Ino {
			return false, fmt.Errorf("staged Hytale update file %s changed", file.Name)
		}
		if err := publishHytaleFile(root, source, file.Name, directory, targetErr); err != nil {
			return false, err
		}
		for _, parent := range []string{filepath.Dir(file.Name), filepath.Dir(source)} {
			if err := syncHytaleDirectory(root, parent); err != nil {
				return false, err
			}
		}
	}
	// Hytale keeps its own backup and any unrecognized staging contents.
	if err := root.Remove(hytaleStaging + "/Server"); err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, unix.ENOTEMPTY) {
		return false, err
	}
	if err := root.Remove(hytaleStaging); errors.Is(err, unix.ENOTEMPTY) {
		remainder, err := os.MkdirTemp(filepath.Join(dir, "updater"), ".bonghos-applied-*")
		if err != nil {
			return false, err
		}
		target := filepath.Join("updater", filepath.Base(remainder), "staging")
		if err := root.Rename(hytaleStaging, target); err != nil {
			return false, err
		}
		if err := syncHytaleDirectory(root, filepath.Dir(target)); err != nil {
			return false, err
		}
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if err := root.Remove(hytaleUpdateJournal); err != nil {
		return false, err
	}
	return true, syncHytaleDirectory(root, "updater")
}

func publishHytaleFile(root *os.Root, source, target string, directory bool, targetErr error) error {
	if !directory || errors.Is(targetErr, fs.ErrNotExist) {
		return root.Rename(source, target)
	}
	if targetErr != nil {
		return targetErr
	}
	from, err := root.Open(filepath.Dir(source))
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := root.Open(filepath.Dir(target))
	if err != nil {
		return err
	}
	defer to.Close()
	return unix.Renameat2(int(from.Fd()), filepath.Base(source), int(to.Fd()), filepath.Base(target), unix.RENAME_EXCHANGE)
}

func syncHytaleDirectory(root *os.Root, name string) error {
	dir, err := root.Open(name)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

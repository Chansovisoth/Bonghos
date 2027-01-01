package minecraft

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/security"
)

// SaveHoldFile is one entry of the BDS `save query` file list: a path
// relative to worlds/ and the exact length the copy must be truncated
// to. The server keeps writing during the copy; bytes past Length are
// not part of the consistent snapshot.
type SaveHoldFile struct {
	Path   string
	Length int64
}

const (
	saveQueryReady       = "Data saved. Files are now ready to be copied."
	saveQueryNotComplete = "A previous save has not been completed."
)

// ParseSaveQueryLines parses console lines after `save query`. Ready
// is false while BDS is still preparing. A ready answer without a
// parseable file list is an error, never an empty snapshot.
func ParseSaveQueryLines(lines []string) ([]SaveHoldFile, bool, error) {
	for i, line := range lines {
		if strings.Contains(line, saveQueryNotComplete) {
			return nil, false, nil
		}
		if !strings.Contains(line, saveQueryReady) {
			continue
		}
		// The file list follows on the next non-empty line(s).
		var listText string
		for _, next := range lines[i+1:] {
			next = strings.TrimSpace(next)
			if next == "" {
				continue
			}
			listText = next
			break
		}
		if listText == "" {
			return nil, false, errors.New("save query reported ready but returned no file list")
		}
		var files []SaveHoldFile
		for _, entry := range strings.Split(listText, ",") {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			colon := strings.LastIndex(entry, ":")
			if colon <= 0 {
				return nil, false, fmt.Errorf("save query file list entry %q has no length", entry)
			}
			path := strings.TrimSpace(entry[:colon])
			length, err := strconv.ParseInt(strings.TrimSpace(entry[colon+1:]), 10, 64)
			if err != nil || length < 0 {
				return nil, false, fmt.Errorf("save query file list entry %q has an invalid length", entry)
			}
			clean := filepath.ToSlash(filepath.Clean(path))
			if clean != path || strings.HasPrefix(clean, "../") || clean == ".." ||
				filepath.IsAbs(path) || strings.HasPrefix(path, "/") {
				return nil, false, fmt.Errorf("save query file list path %q is not a safe relative path", path)
			}
			files = append(files, SaveHoldFile{Path: clean, Length: length})
		}
		if len(files) == 0 {
			return nil, false, errors.New("save query reported ready but returned an empty file list")
		}
		return files, true, nil
	}
	return nil, false, nil
}

// CopySaveHoldSnapshot copies exactly the listed files from
// <serverDir>/worlds into <destDir>/worlds, truncating each copy to
// its listed length. A source that has shrunk below the listed length
// (or ends early while copying) is detected and fails the snapshot:
// archiving it would produce a world BDS cannot load.
func CopySaveHoldSnapshot(serverDir, destDir, level string, files []SaveHoldFile) error {
	if len(files) == 0 {
		return errors.New("save query returned no files to copy")
	}
	worldsRoot := filepath.Join(serverDir, "worlds")
	for _, file := range files {
		parts := strings.Split(file.Path, "/")
		if len(parts) < 2 || parts[0] != level {
			return fmt.Errorf("save query listed %q, which is not in the current world %q", file.Path, level)
		}
		source, err := security.OpenRegular(worldsRoot, file.Path)
		if err != nil {
			return fmt.Errorf("save-hold copy of %s: %w", file.Path, err)
		}
		info, err := source.Stat()
		if err != nil {
			source.Close()
			return err
		}
		if info.Size() < file.Length {
			source.Close()
			return fmt.Errorf("save-hold copy of %s would be truncated: file is %d bytes but save query listed %d; the snapshot is invalid, retry the backup", file.Path, info.Size(), file.Length)
		}
		destPath := filepath.Join(destDir, "worlds", filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(destPath), 0o750); err != nil {
			source.Close()
			return err
		}
		dest, err := os.OpenFile(destPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
		if err != nil {
			source.Close()
			return err
		}
		copied, copyErr := io.CopyN(dest, source, file.Length)
		source.Close()
		if copyErr != nil || copied != file.Length {
			dest.Close()
			os.Remove(destPath)
			return fmt.Errorf("save-hold copy of %s was truncated while copying (%d of %d bytes); the snapshot is invalid, retry the backup", file.Path, copied, file.Length)
		}
		if err := dest.Sync(); err != nil {
			dest.Close()
			return err
		}
		if err := dest.Close(); err != nil {
			return err
		}
		stat, err := os.Stat(destPath)
		if err != nil || stat.Size() != file.Length {
			return fmt.Errorf("save-hold copy of %s has the wrong length after copying; the snapshot is invalid, retry the backup", file.Path)
		}
	}
	return nil
}

// CopyInactiveBedrockWorlds copies every worlds/ entry except the
// active level into destDir/worlds. Inactive levels are not loaded by
// BDS, so a plain copy is consistent; without this an online backup
// silently contained only the active level while claiming to be a
// world or full backup. Symlinks and special files are skipped, as
// in the backup archiver, and reads go through OpenRegular so a
// swapped symlink cannot pull files from outside worlds/.
func remainingBytes(maxBytes, copied int64) int64 {
	if maxBytes <= 0 {
		return -1
	}
	return maxBytes - copied
}

func CopyInactiveBedrockWorlds(ctx context.Context, serverDir, destDir, activeLevel string, maxBytes int64) error {
	var copied int64
	dirModes := map[string]os.FileMode{}
	defer func() {
		dirs := make([]string, 0, len(dirModes))
		for dir := range dirModes {
			dirs = append(dirs, dir)
		}
		sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
		for _, dir := range dirs {
			_ = os.Chmod(dir, dirModes[dir])
		}
	}()
	worldsRoot := filepath.Join(serverDir, "worlds")
	entries, err := os.ReadDir(worldsRoot)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == activeLevel {
			continue
		}
		src := filepath.Join(worldsRoot, entry.Name())
		dst := filepath.Join(destDir, "worlds", entry.Name())
		info, err := os.Lstat(src)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || (!info.IsDir() && !info.Mode().IsRegular()) {
			continue
		}
		if info.Mode().IsRegular() {
			n, err := copyInactiveFile(ctx, worldsRoot, entry.Name(), dst, info.Mode(), remainingBytes(maxBytes, copied))
			copied += n
			if err != nil {
				return err
			}
			if maxBytes > 0 && copied > maxBytes {
				return fmt.Errorf("inactive worlds exceed the backup size limit (%d bytes)", maxBytes)
			}
			continue
		}
		err = filepath.Walk(src, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if maxBytes > 0 && copied > maxBytes {
				return fmt.Errorf("inactive worlds exceed the backup size limit (%d bytes)", maxBytes)
			}
			rel, err := filepath.Rel(worldsRoot, path)
			if err != nil {
				return err
			}
			target := filepath.Join(destDir, "worlds", rel)
			switch {
			case info.IsDir():
				dirModes[target] = info.Mode().Perm() & 0o755
				return os.MkdirAll(target, 0o700)
			case info.Mode().IsRegular():
				n, err := copyInactiveFile(ctx, worldsRoot, rel, target, info.Mode(), remainingBytes(maxBytes, copied))
				copied += n
				return err
			default:
				return nil // symlinks and special files are not archived
			}
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func copyInactiveFile(ctx context.Context, worldsRoot, rel, dst string, mode os.FileMode, remaining int64) (int64, error) {
	source, err := security.OpenRegular(worldsRoot, filepath.ToSlash(rel))
	if err != nil {
		return 0, fmt.Errorf("inactive world copy of %s: %w", rel, err)
	}
	defer source.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return 0, err
	}
	perm := mode.Perm() & 0o755
	if perm == 0 {
		perm = 0o640
	}
	dest, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	var reader io.Reader = cancelReader{ctx: ctx, source: source}
	if remaining >= 0 {
		reader = io.LimitReader(reader, remaining+1)
	}
	n, err := io.Copy(dest, reader)
	if err == nil && remaining >= 0 && n > remaining {
		err = fmt.Errorf("inactive worlds exceed the backup size limit")
	}
	if err != nil {
		dest.Close()
		os.Remove(dst)
		return n, err
	}
	if err := dest.Chmod(perm); err != nil {
		dest.Close()
		return n, err
	}
	if err := dest.Sync(); err != nil {
		dest.Close()
		return n, err
	}
	return n, dest.Close()
}

type cancelReader struct {
	ctx    context.Context
	source io.Reader
}

func (r cancelReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.source.Read(p)
}

package minecraft

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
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

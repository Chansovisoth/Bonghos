package security

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// OpenRegular resolves a relative file below root and opens its resolved
// location using directory descriptors. A changed link cannot redirect the
// open, and a FIFO cannot block a request before the regular-file check.
func OpenRegular(root, relative string) (*os.File, error) {
	return OpenRegularChecked(root, relative, nil)
}

func ReadRegular(root, relative string, limit int64) ([]byte, error) {
	return ReadRegularChecked(root, relative, limit, nil)
}

// ReadRegularChecked is ReadRegular with OpenRegularChecked's
// resolved-target classification.
func ReadRegularChecked(root, relative string, limit int64, allow func(resolved string) bool) ([]byte, error) {
	file, err := OpenRegularChecked(root, relative, allow)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if limit <= 0 {
		return io.ReadAll(file)
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeds the %d byte read limit", limit)
	}
	return data, nil
}

// ErrSecretPath is returned by OpenRegularChecked when the resolved
// target classifies secret-bearing for the caller.
var ErrSecretPath = errors.New("path contains secrets")

// OpenRegularChecked is OpenRegular with classification of the
// symlink-resolved target before opening: allow receives the resolved
// absolute path and may refuse it. Checking the resolved path here,
// rather than the supplied name in the caller, closes the swap race
// where an entry is replaced by a symlink to a secret file between a
// caller's walk and the open.
func OpenRegularChecked(root, relative string, allow func(resolved string) bool) (*os.File, error) {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	path, err := SafeJoin(root, relative)
	if err != nil {
		return nil, err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	if !WithinRoot(root, path) {
		return nil, ErrPathEscape
	}
	if allow != nil && !allow(path) {
		return nil, ErrSecretPath
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return nil, err
	}
	if rel == "." {
		return nil, errors.New("expected a regular file")
	}
	file, err := openResolved(root, rel, path)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		if err != nil {
			return nil, err
		}
		return nil, errors.New("expected a regular file")
	}
	return file, nil
}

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

func ReadRegular(root, relative string, limit int64) ([]byte, error) {
	file, err := OpenRegular(root, relative)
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

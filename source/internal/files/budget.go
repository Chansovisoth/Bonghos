package files

import (
	"io"
	"os"
	"path/filepath"
)

// ReserveWriter checks the destination volume as bytes arrive, including
// compressed output and archive footers. This is a guard, not a filesystem quota.
func ReserveWriter(file *os.File, reserve int64) io.Writer {
	if reserve <= 0 {
		return file
	}
	return reserveWriter{file, filepath.Dir(file.Name()), reserve}
}

type reserveWriter struct {
	file    *os.File
	dir     string
	reserve int64
}

func (w reserveWriter) Write(p []byte) (int, error) {
	if err := CheckSpace(w.dir, int64(len(p)), w.reserve); err != nil {
		return 0, err
	}
	return w.file.Write(p)
}

// Budget counts every entry and the logical size of each regular file.
type Budget struct {
	Limits
	entries, bytes int64
}

func (b *Budget) Add(size int64) error {
	if b.MaxFiles > 0 && b.entries >= b.MaxFiles {
		return ErrTooMany
	}
	if size < 0 || size > 1<<63-1-b.bytes || b.MaxBytes > 0 && size > b.MaxBytes-b.bytes {
		return ErrTooLarge
	}
	b.entries++
	b.bytes += size
	return nil
}

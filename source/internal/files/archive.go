// Package files implements safe archive extraction and constrained file
// management. Every entry path is validated against traversal, absolute
// paths, unsafe links and decompression bombs before touching disk.
package files

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"

	"github.com/klauspost/compress/zstd"

	"github.com/Chansovisoth/Bonghos/internal/host"
)

// Limits bound extraction to protect against decompression bombs.
type Limits struct {
	MaxBytes int64 // total decompressed bytes
	MaxFiles int64
	// FreeSpaceReserve is how many bytes must remain free on the destination
	// filesystem. Extraction stops before consuming it, so a large pack cannot
	// fill the disk the running server depends on. Zero disables the check.
	FreeSpaceReserve int64
}

var (
	ErrTraversal   = errors.New("archive entry escapes destination (path traversal)")
	ErrAbsolute    = errors.New("archive entry uses an absolute path")
	ErrUnsafeLink  = errors.New("archive contains an unsafe link")
	ErrTooLarge    = errors.New("archive exceeds the decompressed size limit")
	ErrTooMany     = errors.New("archive exceeds the file count limit")
	ErrUnsupported = errors.New("unsupported archive format")
)

// DetectFormat sniffs the archive type from magic bytes, falling back to the
// filename. The original filename is never trusted as a directory name.
func DetectFormat(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	head := make([]byte, 8)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	switch {
	case n >= 4 && head[0] == 'P' && head[1] == 'K':
		return "zip", nil
	case n >= 2 && head[0] == 0x1f && head[1] == 0x8b:
		return "tar.gz", nil
	case n >= 6 && string(head[:6]) == "\xfd7zXZ\x00":
		return "tar.xz", nil
	case n >= 4 && head[0] == 0x28 && head[1] == 0xb5 && head[2] == 0x2f && head[3] == 0xfd:
		return "tar.zst", nil
	case n >= 6 && string(head[:6]) == "7z\xbc\xaf\x27\x1c":
		return "7z", nil
	case n >= 7 && string(head[:7]) == "Rar!\x1a\x07\x00",
		n >= 8 && string(head[:8]) == "Rar!\x1a\x07\x01\x00":
		return "rar", nil
	}
	// tar has magic at offset 257
	if _, err := f.Seek(257, io.SeekStart); err == nil {
		magic := make([]byte, 5)
		if _, err := io.ReadFull(f, magic); err == nil && string(magic) == "ustar" {
			return "tar", nil
		}
	}
	// fall back to extension
	name := strings.ToLower(path)
	for ext, format := range map[string]string{
		".zip": "zip", ".tar": "tar", ".tar.gz": "tar.gz", ".tgz": "tar.gz",
		".tar.xz": "tar.xz", ".tar.zst": "tar.zst", ".7z": "7z", ".rar": "rar",
	} {
		if strings.HasSuffix(name, ext) {
			return format, nil
		}
	}
	return "", ErrUnsupported
}

// windowsReservedName reports names Windows reserves on every directory
// (CON, PRN, AUX, NUL, COM1-9, LPT1-9, with any extension), plus the
// characters Windows forbids in file names. Checked on every platform:
// an archive extracted on Linux must not plant names that break, alias a
// device, or become an alternate data stream when the server folder is
// later moved to or restored on Windows.
func windowsReservedName(part string) bool {
	if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
		return true
	}
	if strings.ContainsAny(part, `<>:"|?*`) {
		return true
	}
	for _, r := range part {
		if r < 0x20 {
			return true
		}
	}
	base := part
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	switch strings.ToUpper(base) {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	upper := strings.ToUpper(base)
	return len(upper) == 4 && (strings.HasPrefix(upper, "COM") || strings.HasPrefix(upper, "LPT")) &&
		upper[3] >= '1' && upper[3] <= '9'
}

// safeEntryPath rejects traversal, Windows-reserved names (on Linux too)
// and existing non-directory parents. Staging belongs exclusively to the
// caller for the duration of extraction. Symlink entries are handled by
// the caller: contained links are preserved, escaping links refused
// (see ValidateLink and the archive tests).
func safeEntryPath(dest, name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" {
		return "", ErrTraversal
	}
	if strings.HasPrefix(name, "/") || (len(name) >= 2 && name[1] == ':') {
		return "", ErrAbsolute
	}
	parts := strings.Split(name, "/")
	out := dest
	for i, part := range parts {
		switch part {
		case "..":
			return "", ErrTraversal
		case "", ".":
			continue
		}
		if windowsReservedName(part) {
			return "", ErrTraversal
		}
		if filepath.Separator == '\\' && !filepath.IsLocal(part) {
			return "", ErrTraversal
		}
		out = filepath.Join(out, part)
		if i == len(parts)-1 {
			continue
		}
		info, err := os.Lstat(out)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", ErrUnsafeLink
		}
	}
	return out, nil
}

var ErrDiskSpace = errors.New("not enough free disk space to keep the configured reserve")

// FreeSpace returns the bytes available to an unprivileged user on the
// filesystem holding dir. A zero result can also mean statistics are unavailable.
func FreeSpace(dir string) int64 {
	_, free, _ := host.Disk(dir)
	return free
}

// CheckSpace verifies that a prospective write leaves the configured reserve.
func CheckSpace(dir string, incoming, reserve int64) error {
	if reserve <= 0 {
		return nil
	}
	_, free, err := host.Disk(dir)
	if err != nil {
		return err
	}

	if free < reserve || incoming > free-reserve {
		return ErrDiskSpace
	}
	return nil
}

func Extract(src, dest string, lim Limits, progress func(int64)) error {
	return ExtractContext(context.Background(), src, dest, lim, progress)
}

// ExtractContext validates each archive entry before writing it. Progress
// reports the cumulative number of regular-file bytes written.
func ExtractContext(ctx context.Context, src, dest string, lim Limits, progress func(int64)) error {
	var report func(int64, int64)
	if progress != nil {
		report = func(done, _ int64) { progress(done) }
	}
	return ExtractWithProgress(ctx, src, dest, lim, report)
}

// ExtractWithProgress reports uncompressed regular-file bytes. Streaming
// formats have no central directory and report zero for the unknown total.
func ExtractWithProgress(ctx context.Context, src, dest string, lim Limits, progress func(done, total int64)) error {
	format, err := DetectFormat(src)
	if err != nil {
		return err
	}
	return extract(ctx, src, format, nil, dest, lim, progress)
}

// ExtractBackup keeps using the already verified file handle through restoration.
func ExtractBackup(ctx context.Context, file io.Reader, dest string, lim Limits, progress func(int64)) error {
	return extract(ctx, "", "backup", file, dest, lim, func(done, _ int64) {
		if progress != nil {
			progress(done)
		}
	})
}

func extract(ctx context.Context, src, format string, backup io.Reader, dest string, lim Limits, progress func(int64, int64)) error {
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(dest)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return ErrUnsafeLink
	}
	if err := CheckSpace(dest, 0, lim.FreeSpaceReserve); err != nil {
		return err
	}
	x := extraction{ctx: ctx, dest: dest, limits: lim}
	if progress != nil {
		x.progress = func(done int64) { progress(done, x.expected) }
	}
	switch format {
	case "backup":
		err = x.readTar(backup, "tar.zst")
	case "zip":
		err = x.zip(src)
	case "tar", "tar.gz", "tar.zst":
		err = x.tarFile(src, format)
	case "tar.xz":
		err = x.external("xz", "--decompress", "--stdout", "--memlimit-decompress=128MiB", "--", src)
	case "7z", "rar":
		bsdtar, helperErr := host.HelperPath("bsdtar")
		if helperErr != nil {
			return fmt.Errorf("%w: install libarchive-tools for .7z and .rar imports", ErrUnsupported)
		}
		// libarchive converts entries to a stream. Only Bonghos writes extracted
		// files, applying the same bounds and path validation as for native TAR.
		err = x.external("prlimit", "--as=536870912", "--", bsdtar, "-cf", "-", "--format", "pax", "@"+src)
	default:
		return ErrUnsupported
	}
	if err != nil {
		return err
	}
	if err := ValidateTree(dest); err != nil {
		return err
	}
	return x.applyDirModes()
}

type extraction struct {
	ctx          context.Context
	dest         string
	limits       Limits
	progress     func(int64)
	expected     int64
	total, count int64
	// dirModes records validated directory modes to apply after
	// extraction: a restrictive directory (0700) must still accept
	// its contents while extracting, but must not publish widened.
	dirModes map[string]os.FileMode
}

// validatedArchiveMode caps an archived mode so extraction never
// widens it and never grants group/other write or special bits from
// an archive. An explicit 0000 stays 0000; formats that record no
// mode (ZIP without Unix attributes) synthesize a default before
// this point.
func validatedArchiveMode(mode os.FileMode, dir bool) os.FileMode {
	return mode.Perm() & 0o755
}

func applyArchiveMode(path string, mode os.FileMode) error {
	if runtime.GOOS == "windows" {
		return nil // POSIX modes have no Windows equivalent here
	}
	return os.Chmod(path, mode)
}

func (x *extraction) recordDirMode(out string, mode os.FileMode) {
	if out == x.dest {
		return
	}
	if x.dirModes == nil {
		x.dirModes = map[string]os.FileMode{}
	}
	x.dirModes[out] = validatedArchiveMode(mode, true)
}

func (x *extraction) applyDirModes() error {
	dirs := make([]string, 0, len(x.dirModes))
	for dir := range x.dirModes {
		dirs = append(dirs, dir)
	}
	// Deepest first: chmodding a parent restrictive first could
	// block access to its children.
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, dir := range dirs {
		info, err := os.Lstat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			continue // a symlink at this path must not redirect the chmod
		}
		if err := applyArchiveMode(dir, x.dirModes[dir]); err != nil {
			return err
		}
	}
	return nil
}

// StageDirectory gives a host folder the same size, file count, and link
// checks as an extracted archive. The caller supplies a fresh destination.
func StageDirectory(ctx context.Context, src, dest string, limits Limits, progress func(int64)) error {
	if err := os.Mkdir(dest, 0700); err != nil {
		return err
	}
	return StageIntoEmpty(ctx, src, dest, limits, progress, nil)
}

// StageIntoEmpty preserves an already claimed staging directory. Progress is
// cumulative and filtered directories are skipped before opening their files.
func StageIntoEmpty(ctx context.Context, src, dest string, limits Limits, progress func(int64), exclude func(string) bool) error {
	info, err := os.Lstat(dest)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return ErrUnsafeLink
	}
	if entries, err := os.ReadDir(dest); err != nil {
		return err
	} else if len(entries) > 0 {
		return errors.New("staging directory must be empty")
	}
	if err := CheckSpace(dest, 0, limits.FreeSpaceReserve); err != nil {
		return err
	}
	root, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer root.Close()
	x := extraction{ctx: ctx, dest: dest, limits: limits, progress: progress}
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		if exclude != nil && exclude(name) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		out, err := x.entry(name)
		if err != nil {
			return err
		}
		switch {
		case entry.IsDir():
			info, err := entry.Info()
			if err != nil {
				return err
			}
			x.recordDirMode(out, info.Mode())
			return os.Mkdir(out, 0o755)
		case entry.Type()&os.ModeSymlink != 0:
			target, err := root.Readlink(name)
			if err != nil {
				return err
			}
			return safeSymlink(out, target)
		case !entry.Type().IsRegular():
			return fmt.Errorf("%w: unsupported entry type for %s", ErrUnsupported, name)
		}
		file, err := root.OpenFile(name, host.ReadFlags, 0)
		if err != nil {
			return err
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("expected a regular file at %s", name)
		}
		return x.regular(out, file, info.Mode(), info.Size())
	})
	if err != nil {
		return err
	}
	if err := ValidateTree(dest); err != nil {
		return err
	}
	return x.applyDirModes()
}

// RemoveTree removes a tree that may contain restrictive directory
// modes (a restored 0555 directory): owner write is restored on
// directories first, without following symlinks, so rollback and
// staging cleanup cannot strand contents they own.
func RemoveTree(path string) error {
	_ = filepath.WalkDir(path, func(p string, entry os.DirEntry, err error) error {
		if err == nil && entry.IsDir() && runtime.GOOS != "windows" {
			_ = os.Chmod(p, 0o700)
		}
		return nil
	})
	return os.RemoveAll(path)
}

func (x *extraction) entry(name string) (string, error) {
	if err := x.ctx.Err(); err != nil {
		return "", err
	}
	x.count++
	if x.limits.MaxFiles > 0 && x.count > x.limits.MaxFiles {
		return "", ErrTooMany
	}
	out, err := safeEntryPath(x.dest, name)
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, name)
	}
	return out, nil
}

func (x *extraction) regular(out string, r io.Reader, mode os.FileMode, size int64) error {
	if size < 0 || size > 1<<63-1-x.total || (x.limits.MaxBytes > 0 && size > x.limits.MaxBytes-x.total) {
		return ErrTooLarge
	}
	if err := CheckSpace(x.dest, size, x.limits.FreeSpaceReserve); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	outFile := ReserveWriter(f, x.limits.FreeSpaceReserve)
	if x.progress != nil && size > 1<<20 {
		// Keep a large single-file extraction moving between entry boundaries.
		var written int64
		outFile = progressWriter{destination: outFile, onWrite: func(n int64) {
			written += n
			if written < size {
				x.progress(x.total + written)
			}
		}}
	}
	n, err := io.CopyN(outFile, archiveReader{x.ctx, r}, size)
	if err == nil {
		// Read to EOF so ZIP verifies its checksum. A false declared size cannot
		// cause even one byte beyond that limit to be written.
		var extra [1]byte
		if more, readErr := io.ReadFull(archiveReader{x.ctx, r}, extra[:]); more != 0 {
			err = ErrTooLarge
		} else if !errors.Is(readErr, io.EOF) {
			err = readErr
		}
	}
	closeErr := f.Close()
	if err == nil && closeErr == nil {
		closeErr = applyArchiveMode(out, validatedArchiveMode(mode, false))
	}
	if err != nil || closeErr != nil {
		_ = os.Remove(out)
		return errors.Join(err, closeErr)
	}
	x.total += n
	if x.progress != nil {
		x.progress(x.total)
	}
	return nil
}

type archiveReader struct {
	ctx context.Context
	r   io.Reader
}

func (r archiveReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func (x *extraction) zip(src string) error {
	file, err := os.Open(src)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if err := checkZIPDirectory(x.ctx, file, info.Size(), x.limits.MaxFiles); err != nil {
		return err
	}
	zr, err := zip.NewReader(file, info.Size())
	if err != nil {
		return err
	}
	if x.progress != nil {
		for _, f := range zr.File {
			if !f.Mode().IsRegular() {
				continue
			}
			if f.UncompressedSize64 > uint64(1<<63-1-x.expected) {
				return ErrTooLarge
			}
			x.expected += int64(f.UncompressedSize64)
		}
		x.progress(0)
	}
	for _, f := range zr.File {
		out, err := x.entry(f.Name)
		if err != nil {
			return err
		}
		mode := f.Mode()
		switch {
		case mode.IsDir():
			x.recordDirMode(out, mode)
			err = os.MkdirAll(out, 0o755)
		case mode&os.ModeSymlink != 0:
			if f.UncompressedSize64 > 4096 {
				return ErrUnsafeLink
			}
			rc, err := f.Open()
			if err != nil {
				return err
			}
			target, err := io.ReadAll(io.LimitReader(rc, 4097))
			rc.Close()
			if err != nil {
				return err
			}
			if err := safeSymlink(out, string(target)); err != nil {
				return err
			}
		case mode.IsRegular():
			if f.UncompressedSize64 > uint64(1<<63-1) {
				return ErrTooLarge
			}
			rc, err := f.Open()
			if err != nil {
				return err
			}
			err = x.regular(out, rc, mode, int64(f.UncompressedSize64))
			rc.Close()
			if err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: unsupported entry type for %s", ErrUnsupported, f.Name)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (x *extraction) tarFile(src, format string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	return x.readTar(f, format)
}
func (x *extraction) readTar(f io.Reader, format string) error {
	switch format {
	case "tar.gz":
		r, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer r.Close()
		return x.tar(r)
	case "tar.zst":
		r, err := zstd.NewReader(f, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(128<<20))
		if err != nil {
			return err
		}
		defer r.Close()
		return x.tar(r)
	default:
		return x.tar(f)
	}
}

func (x *extraction) tar(src io.Reader) error {
	reader := archiveReader{x.ctx, src}
	tr := tar.NewReader(reader)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			// TAR allows trailing records of zero padding. Read a bounded tail so
			// compressed inputs can check their trailers and converters can finish.
			n, err := io.Copy(io.Discard, io.LimitReader(reader, 1<<20))
			if n == 1<<20 {
				return ErrTooLarge
			}
			return err
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Size != 0 {
			return fmt.Errorf("%w: unexpected data on a non-regular tar entry", ErrUnsupported)
		}
		out, err := x.entry(hdr.Name)
		if err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			x.recordDirMode(out, os.FileMode(hdr.Mode))
			err = os.MkdirAll(out, 0o755)
		case tar.TypeSymlink:
			err = safeSymlink(out, hdr.Linkname)
		case tar.TypeLink:
			target, targetErr := safeEntryPath(x.dest, hdr.Linkname)
			if targetErr != nil {
				return targetErr
			}
			fi, statErr := os.Lstat(target)
			if statErr != nil || !fi.Mode().IsRegular() {
				return ErrUnsafeLink
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			// Restores and exports can expand every name to a separate copy.
			if fi.Size() > 1<<63-1-x.total || x.limits.MaxBytes > 0 && fi.Size() > x.limits.MaxBytes-x.total {
				return ErrTooLarge
			}
			x.total += fi.Size()
			err = os.Link(target, out)
		case tar.TypeReg:
			err = x.regular(out, tr, os.FileMode(hdr.Mode), hdr.Size)
		default:
			return fmt.Errorf("%w: unsupported entry type for %s", ErrUnsupported, hdr.Name)
		}
		if err != nil {
			return err
		}
	}
}

func (x *extraction) external(bin string, args ...string) error {
	cmd := host.HelperCommandContext(x.ctx, bin, args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if err := x.tar(out); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%s archive conversion failed: %w", bin, err)
	}
	return nil
}

func safeSymlink(path, target string) error {
	if target == "" || len(target) > 4096 || filepath.IsAbs(target) {
		return ErrUnsafeLink
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.Symlink(target, path)
}

// ValidateTree checks links against the root that will actually be installed.
// A valid link within outer staging may escape a nested project after moving it.
func ValidateTree(root string) error {
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if windowsReservedName(entry.Name()) {
			return fmt.Errorf("%w: Windows-reserved name %s", ErrTraversal, entry.Name())
		}
		if entry.IsDir() || entry.Type().IsRegular() {
			return nil
		}
		if entry.Type()&os.ModeSymlink == 0 {
			return fmt.Errorf("%w: unsupported entry type for %s", ErrUnsupported, path)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if err := ValidateLink(root, rel); err != nil {
			return fmt.Errorf("%w: %s", err, rel)
		}
		return nil
	})
}

// ValidateLink checks that a relative symlink chain stays within root.
func ValidateLink(root, rel string) error {
	var parts []string
	pending := strings.Split(rel, "/")
	links := 0
	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]
		switch next {
		case "", ".":
			continue
		case "..":
			if len(parts) == 0 {
				return ErrUnsafeLink
			}
			parts = parts[:len(parts)-1]
			continue
		}
		path := filepath.Join(root, filepath.Join(append(parts, next)...))
		target, err := os.Readlink(path)
		if errors.Is(err, os.ErrInvalid) || errors.Is(err, syscall.EINVAL) || errors.Is(err, os.ErrNotExist) {
			parts = append(parts, next)
			continue
		}
		if err != nil {
			return err
		}
		links++
		if filepath.IsAbs(target) || links > 40 {
			return ErrUnsafeLink
		}
		pending = append(strings.Split(target, "/"), pending...)
	}
	return nil
}

// FindServerRoot identifies the actual server root inside an extracted
// staging directory, unwrapping a single unnecessary outer directory when the
// real root can be identified safely by server markers.
func FindServerRoot(staging string) (string, error) {
	markers := []string{
		"server.properties", "server.jar", "eula.txt", "run.bat", "start.bat", "run.cmd", "start.cmd", "run.sh", "start.sh", "startserver.sh",
		"server-start.sh", "start-server.sh", "mods", "libraries", "user_jvm_args.txt",
	}
	hasMarker := func(dir string) bool {
		for _, m := range markers {
			if _, err := os.Stat(filepath.Join(dir, m)); err == nil {
				return true
			}
		}
		return false
	}
	if hasMarker(staging) {
		return staging, nil
	}
	// unwrap up to 2 levels of single-directory nesting
	dir := staging
	for depth := 0; depth < 2; depth++ {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return "", err
		}
		var subdirs []string
		hasFiles := false
		for _, e := range entries {
			if e.IsDir() {
				subdirs = append(subdirs, e.Name())
			} else if !strings.HasPrefix(e.Name(), ".") {
				hasFiles = true
			}
		}
		if hasFiles || len(subdirs) != 1 {
			break
		}
		dir = filepath.Join(dir, subdirs[0])
		if hasMarker(dir) {
			return dir, nil
		}
	}
	// fall back to staging root itself
	return staging, nil
}

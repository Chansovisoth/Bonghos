package files

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Chansovisoth/Bonghos/internal/security"
)

// Manager exposes constrained file operations inside one server root.
// Every path is canonically validated; the manager can never reach outside.
type Manager struct {
	Root             string
	MaxEditBytes     int64 // refuse text-editing larger files
	MaxUploadFile    int64
	MaxCopyBytes     int64
	FreeSpaceReserve int64
}

type Entry struct {
	Name     string `json:"name"`
	Path     string `json:"path"` // relative to root
	IsDir    bool   `json:"is_dir"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
	Created  string `json:"created,omitempty"`
}

// Clean names lexically. The rooted operations below enforce containment at
// use time, including when a directory is replaced after validation.
func localName(rel string) (string, error) {
	name := filepath.Clean(strings.TrimPrefix(strings.TrimSpace(rel), "/"))
	if !filepath.IsLocal(name) || name == "." {
		return "", security.ErrPathEscape
	}
	return name, nil
}

func (m *Manager) List(rel string) ([]Entry, error) {
	root, err := os.OpenRoot(m.Root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir := filepath.ToSlash(filepath.Clean(strings.TrimPrefix(strings.TrimSpace(rel), "/")))
	entries, err := fs.ReadDir(root.FS(), dir)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		entry := Entry{
			Name:     e.Name(),
			Path:     filepath.ToSlash(filepath.Join(rel, e.Name())),
			IsDir:    e.IsDir(),
			Size:     info.Size(),
			Modified: info.ModTime().UTC().Format("2006-01-02T15:04:05Z"),
		}
		if created := creationTime(filepath.Join(m.Root, filepath.FromSlash(entry.Path)), info); !created.IsZero() {
			entry.Created = created.UTC().Format("2006-01-02T15:04:05Z")
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (m *Manager) ReadText(rel string) (string, error) {
	return m.ReadTextChecked(rel, nil)
}

// ReadTextChecked is ReadText with classification of the resolved
// target at open time (see security.OpenRegularChecked).
func (m *Manager) ReadTextChecked(rel string, allow func(resolved string) bool) (string, error) {
	relative := strings.TrimPrefix(strings.TrimSpace(rel), "/")
	data, err := security.ReadRegularChecked(m.Root, relative, m.MaxEditBytes, allow)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", errors.New("binary files cannot be edited as text")
	}
	return string(data), nil
}

// WriteText saves a text file atomically after creating a timestamped backup
// for important files.
func (m *Manager) WriteText(rel, content string) error {
	name, err := localName(rel)
	if err != nil {
		return err
	}
	if m.MaxEditBytes > 0 && int64(len(content)) > m.MaxEditBytes {
		return errors.New("content too large")
	}
	if importantNames[filepath.Base(name)] {
		if err := m.CopyFile(name, name+".bonghos-backup-"+nowStamp()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	_, err = m.replace(name, strings.NewReader(content), m.MaxEditBytes)
	return err
}

var importantNames = map[string]bool{
	"server.properties": true, "eula.txt": true, "user_jvm_args.txt": true,
	"whitelist.json": true, "ops.json": true, "banned-players.json": true,
	"banned-ips.json": true,
}

func (m *Manager) Mkdir(rel string) error {
	name, err := localName(rel)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(m.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.MkdirAll(name, 0755)
}

func (m *Manager) Rename(fromRel, toRel string) error {
	from, err := localName(fromRel)
	if err != nil {
		return err
	}
	to, err := localName(toRel)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(m.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	if _, err := root.Lstat(to); !errors.Is(err, os.ErrNotExist) {
		return errors.New("destination already exists")
	}
	if err := root.MkdirAll(filepath.Dir(to), 0755); err != nil {
		return err
	}
	return root.Rename(from, to)
}

// Copy copies one file or folder inside this project without overwriting.
func (m *Manager) Copy(fromRel, toRel string) error {
	return m.CopyChecked(fromRel, toRel, nil)
}

// CopyChecked is Copy with classification of each resolved source
// target at open time (see security.OpenRegularChecked).
func (m *Manager) CopyChecked(fromRel, toRel string, allow func(resolved string) bool) error {
	from, err := localName(fromRel)
	if err != nil {
		return err
	}
	to, err := localName(toRel)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(m.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(from)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return m.CopyFileChecked(fromRel, toRel, allow)
	}
	if to == from || strings.HasPrefix(to, from+string(filepath.Separator)) {
		return errors.New("cannot copy a folder into itself")
	}
	if _, err := root.Lstat(to); !errors.Is(err, os.ErrNotExist) {
		return errors.New("destination already exists")
	}
	var total int64
	err = fs.WalkDir(root.FS(), filepath.ToSlash(from), func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return errors.New("folder contains a non-regular file that cannot be copied")
		}
		entryInfo, err := entry.Info()
		if err != nil {
			return err
		}
		total += entryInfo.Size()
		if m.MaxCopyBytes > 0 && total > m.MaxCopyBytes {
			return ErrTooLarge
		}
		return nil
	})
	if err != nil {
		return err
	}
	parent := filepath.Dir(to)
	if err := root.MkdirAll(parent, 0755); err != nil {
		return err
	}
	if err := CheckSpace(filepath.Join(m.Root, parent), total, m.FreeSpaceReserve); err != nil {
		return err
	}
	token, err := security.RandomToken(16)
	if err != nil {
		return err
	}
	staging := filepath.Join(parent, ".bonghos-copy-"+token)
	defer root.RemoveAll(staging)
	err = fs.WalkDir(root.FS(), filepath.ToSlash(from), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, filepath.FromSlash(path))
		if err != nil {
			return err
		}
		target := filepath.Join(staging, rel)
		entryInfo, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return root.MkdirAll(target, entryInfo.Mode().Perm())
		}
		in, _, err := m.OpenChecked(filepath.ToSlash(filepath.Join(from, rel)), allow)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := root.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, entryInfo.Mode().Perm())
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(ReserveWriter(out, m.FreeSpaceReserve), in)
		return errors.Join(copyErr, out.Close())
	})
	if err != nil {
		return err
	}
	if _, err := root.Lstat(to); !errors.Is(err, os.ErrNotExist) {
		return errors.New("destination already exists")
	}
	return root.Rename(staging, to)
}

// CopyFile copies one regular file inside this project without overwriting.
func (m *Manager) CopyFile(from, to string) error {
	return m.CopyFileChecked(from, to, nil)
}

// CopyFileChecked is CopyFile with resolved-target classification.
func (m *Manager) CopyFileChecked(from, to string, allow func(resolved string) bool) error {
	root, err := os.OpenRoot(m.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	in, info, err := m.OpenChecked(from, allow)
	if err != nil {
		return err
	}
	defer in.Close()
	if m.MaxCopyBytes > 0 && info.Size() > m.MaxCopyBytes {
		return ErrTooLarge
	}
	if err := CheckSpace(filepath.Join(m.Root, filepath.Dir(to)), info.Size(), m.FreeSpaceReserve); err != nil {
		return err
	}
	token, err := security.RandomToken(16)
	if err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(to), ".bonghos-tmp-"+token)
	out, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, copyErr := io.CopyN(ReserveWriter(out, m.FreeSpaceReserve), in, info.Size())
	if err := errors.Join(copyErr, out.Close()); err != nil {
		return err
	}
	if err := root.Link(tmp, to); errors.Is(err, os.ErrExist) {
		return errors.New("destination already exists")
	} else if err != nil {
		return err
	}
	return nil
}

func (m *Manager) Delete(rel string) error {
	name, err := localName(rel)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(m.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.RemoveAll(name)
}

func (m *Manager) Open(rel string) (*os.File, os.FileInfo, error) {
	return m.OpenChecked(rel, nil)
}

// OpenChecked is Open with classification of the resolved target at
// open time (see security.OpenRegularChecked).
func (m *Manager) OpenChecked(rel string, allow func(resolved string) bool) (*os.File, os.FileInfo, error) {
	name, err := localName(rel)
	if err != nil {
		return nil, nil, err
	}
	f, err := security.OpenRegularChecked(m.Root, name, allow)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, info, nil
}

func (m *Manager) SaveUpload(rel string, r io.Reader) (int64, error) {
	name, err := localName(rel)
	if err != nil {
		return 0, err
	}
	limit := m.MaxUploadFile
	if limit <= 0 {
		limit = 4 << 30
	}
	return m.replace(name, r, limit)
}

// Write into a fresh inode. Never truncate an existing link or leave a
// partially written upload at the destination.
func (m *Manager) replace(name string, r io.Reader, limit int64) (int64, error) {
	root, err := os.OpenRoot(m.Root)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	dir := filepath.Dir(name)
	if err := root.MkdirAll(dir, 0755); err != nil {
		return 0, err
	}
	mode := os.FileMode(0644)
	if security.IsSecretPath(filepath.ToSlash(name)) {
		mode = 0o640 // secret-bearing files are never world-readable
	}
	if info, err := root.Lstat(name); err == nil {
		if !info.Mode().IsRegular() {
			return 0, errors.New("destination must be a regular file")
		}
		mode = info.Mode().Perm()
		if security.IsSecretPath(filepath.ToSlash(name)) {
			mode &^= 0o027 // tighten, never downgrade
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return 0, err
	}
	token, err := security.RandomToken(16)
	if err != nil {
		return 0, err
	}
	tmp := filepath.Join(dir, ".bonghos-upload-"+token)
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return 0, err
	}
	defer root.Remove(tmp)
	if limit > 0 && limit < 1<<63-1 {
		r = io.LimitReader(r, limit+1)
	}
	n, err := io.Copy(ReserveWriter(f, m.FreeSpaceReserve), r)
	if limit > 0 && n > limit {
		err = errors.New("upload exceeds size limit")
	}
	if err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return n, err
	}
	return n, root.Rename(tmp, name)
}

// Search finds filenames containing q (case-insensitive), capped at 500 hits.
func (m *Manager) Search(q string) ([]Entry, error) {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return []Entry{}, nil
	}
	out := []Entry{}
	root, err := os.OpenRoot(m.Root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	err = fs.WalkDir(root.FS(), ".", func(rel string, entry fs.DirEntry, err error) error {
		if err != nil || rel == "." {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		if len(out) >= 500 {
			return errors.New("done")
		}
		if strings.Contains(strings.ToLower(info.Name()), q) {

			out = append(out, Entry{
				Name: info.Name(), Path: filepath.ToSlash(rel),
				IsDir: info.IsDir(), Size: info.Size(),
				Modified: info.ModTime().UTC().Format("2006-01-02T15:04:05Z"),
			})
		}
		return nil
	})
	if err != nil && err.Error() != "done" {
		return out, err
	}
	return out, nil
}

// DirSize computes the total regular-file size of a tree.
func DirSize(root string) int64 {
	var total int64
	filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// MoveTree moves src to dst atomically when possible (same filesystem),
// otherwise copies then removes.
func MoveTree(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := CopyTree(src, dst); err != nil {
		return err
	}
	return os.RemoveAll(src)
}

// CopyTree copies a directory tree preserving modes; symlinks are copied as
// links (already validated during extraction).
func CopyTree(src, dst string) error {
	return CopyTreeWithProgress(src, dst, nil)
}

// CopyTreeWithProgress reports bytes written to regular files as they are copied.
func CopyTreeWithProgress(src, dst string, onWrite func(int64)) error {
	return CopyTreeFiltered(src, dst, onWrite, nil)
}

// CopyTreeFiltered skips excluded paths before opening or copying any contents.
func CopyTreeFiltered(src, dst string, onWrite func(int64), exclude func(string) bool) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if exclude != nil && exclude(filepath.ToSlash(rel)) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		out := filepath.Join(dst, rel)
		switch {
		case info.IsDir():
			return os.MkdirAll(out, info.Mode().Perm())
		case info.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			os.Remove(out)
			return os.Symlink(target, out)
		case info.Mode().IsRegular():
			return copyFile(p, out, info.Mode().Perm(), onWrite)
		}
		return nil
	})
}

func copyFile(src, dst string, mode os.FileMode, onWrite func(int64)) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	// Never widen an existing destination: OpenFile permissions apply
	// only on creation, so intersect with the current mode and chmod.
	if info, err := os.Stat(dst); err == nil {
		mode &= info.Mode().Perm()
		_ = os.Chmod(dst, mode|0o200)
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	var writer io.Writer = out
	if onWrite != nil {
		writer = progressWriter{destination: out, onWrite: onWrite}
	}
	if _, err := io.Copy(writer, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Chmod(mode); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

type progressWriter struct {
	destination io.Writer
	onWrite     func(int64)
}

func (w progressWriter) Write(data []byte) (int, error) {
	n, err := w.destination.Write(data)
	w.onWrite(int64(n))
	return n, err
}

func nowStamp() string {
	return time.Now().UTC().Format("2006-01-02_15-04-05.000000000")
}

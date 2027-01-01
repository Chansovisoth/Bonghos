package files

import (
	"archive/tar"
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagerReserveAndContainment(t *testing.T) {
	dir, other := t.TempDir(), t.TempDir()
	m := Manager{Root: dir, FreeSpaceReserve: 1 << 62}
	original := filepath.Join(dir, "data")
	if err := os.WriteFile(original, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SaveUpload("data", strings.NewReader("new")); !errors.Is(err, ErrDiskSpace) {
		t.Fatal(err)
	}
	if err := m.CopyFile("data", "second"); !errors.Is(err, ErrDiskSpace) {
		t.Fatal(err)
	}
	if err := m.WriteText("data", "new"); !errors.Is(err, ErrDiskSpace) {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(original); string(got) != "original" {
		t.Fatal("prior file changed")
	}
	if list, _ := os.ReadDir(dir); len(list) != 1 {
		t.Fatal("staging files remain")
	}
	m.FreeSpaceReserve = 0
	m.MaxUploadFile = 2
	if _, err := m.SaveUpload("data", strings.NewReader("abc")); err == nil {
		t.Fatal("oversized upload")
	}
	if _, err := m.SaveUpload("data", strings.NewReader("ab")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(dir, "link")); err != nil {
		t.Skip(err)
	}
	if err := os.WriteFile(filepath.Join(other, "file"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SaveUpload("link/file", strings.NewReader("x")); err == nil {
		t.Fatal("outside upload")
	}
	if m.Rename("data", "link/file2") == nil || m.WriteText("link/file", "changed") == nil || m.Mkdir("link/new") == nil {
		t.Fatal("outside mutation")
	}
	_ = m.Delete("link/file")
	if got, _ := os.ReadFile(filepath.Join(other, "file")); string(got) != "keep" {
		t.Fatal("changed external data")
	}
	if m.Delete(".") == nil {
		t.Fatal("root delete")
	}
}
func TestTarLogicalBudget(t *testing.T) {
	var data bytes.Buffer
	w := tar.NewWriter(&data)
	if err := w.WriteHeader(&tar.Header{Name: "file", Size: 4, Mode: 0600}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("test")); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteHeader(&tar.Header{Name: "copy", Typeflag: tar.TypeLink, Linkname: "file"}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	x := extraction{ctx: t.Context(), dest: t.TempDir(), limits: Limits{MaxBytes: 7}}
	if err := x.tar(&data); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
}
func TestZIPDirectoryChecksActualCount(t *testing.T) {
	z, err := os.ReadFile(writeZip(t, map[string]string{"one": "a", "two": "b"}))
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckZIPDirectory(t.Context(), bytes.NewReader(z), int64(len(z)), 1); !errors.Is(err, ErrTooMany) {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint16(z[len(z)-12:], 1)
	if err := CheckZIPDirectory(t.Context(), bytes.NewReader(z), int64(len(z)), 1); !errors.Is(err, ErrTooMany) {
		t.Fatal(err)
	}
}

func TestUploadThroughDirectorySymlink(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "real"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(root, "link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	m := &Manager{Root: root}
	if _, err := m.SaveUpload("link/a.txt", strings.NewReader("hello")); err != nil {
		t.Fatalf("upload through in-root symlink: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, "real", "a.txt"))
	if err != nil || string(data) != "hello" {
		t.Fatalf("symlink upload content=%q err=%v", data, err)
	}
}

func TestZIPDirectoryTrailingIncompleteSignature(t *testing.T) {
	// Appended bytes ending in an incomplete end-of-directory
	// signature: archive/zip skips it, so the preflight must too.
	z, err := os.ReadFile(writeZip(t, map[string]string{"one": "a"}))
	if err != nil {
		t.Fatal(err)
	}
	z = append(z, []byte("junkPK\x05\x06short")...)
	if err := CheckZIPDirectoryAllowTrailing(t.Context(), bytes.NewReader(z), int64(len(z)), 10); err != nil {
		t.Fatalf("trailing incomplete signature rejected: %v", err)
	}
}

package files

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeZip(t *testing.T, entries map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "a.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return p
}

func lim() Limits { return Limits{MaxBytes: 1 << 20, MaxFiles: 100} }

func TestExtractZipOK(t *testing.T) {
	src := writeZip(t, map[string]string{"pack/run.sh": "#!/bin/sh\n", "pack/server.properties": "motd=hi\n"})
	dest := t.TempDir()
	if err := Extract(src, dest, lim(), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "pack", "run.sh")); err != nil {
		t.Error("expected extracted file:", err)
	}
}

func TestZIPProgressUsesUncompressedSizeAndReportsWithinFile(t *testing.T) {
	const size = 2 << 20
	src := writeZip(t, map[string]string{"mods/large.jar": strings.Repeat("x", size), "start.sh": "run"})
	var last int64
	var partial bool
	err := ExtractWithProgress(t.Context(), src, t.TempDir(), Limits{MaxBytes: size + 3}, func(done, total int64) {
		if total != size+3 || done < last || done > total {
			t.Fatalf("bad extraction progress %d / %d after %d", done, total, last)
		}
		partial = partial || (done > 3 && done < size)
		last = done
	})
	if err != nil || !partial || last != size+3 {
		t.Fatalf("partial=%v last=%d err=%v", partial, last, err)
	}
}

func TestExtractZipTraversal(t *testing.T) {
	src := writeZip(t, map[string]string{"../evil.txt": "x"})
	if err := Extract(src, t.TempDir(), lim(), nil); err == nil {
		t.Fatal("zip traversal not rejected")
	}
}

func TestExtractZipAbsolute(t *testing.T) {
	src := writeZip(t, map[string]string{"/etc/evil": "x"})
	if err := Extract(src, t.TempDir(), lim(), nil); err == nil {
		t.Fatal("absolute zip path not rejected")
	}
}

func TestExtractFileCountLimit(t *testing.T) {
	entries := map[string]string{}
	for i := 0; i < 20; i++ {
		entries[filepath.Join("d", string(rune('a'+i))+".txt")] = "x"
	}
	src := writeZip(t, entries)
	l := Limits{MaxBytes: 1 << 20, MaxFiles: 5}
	if err := Extract(src, t.TempDir(), l, nil); err == nil {
		t.Fatal("file-count limit not enforced")
	}
}

func TestExtractSizeLimit(t *testing.T) {
	big := make([]byte, 64*1024)
	src := writeZip(t, map[string]string{"big.bin": string(big)})
	l := Limits{MaxBytes: 1024, MaxFiles: 10}
	if err := Extract(src, t.TempDir(), l, nil); err == nil {
		t.Fatal("decompressed-size limit not enforced")
	}
}

func TestExtractTarSymlinkEscape(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.tar.gz")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	if err := tw.WriteHeader(&tar.Header{
		Name: "link", Typeflag: tar.TypeSymlink, Linkname: "../../outside",
	}); err != nil {
		t.Fatal(err)
	}
	tw.Close()
	gw.Close()
	f.Close()
	if err := Extract(p, t.TempDir(), lim(), nil); err == nil {
		t.Fatal("unsafe tar symlink not rejected")
	}
}

func TestDetectFormat(t *testing.T) {
	src := writeZip(t, map[string]string{"a": "b"})
	// Rename to hide the extension; detection must inspect content.
	renamed := filepath.Join(filepath.Dir(src), "mystery.bin")
	if err := os.Rename(src, renamed); err != nil {
		t.Fatal(err)
	}
	got, err := DetectFormat(renamed)
	if err != nil {
		t.Fatal(err)
	}
	if got != "zip" {
		t.Errorf("DetectFormat = %q, want zip", got)
	}
}

func TestFindServerRoot(t *testing.T) {
	dest := t.TempDir()
	inner := filepath.Join(dest, "SomePack-1.0")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(inner, "run.sh"), []byte("#!/bin/sh\njava -jar server.jar\n"), 0o755)
	os.WriteFile(filepath.Join(inner, "server.properties"), []byte("motd=x\n"), 0o644)
	root, err := FindServerRoot(dest)
	if err != nil {
		t.Fatal(err)
	}
	if root != inner {
		t.Errorf("FindServerRoot = %q, want %q", root, inner)
	}
}

func TestExtractRespectsFreeSpaceReserve(t *testing.T) {
	src := writeZip(t, map[string]string{"pack/run.sh": "#!/bin/sh\n"})
	dest := t.TempDir()

	// A reserve larger than the whole filesystem can never be satisfied, so
	// extraction must refuse rather than filling the disk.
	huge := Limits{MaxBytes: 1 << 20, MaxFiles: 100, FreeSpaceReserve: 1 << 62}
	if err := Extract(src, dest, huge, nil); !errors.Is(err, ErrDiskSpace) {
		t.Errorf("Extract with an unsatisfiable reserve returned %v, want ErrDiskSpace", err)
	}

	// A reserve of zero disables the check entirely.
	if err := Extract(src, t.TempDir(), Limits{MaxBytes: 1 << 20, MaxFiles: 100}, nil); err != nil {
		t.Errorf("Extract without a reserve failed: %v", err)
	}
}

func TestFreeSpaceReportsSomethingForARealDirectory(t *testing.T) {
	if got := FreeSpace(t.TempDir()); got <= 0 {
		t.Errorf("FreeSpace returned %d for a real directory", got)
	}
	// An unavailable statistic must be reported as zero, never as an error.
	if got := FreeSpace("/definitely/not/a/real/path"); got != 0 {
		t.Errorf("FreeSpace on a missing path returned %d, want 0", got)
	}
}

func TestExtractPreservesContainedSymlink(t *testing.T) {
	dest := t.TempDir()
	src := filepath.Join(t.TempDir(), "relative.tar")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(f)
	for _, header := range []*tar.Header{
		{Name: "pack/config", Typeflag: tar.TypeReg, Mode: 0o600, Size: 4},
		{Name: "pack/current", Typeflag: tar.TypeSymlink, Linkname: "config"},
	} {
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if header.Size > 0 {
			if _, err := tw.Write([]byte("data")); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := Extract(src, dest, lim(), nil); err != nil {
		t.Fatal(err)
	}
	if err := ValidateTree(filepath.Join(dest, "pack")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dest, "pack/current"))
	if err != nil || string(data) != "data" {
		t.Fatalf("preserved symlink: %q %v", data, err)
	}
}

// Windows-reserved names are refused on Linux too, so an extracted or
// restored server folder stays portable to Windows and cannot plant a
// device name or alternate data stream.
func TestExtractRejectsWindowsReservedNames(t *testing.T) {
	for _, name := range []string{"CON.txt", "aux", "com1.log", "LPT9", "nul ", "file.", "a:b.txt", "dir/PRN"} {
		src := writeZip(t, map[string]string{name: "x"})
		dest := t.TempDir()
		if err := Extract(src, dest, Limits{}, nil); err == nil {
			t.Errorf("Extract(%q) succeeded, want reserved-name refusal", name)
		}
	}
	// Ordinary names that merely contain a reserved word are fine.
	src := writeZip(t, map[string]string{"console.txt": "x", "com10.txt": "y", "auxiliary/readme.txt": "z"})
	if err := Extract(src, t.TempDir(), Limits{}, nil); err != nil {
		t.Errorf("Extract of ordinary names failed: %v", err)
	}
}

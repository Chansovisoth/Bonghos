package backup

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/files"
)

func TestBackupAndRestoreLimits(t *testing.T) {
	root := t.TempDir()
	for _, n := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(root, n), []byte("data"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	create := func(lim files.Limits) (string, error) {
		name := filepath.Join(t.TempDir(), "backup.tar.zst")
		var manifest []files.ArchiveEntry
		var secret bool
		_, _, err := writeTarZst(t.Context(), name, root, []string{"a", "b"}, 0, &manifest, &secret, nil, "", "", lim)
		return name, err
	}
	name, err := create(files.Limits{MaxBytes: 8, MaxFiles: 2})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		limits files.Limits
		want   error
	}{
		{files.Limits{MaxBytes: 7}, files.ErrTooLarge},
		{files.Limits{MaxFiles: 1}, files.ErrTooMany},
		{files.Limits{FreeSpaceReserve: 1 << 62}, files.ErrDiskSpace},
	} {
		if _, err := create(tc.limits); !errors.Is(err, tc.want) {
			t.Error("creation", err)
		}
		if err := files.Extract(name, t.TempDir(), tc.limits, nil); !errors.Is(err, tc.want) {
			t.Error("restore", err)
		}
	}
}

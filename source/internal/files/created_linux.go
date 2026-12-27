package files

import (
	"os"
	"time"

	"golang.org/x/sys/unix"
)

func creationTime(path string, _ os.FileInfo) time.Time {
	var stat unix.Statx_t
	if err := unix.Statx(unix.AT_FDCWD, path, unix.AT_SYMLINK_NOFOLLOW, unix.STATX_BTIME, &stat); err != nil {
		return time.Time{}
	}
	if stat.Mask&unix.STATX_BTIME == 0 || (stat.Btime.Sec == 0 && stat.Btime.Nsec == 0) {
		return time.Time{}
	}
	return time.Unix(stat.Btime.Sec, int64(stat.Btime.Nsec))
}

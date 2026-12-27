package files

import (
	"os"
	"syscall"
	"time"
)

func creationTime(_ string, info os.FileInfo) time.Time {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok || data.CreationTime.Nanoseconds() == 0 {
		return time.Time{}
	}
	return time.Unix(0, data.CreationTime.Nanoseconds())
}

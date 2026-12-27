//go:build !linux && !windows

package files

import (
	"os"
	"time"
)

func creationTime(_ string, _ os.FileInfo) time.Time { return time.Time{} }

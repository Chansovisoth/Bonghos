package host

import (
	"net"
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const ReadFlags = os.O_RDONLY | unix.O_NOFOLLOW | unix.O_NONBLOCK

func Disk(path string) (int64, int64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(path, &s); err != nil {
		return 0, 0, err
	}
	return int64(s.Blocks) * s.Bsize, int64(s.Bavail) * s.Bsize, nil
}
func FileID(f *os.File) (uint64, uint64, error) {
	info, err := f.Stat()
	if err != nil {
		return 0, 0, err
	}
	return Identity(f.Name(), info)
}
func Identity(path string, info os.FileInfo) (uint64, uint64, error) {
	s := info.Sys().(*syscall.Stat_t)
	return uint64(s.Dev), s.Ino, nil
}
func SyncDir(f *os.File, all bool) error {
	if all {
		return unix.Syncfs(int(f.Fd()))
	}
	return f.Sync()
}
func Alive(pid int) bool       { err := syscall.Kill(pid, 0); return err == nil || err == syscall.EPERM }
func TryLock(f *os.File) error { return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) }

const Busy = syscall.EWOULDBLOCK

func Detach(cmd *exec.Cmd)    { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
func BootID() ([]byte, error) { return os.ReadFile("/proc/sys/kernel/random/boot_id") }
func Rename(from, to string) error {
	return unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
}
func Swap(from, to string) error {
	return unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_EXCHANGE)
}
func ExchangeAt(from, to *os.File, a, b string) error {
	return unix.Renameat2(int(from.Fd()), a, int(to.Fd()), b, unix.RENAME_EXCHANGE)
}
func Owner(info os.FileInfo) (uint32, bool) {
	s, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return s.Uid, true
}

func Listen(path string) (net.Listener, error) { return net.Listen("unix", path) }
func Dial(path string, timeout time.Duration) (net.Conn, error) {
	return net.DialTimeout("unix", path, timeout)
}
func ServiceAccess(home string) string                     { return "" }
func PrivateDir(path, serviceSID string) error             { return os.Chmod(path, 0700) }
func BroadAccess(path string) ([]string, error)            { return nil, nil }
func WindowsPrerequisites(profileID string) []Prerequisite { return nil }

func TryShared(f *os.File) error { return syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) }

func InService() bool { return false }

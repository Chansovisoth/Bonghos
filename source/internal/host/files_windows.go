package host

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const ReadFlags = os.O_RDONLY

func Disk(path string) (int64, int64, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, err
	}
	var total, free uint64
	err = windows.GetDiskFreeSpaceEx(p, &free, &total, nil)
	return int64(total), int64(free), err
}
func FileID(f *os.File) (uint64, uint64, error) {
	var s windows.ByHandleFileInformation
	err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &s)
	return uint64(s.VolumeSerialNumber), uint64(s.FileIndexHigh)<<32 | uint64(s.FileIndexLow), err
}
func Identity(path string, info os.FileInfo) (uint64, uint64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil {
		return 0, 0, err
	}
	if !os.SameFile(info, current) {
		return 0, 0, errors.New("file changed during inspection")
	}
	return FileID(f)
}

// Directory handles cannot be flushed on Windows. Flush file contents before publishing.
func SyncDir(f *os.File, all bool) error { _, err := f.Stat(); return err }
func Alive(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}
	defer windows.CloseHandle(h)
	result, err := windows.WaitForSingleObject(h, 0)
	return err == nil && result == uint32(windows.WAIT_TIMEOUT)
}
func TryLock(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
}

const Busy = windows.ERROR_LOCK_VIOLATION

func Detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW}
}
func BootID() ([]byte, error) {
	return []byte(fmt.Sprint(time.Now().Add(-windows.DurationSinceBoot()).Round(time.Minute).Unix())), nil
}
func Rename(from, to string) error {
	a, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	err = windows.MoveFileEx(a, b, windows.MOVEFILE_WRITE_THROUGH)
	if errors.Is(err, windows.ERROR_NOT_SAME_DEVICE) {
		return syscall.EXDEV
	}
	return err
}

// Swap is called under the update journal. Keep the old tree in staging until commit.
func Swap(from, to string) error {
	old := to + ".previous"
	if err := Rename(from, old); err != nil {
		return err
	}
	if err := Rename(to, from); err != nil {
		return errors.Join(err, Rename(old, from))
	}
	return Rename(old, to)
}
func ExchangeAt(from, to *os.File, a, b string) error {
	return Swap(filepath.Join(to.Name(), b), filepath.Join(from.Name(), a))
}
func Owner(info os.FileInfo) (uint32, bool) { return 0, false }

func pipeName(path string) string {
	return fmt.Sprintf("\\\\.\\pipe\\bonghos-%x", sha256.Sum256([]byte(strings.ToLower(filepath.Clean(path)))))
}
func Dial(path string, timeout time.Duration) (net.Conn, error) {
	return winio.DialPipe(pipeName(path), &timeout)
}
func Listen(path string) (net.Listener, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	acl := "D:P(D;;GA;;;NU)(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;" + user.User.Sid.String() + ")"
	sd, err := windows.GetNamedSecurityInfo(filepath.Dir(path), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return nil, err
	}
	sid, _, err := sd.Owner()
	if err != nil {
		return nil, err
	}
	acl += "(A;;GRGW;;;" + sid.String() + ")"
	return winio.ListenPipe(pipeName(path), &winio.PipeConfig{SecurityDescriptor: acl})
}

// ServiceAccess limits virtual-account grants to the registered installation.
func ServiceAccess(home string) string {
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return ""
	}
	defer windows.CloseServiceHandle(manager)
	name, _ := windows.UTF16PtrFromString("Bonghos")
	h, err := windows.OpenService(manager, name, windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return ""
	}
	defer windows.CloseServiceHandle(h)
	cfg, err := (&mgr.Service{Name: "Bonghos", Handle: h}).Config()
	if err != nil || !strings.EqualFold(cfg.ServiceStartName, "NT SERVICE\\Bonghos") {
		return ""
	}
	args, err := windows.DecomposeCommandLine(cfg.BinaryPathName)
	if err != nil || len(args) != 4 || args[1] != "--home" || !strings.EqualFold(filepath.Clean(args[2]), filepath.Clean(home)) || args[3] != "windows-service" {
		return ""
	}
	sid, _, _, err := windows.LookupSID("", cfg.ServiceStartName)
	if err != nil {
		return ""
	}
	return sid.String()
}

func PrivateDir(path, serviceSID string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("expected a private directory at %s", path)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	owner := user.User.Sid.String()
	if strings.HasPrefix(owner, "S-1-5-80-") {
		return nil
	}
	acl := "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + owner + ")"
	if serviceSID != "" {
		acl += "(A;OICI;FA;;;" + serviceSID + ")"
	}
	sd, err := windows.SecurityDescriptorFromString(acl)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// BroadAccess reports broad local principals granted access to path.
func BroadAccess(path string) ([]string, error) {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return nil, err
	}
	return BroadPrincipals(sd.String()), nil
}

// WindowsPrerequisites reports missing game runtimes on this machine.
func WindowsPrerequisites(profileID string) []Prerequisite {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return EvaluatePrerequisites(profileID, root, func(p string) bool {
		_, err := os.Stat(p)
		return err == nil
	})
}

func TryShared(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
}

func InService() bool { service, err := svc.IsWindowsService(); return err == nil && service }

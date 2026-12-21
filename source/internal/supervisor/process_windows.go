package supervisor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Chansovisoth/Bonghos/internal/host"
)

var jobs sync.Map

func prepareJob(cmd *exec.Cmd) (func(), error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
	pending.Store(cmd, job)
	return func() {
		pending.Delete(cmd)
		if cmd.Process != nil {
			jobs.Delete(cmd.Process.Pid)
		}
		windows.CloseHandle(job)
	}, nil
}

var pending sync.Map

func activate(cmd *exec.Cmd) error {
	value, ok := pending.LoadAndDelete(cmd)
	if !ok {
		return nil
	}
	job := value.(windows.Handle)
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME, false, uint32(cmd.Process.Pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if err = windows.AssignProcessToJobObject(job, h); err != nil {
		return err
	}
	jobs.Store(cmd.Process.Pid, job)
	status, _, _ := windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess").Call(uintptr(h))
	if status != 0 {
		return fmt.Errorf("resume game: status %x", status)
	}
	return nil
}
func startTerminal(cmd *exec.Cmd) (*os.File, *os.File, error) { return startConsole(cmd, true) }
func group(pid int) (int, error)                              { return pid, nil }
func signalGroup(pid int, sig syscall.Signal) error {
	if job, ok := jobs.Load(pid); ok {
		return windows.TerminateJobObject(job.(windows.Handle), 1)
	}
	return os.ErrProcessDone
}
func (s *Supervisor) findJavaPID() int {
	if !s.cfg.Profile.Java || s.scriptPID <= 0 {
		return 0
	}
	// A Windows server pack starts cmd.exe, which in turn starts the JVM.
	// Only inspect processes assigned to this supervisor's own job.
	value, ok := jobs.Load(s.scriptPID)
	if !ok {
		return 0
	}
	var list struct {
		Assigned, Count uint32
		PIDs            [128]uintptr
	}
	if err := windows.QueryInformationJobObject(value.(windows.Handle), windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), nil); err != nil || list.Count > uint32(len(list.PIDs)) {
		return 0
	}
	for _, pid := range list.PIDs[:list.Count] {
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
		if err != nil {
			continue
		}
		var path [32768]uint16
		n := uint32(len(path))
		err = windows.QueryFullProcessImageName(h, 0, &path[0], &n)
		windows.CloseHandle(h)
		if err == nil && strings.EqualFold(filepath.Base(windows.UTF16ToString(path[:n])), "java.exe") {
			return int(pid)
		}
	}
	return 0
}
func processAlive(pid int) bool            { return pid > 0 && host.Alive(pid) }
func legacyGroupAlive(pid, group int) bool { return pid == group && processAlive(pid) }
func processIdentity(pid int) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	var created, exit, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &created, &exit, &kernel, &user) != nil || !processAlive(pid) {
		return ""
	}
	return fmt.Sprint(created.Nanoseconds())
}

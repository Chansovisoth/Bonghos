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

	"runtime"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/limits"
)

var jobs sync.Map

func prepareJob(cmd *exec.Cmd, s *Supervisor) (func(), error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	// The job contains only the game (assigned suspended, race-free);
	// the supervisor itself is never in the job, so a JobMemoryLimit
	// failure cannot take the supervisor down with the game.
	if err = setJobLimits(job, s.cfg.Limits.WindowsPlan(runtime.NumCPU())); err != nil {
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

// ----- lax limits: Job Object ---------------------------------------------
//
// CPU priority is the Job weight (1-9), hard cores become a hard CPU
// rate cap (hundredths of a percent of total CPU), RAM hard is
// JobMemoryLimit (commit). RAM target has no Windows squeeze: it is a
// notification/alert only and is labelled that way in the UI. Swap has
// no separate Windows knob (the commit cap already covers pagefile), so
// a swap setting is labelled ignored on Windows.

const (
	jobCPURateEnable      = 0x1
	jobCPURateWeightBased = 0x2
	jobCPURateHardCap     = 0x4
)

type jobCPURateControl struct {
	ControlFlags uint32
	Value        uint32 // CpuRate or Weight, per ControlFlags
}

func setJobLimits(job windows.Handle, plan limits.WindowsPlan) error {
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if plan.JobMemoryLimit > 0 {
		info.BasicLimitInformation.LimitFlags |= windows.JOB_OBJECT_LIMIT_JOB_MEMORY
		info.JobMemoryLimit = uintptr(plan.JobMemoryLimit)
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return fmt.Errorf("job extended limits: %w", err)
	}
	// Windows rejects a zero ControlFlags ("parameter is incorrect",
	// proven on windows-2025 CI), so clearing rate control sets the
	// normal weight 5 — the unrestricted default — instead.
	rate := jobCPURateControl{ControlFlags: jobCPURateEnable | jobCPURateWeightBased, Value: 5}
	switch {
	case plan.Weight > 0:
		rate.Value = uint32(plan.Weight)
	case plan.HardCapRate > 0:
		rate = jobCPURateControl{ControlFlags: jobCPURateEnable | jobCPURateHardCap, Value: plan.HardCapRate}
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectCpuRateControlInformation, uintptr(unsafe.Pointer(&rate)), uint32(unsafe.Sizeof(rate))); err != nil {
		return fmt.Errorf("job cpu rate control: %w", err)
	}
	return nil
}

func wrapLaunch(args, launchEnv []string, s *Supervisor) ([]string, string, limits.Status, []string, int) {
	cfg := s.cfg.Limits.Normalize()
	if !cfg.Active() {
		return args, "", limits.Status{State: "off", Platform: "windows-job"}, nil, 0
	}
	note := "game runs in a Job Object; supervisor is outside the job"
	if cfg.RAMMode == "target" {
		note += "; RAM target is notification/alert only on Windows (no squeeze)"
	}
	if cfg.SwapMode != "inherit" {
		note += "; swap setting ignored on Windows (commit cap covers pagefile)"
	}
	return args, "", limits.Status{State: "pending", Platform: "windows-job", Note: note}, nil, 0
}

func applyLimitsLive(s *Supervisor, next limits.Settings) error {
	s.mu.Lock()
	pid := s.scriptPID
	s.mu.Unlock()
	value, ok := jobs.Load(pid)
	if !ok {
		return fmt.Errorf("running game has no Job Object handle; restart required to apply limits")
	}
	return setJobLimits(value.(windows.Handle), next.WindowsPlan(runtime.NumCPU()))
}

func readLimitsStatus(s *Supervisor) (limits.Status, bool) {
	s.mu.Lock()
	pid := s.scriptPID
	prev := s.limitsStatus
	s.mu.Unlock()
	value, ok := jobs.Load(pid)
	if !ok {
		return limits.Status{}, false
	}
	job := value.(windows.Handle)
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	if err := windows.QueryInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil); err != nil {
		return limits.Status{}, false
	}
	st := limits.Status{State: "applied", Platform: "windows-job", Note: prev.Note,
		MemoryPeakBytes: int64(info.PeakJobMemoryUsed),
		UpdatedAt:       time.Now().UTC().Format(time.RFC3339)}
	// Current usage: sum working sets of job processes.
	var list struct {
		Assigned, Count uint32
		PIDs            [128]uintptr
	}
	if err := windows.QueryInformationJobObject(job, windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), nil); err == nil && list.Count <= uint32(len(list.PIDs)) {
		for _, p := range list.PIDs[:list.Count] {
			st.MemoryCurrentBytes += processWorkingSet(int(p))
		}
	}
	if st.MemoryCurrentBytes == 0 {
		st.MemoryCurrentBytes = st.MemoryPeakBytes
	}
	return st, true
}

func processWorkingSet(pid int) int64 {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	var counters struct {
		CB                         uint32
		PageFaultCount             uint32
		PeakWorkingSetSize         uintptr
		WorkingSetSize             uintptr
		QuotaPeakPagedPoolUsage    uintptr
		QuotaPagedPoolUsage        uintptr
		QuotaPeakNonPagedPoolUsage uintptr
		QuotaNonPagedPoolUsage     uintptr
		PagefileUsage              uintptr
		PeakPagefileUsage          uintptr
	}
	counters.CB = uint32(unsafe.Sizeof(counters))
	r, _, _ := windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo").Call(uintptr(h), uintptr(unsafe.Pointer(&counters)), uintptr(counters.CB))
	if r == 0 {
		return 0
	}
	return int64(counters.WorkingSetSize)
}

package supervisor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

func startTerminal(cmd *exec.Cmd) (*os.File, *os.File, error) {
	tty, err := pty.Start(cmd)
	if err != nil {
		return nil, nil, err
	}
	_ = pty.Setsize(tty, &pty.Winsize{Rows: 40, Cols: 160})
	if terminal, err := unix.IoctlGetTermios(int(tty.Fd()), unix.TCGETS); err == nil {
		terminal.Lflag &^= unix.ECHO | unix.ECHONL
		_ = unix.IoctlSetTermios(int(tty.Fd()), unix.TCSETS, terminal)
	}
	return tty, tty, nil
}
func group(pid int) (int, error)                    { return syscall.Getpgid(pid) }
func signalGroup(pid int, sig syscall.Signal) error { return syscall.Kill(-pid, sig) }
func prepareJob(cmd *exec.Cmd) (func(), error)      { return func() {}, nil }

// findJavaPID scans /proc for a java child of the script's process group.
func (s *Supervisor) findJavaPID() int {
	if s.pgid <= 0 {
		return 0
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	for _, e := range entries {
		pid := 0
		if _, err := fmt.Sscanf(e.Name(), "%d", &pid); err != nil || pid <= 0 {
			continue
		}
		commData, err := os.ReadFile(filepath.Join("/proc", e.Name(), "comm"))
		if err != nil || strings.TrimSpace(string(commData)) != "java" {
			continue
		}
		if pgid, err := syscall.Getpgid(pid); err == nil && pgid == s.pgid {
			return pid
		}
	}
	return 0
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	_, err := os.Stat(fmt.Sprintf("/proc/%d", pid))
	return err == nil
}

func legacyGroupAlive(pid, group int) bool {
	if pid <= 0 || group <= 0 || processIdentity(pid) == "" {
		return false
	}
	actual, err := syscall.Getpgid(pid)
	return err == nil && actual == group
}

// processIdentity includes the kernel boot ID and process start ticks so that
// an old state file cannot claim a recycled Linux PID.
func processIdentity(pid int) string {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return ""
	}
	end := strings.LastIndexByte(string(stat), ')')
	if end < 0 {
		return ""
	}
	fields := strings.Fields(string(stat[end+1:]))
	if len(fields) <= 19 || fields[0] == "Z" {
		return ""
	}
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(boot)) + ":" + fields[19]
}

func activate(cmd *exec.Cmd) error { return nil }

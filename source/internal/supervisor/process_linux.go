package supervisor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/limits"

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
func group(pid int) (int, error)                              { return syscall.Getpgid(pid) }
func signalGroup(pid int, sig syscall.Signal) error           { return syscall.Kill(-pid, sig) }
func prepareJob(cmd *exec.Cmd, s *Supervisor) (func(), error) { return func() {}, nil }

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

// ----- lax limits: game in its own systemd scope -------------------------
//
// The supervisor stays in bonghos-server@<id>.service; the game runs in a
// transient bonghos-game-<id>-<n>.scope created by systemd-run. CPUWeight/
// CPUQuota/MemoryHigh/MemoryMax/MemorySwapMax therefore apply to the game
// only, and a MemoryMax OOM kill cannot kill the supervisor. Without a
// systemd user manager the limits are labelled ignored-unsupported and
// the game launches unlimited rather than failing to start.

func systemdUserAvailable() bool {
	if os.Getenv("BONGHOS_NO_SYSTEMD") == "1" {
		return false
	}
	if _, err := exec.LookPath("systemd-run"); err != nil {
		return false
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "systemctl", "--user", "show-environment").Run() == nil
}

func wrapLaunch(args []string, s *Supervisor) ([]string, string, limits.Status) {
	cfg := s.cfg.Limits.Normalize()
	if !cfg.Active() {
		return args, "", limits.Status{State: "off", Platform: "linux-systemd-scope"}
	}
	if !systemdUserAvailable() {
		return args, "", limits.Status{State: "ignored-unsupported", Platform: "linux",
			Note: "no systemd user manager (cgroup limits unavailable); limits ignored on this host"}
	}
	unit := fmt.Sprintf("bonghos-game-%d-%d.scope", s.cfg.InstanceID, time.Now().UnixNano())
	wrapped := []string{"systemd-run", "--user", "--scope", "--quiet", "--collect", "--unit=" + unit}
	for _, prop := range cfg.LinuxProperties(s.cfg.HostSwapDefaultMB) {
		wrapped = append(wrapped, "-p", prop)
	}
	wrapped = append(wrapped, "--")
	wrapped = append(wrapped, args...)
	return wrapped, unit, limits.Status{State: "applied", Platform: "linux-systemd-scope", Unit: unit,
		Note: "game runs in its own systemd scope; supervisor is outside the game cgroup"}
}

func applyLimitsLive(s *Supervisor, next limits.Settings) error {
	s.mu.Lock()
	unit := s.limitsUnit
	s.mu.Unlock()
	if unit == "" {
		return errors.New("running game has no limits scope; restart required to apply limits")
	}
	args := []string{"--user", "set-property", "--runtime", unit}
	args = append(args, next.LinuxLiveProperties(s.cfg.HostSwapDefaultMB)...)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("apply limits to %s: %v: %s", unit, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func readLimitsStatus(s *Supervisor) (limits.Status, bool) {
	s.mu.Lock()
	unit := s.limitsUnit
	prev := s.limitsStatus
	s.mu.Unlock()
	if unit == "" {
		return limits.Status{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", "--user", "show", unit, "-p", "ControlGroup", "--value").Output()
	if err != nil {
		return limits.Status{}, false
	}
	cg := strings.TrimSpace(string(out))
	if cg == "" || !strings.HasPrefix(cg, "/") {
		return limits.Status{}, false
	}
	st, err := limits.ParseCgroup("/sys/fs/cgroup" + cg)
	if err != nil {
		return limits.Status{}, false
	}
	st.Unit = unit
	st.Note = prev.Note
	st.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return st, true
}

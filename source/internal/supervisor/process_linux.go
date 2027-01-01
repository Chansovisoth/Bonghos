package supervisor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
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

// systemdUserEnv returns the only session variables systemd-run needs
// to reach the user manager. The game launch environment is sanitized
// (panel credentials must not leak into the game), so these two are
// passed explicitly to the wrapper and stripped again before the game
// execs. Values are validated, or derived from the standard per-user
// runtime directory; anything else is treated as no user manager.
func systemdUserEnv() ([]string, bool) {
	uid := os.Getuid()
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if !validRuntimeDir(runtimeDir, uid) {
		runtimeDir = fmt.Sprintf("/run/user/%d", uid)
		if !validRuntimeDir(runtimeDir, uid) {
			return nil, false
		}
	}
	bus := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if !validBusAddress(bus, runtimeDir, uid) {
		bus = "unix:path=" + filepath.Join(runtimeDir, "bus")
		if !validBusAddress(bus, runtimeDir, uid) {
			// systemd can reach the user manager through
			// $XDG_RUNTIME_DIR/systemd/private without a session bus.
			private := filepath.Join(runtimeDir, "systemd", "private")
			if info, err := os.Lstat(private); err == nil && info.Mode()&os.ModeSocket != 0 {
				if stat, ok := info.Sys().(*syscall.Stat_t); ok && int(stat.Uid) == uid {
					return []string{"XDG_RUNTIME_DIR=" + runtimeDir}, true
				}
			}
			return nil, false
		}
	}
	return []string{"XDG_RUNTIME_DIR=" + runtimeDir, "DBUS_SESSION_BUS_ADDRESS=" + bus}, true
}

func validRuntimeDir(path string, uid int) bool {
	if path == "" || !filepath.IsAbs(path) || filepath.Clean(path) != path || !safeBusPath(path) {
		return false
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0o022 != 0 {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != uid {
		return false
	}
	resolved, err := filepath.EvalSymlinks(path)
	return err == nil && resolved == path
}

// safeBusPath rejects D-Bus address escaping and separators, so the
// literal path validated here is the path D-Bus will connect to.
func safeBusPath(path string) bool {
	for _, c := range path {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			c == '/' || c == '.' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func validBusAddress(address, runtimeDir string, uid int) bool {
	path, ok := strings.CutPrefix(address, "unix:path=")
	if !ok {
		return false
	}
	if i := strings.IndexByte(path, ','); i >= 0 {
		guid, found := strings.CutPrefix(path[i+1:], "guid=")
		if !found || len(guid) != 32 {
			return false
		}
		for _, c := range guid {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return false
			}
		}
		path = path[:i]
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Dir(path) != runtimeDir || !safeBusPath(path) {
		return false
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == uid
}

func systemctlUser(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "systemctl", args...)
	env, _ := systemdUserEnv()
	cmd.Env = append([]string{"PATH=/usr/local/bin:/usr/bin:/bin"}, env...)
	if home := os.Getenv("HOME"); filepath.IsAbs(home) {
		cmd.Env = append(cmd.Env, "HOME="+home)
	}
	return cmd
}

var systemdUserAvailableCheck = systemdUserAvailable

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
	if _, ok := systemdUserEnv(); !ok {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return systemctlUser(ctx, "--user", "show-environment").Run() == nil
}

// wrapLaunch returns the wrapped argv, scope unit, initial status, the
// session environment for the wrapper process only, and how many argv
// entries the wrapper added before the game command. Status stays
// pending until the scope is confirmed to exist.
func wrapLaunch(args, launchEnv []string, s *Supervisor) ([]string, string, limits.Status, []string, int) {
	cfg := s.cfg.Limits.Normalize()
	if !cfg.Active() {
		return args, "", limits.Status{State: "off", Platform: "linux-systemd-scope"}, nil, 0
	}
	env, envOK := systemdUserEnv()
	envBin, envErr := exec.LookPath("env")
	if !envOK || envErr != nil || !systemdUserAvailableCheck() {
		return args, "", limits.Status{State: "ignored-unsupported", Platform: "linux",
			Note: "no systemd user manager (cgroup limits unavailable); limits ignored on this host"}, nil, 0
	}
	unit := fmt.Sprintf("bonghos-game-%d-%d.scope", s.cfg.InstanceID, time.Now().UnixNano())
	wrapped := []string{"systemd-run", "--user", "--scope", "--quiet", "--collect", "--unit=" + unit}
	if systemdRunExpandFlag() {
		// systemd 258 expands $ variables in scope payload arguments by
		// default; game paths and launch assignments are literal and
		// must reach env/the game unrewritten.
		wrapped = append(wrapped, "--expand-environment=no")
	}
	for _, prop := range cfg.LinuxProperties(s.cfg.HostSwapDefaultMB) {
		wrapped = append(wrapped, "-p", prop)
	}
	// The bus variables reach systemd-run, then env strips them so the
	// game itself never sees the session bus. Launch environment
	// assignments (for example Terraria LD_LIBRARY_PATH) are applied by
	// env after the strip, so project-derived values never reach the
	// wrapper process itself.
	wrapped = append(wrapped, "--", envBin, "-u", "XDG_RUNTIME_DIR", "-u", "DBUS_SESSION_BUS_ADDRESS")
	for _, assignment := range launchEnv {
		if validEnvAssignment(assignment) {
			wrapped = append(wrapped, assignment)
		}
	}
	wrapped = append(wrapped, args...)
	wrapperEnv := []string{"PATH=/usr/local/bin:/usr/bin:/bin", "TERM=xterm-256color", "LANG=C.UTF-8"}
	if home := os.Getenv("HOME"); filepath.IsAbs(home) {
		wrapperEnv = append(wrapperEnv, "HOME="+home)
	}
	wrapperEnv = append(wrapperEnv, env...)
	return wrapped, unit, limits.Status{State: "pending", Platform: "linux-systemd-scope", Unit: unit,
		Note: "waiting for the systemd scope to be created"}, wrapperEnv, len(wrapped) - len(args)
}

// systemdRunExpandFlag reports whether this systemd-run accepts
// --expand-environment (systemd 254+). Older versions do not expand
// scope payload arguments, so omitting the flag there is correct and
// passing it would break the launch.
var systemdRunExpandFlag = sync.OnceValue(func() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemd-run", "--help").CombinedOutput()
	return err == nil && strings.Contains(string(out), "--expand-environment")
})

func validEnvAssignment(assignment string) bool {
	key, _, ok := strings.Cut(assignment, "=")
	if !ok || key == "" || strings.ContainsAny(assignment, "\r\n\x00") {
		return false
	}
	for i, c := range key {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || i > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return true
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
	out, err := systemctlUser(ctx, args...).CombinedOutput()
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
	out, err := systemctlUser(ctx, "--user", "show", unit, "-p", "ControlGroup", "--value").Output()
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

package supervisor

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/limits"
)

func TestSystemdUserEnvValidation(t *testing.T) {
	runtimeDir := t.TempDir()
	if err := os.Chmod(runtimeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	busPath := filepath.Join(runtimeDir, "bus")
	listener, err := net.Listen("unix", busPath)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	uid := os.Getuid()
	if !validRuntimeDir(runtimeDir, uid) {
		t.Fatal("owned 0700 runtime dir rejected")
	}
	if err := os.Chmod(runtimeDir, 0o777); err != nil {
		t.Fatal(err)
	}
	if validRuntimeDir(runtimeDir, uid) {
		t.Fatal("world-writable runtime dir accepted")
	}
	if err := os.Chmod(runtimeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if !validBusAddress("unix:path="+busPath, runtimeDir, uid) {
		t.Fatal("bus socket rejected")
	}
	if !validBusAddress("unix:path="+busPath+",guid=0123456789abcdef0123456789abcdef", runtimeDir, uid) {
		t.Fatal("bus socket with guid rejected")
	}
	for _, bad := range []string{
		"unix:abstract=/tmp/dbus-test",
		"unix:path=/etc/passwd",
		"unix:path=" + filepath.Join(runtimeDir, "missing"),
		"tcp:host=example.com,port=1234",
	} {
		if validBusAddress(bad, runtimeDir, uid) {
			t.Errorf("invalid bus address accepted: %s", bad)
		}
	}
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+busPath)
	env, ok := systemdUserEnv()
	if !ok || len(env) != 2 || env[0] != "XDG_RUNTIME_DIR="+runtimeDir {
		t.Fatalf("systemdUserEnv = %v, %v", env, ok)
	}
}

func TestWrapLaunchPendingAndStripsBusFromGame(t *testing.T) {
	runtimeDir := t.TempDir()
	if err := os.Chmod(runtimeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", filepath.Join(runtimeDir, "bus"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(runtimeDir, "bus"))
	old := systemdUserAvailableCheck
	systemdUserAvailableCheck = func() bool { return true }
	defer func() { systemdUserAvailableCheck = old }()

	sup := New(Config{InstanceID: 42, Limits: limits.Settings{
		CPUMode: "hard", CPUHardCores: 0.5, RAMMode: "hard", RAMMB: 512, SwapMode: "none",
	}})
	args := []string{"/bin/sh", "-c", "true"}
	wrapped, unit, status, env, offset := wrapLaunch(args, []string{"LD_LIBRARY_PATH=/srv/libs:/srv/libs/lib64"}, sup)
	if status.State != "pending" || unit == "" || len(env) < 2 {
		t.Fatalf("wrap = unit %q status %+v env %v", unit, status, env)
	}
	if offset != len(wrapped)-len(args) || wrapped[offset] != args[0] {
		t.Fatalf("offset %d wrapped %v", offset, wrapped)
	}
	joined := strings.Join(wrapped, " ")
	for _, want := range []string{"systemd-run --user --scope", "CPUQuota=50%", "MemoryMax=", "MemorySwapMax=0",
		"-u XDG_RUNTIME_DIR", "-u DBUS_SESSION_BUS_ADDRESS", "LD_LIBRARY_PATH=/srv/libs:/srv/libs/lib64"} {
		if !strings.Contains(joined, want) {
			t.Errorf("wrapped missing %q: %s", want, joined)
		}
	}
}

// Disposable scope proof on hosts with a user manager: the sanitized
// launch environment plus only the validated bus variables must create
// a real scope, the game must not see the bus variables, and the
// cgroup limits must be readable as applied.
func TestDisposableSystemdScopeEnforced(t *testing.T) {
	if !systemdUserAvailable() {
		t.Skip("no systemd user manager on this host")
	}
	sup := New(Config{InstanceID: 424242, Limits: limits.Settings{
		CPUMode: "hard", CPUHardCores: 0.5, RAMMode: "hard", RAMMB: 512, SwapMode: "none",
	}})
	script := `echo "XDG=${XDG_RUNTIME_DIR-unset} DBUS=${DBUS_SESSION_BUS_ADDRESS-unset}"; cat /proc/self/cgroup; sleep 30`
	wrapped, unit, status, env, _ := wrapLaunch([]string{"/bin/sh", "-c", script}, nil, sup)
	if status.State != "pending" || unit == "" {
		t.Fatalf("wrap status = %+v unit %q", status, unit)
	}
	cmd := exec.Command(wrapped[0], wrapped[1:]...)
	cmd.Env = env
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	sup.mu.Lock()
	sup.limitsUnit = unit
	sup.limitsStatus = status
	sup.mu.Unlock()

	ch := make(chan string, 1)
	go func() {
		var output strings.Builder
		buf := make([]byte, 4096)
		for !strings.Contains(output.String(), unit) {
			n, err := out.Read(buf)
			if n > 0 {
				output.Write(buf[:n])
			}
			if err != nil {
				break
			}
		}
		ch <- output.String()
	}()
	var output string
	select {
	case output = <-ch:
	case <-time.After(10 * time.Second):
		t.Fatal("scope produced no output")
	}
	if !strings.Contains(output, "XDG=unset DBUS=unset") {
		t.Fatalf("game saw bus variables or scope failed: %s", output)
	}
	if !strings.Contains(output, unit) {
		t.Fatalf("game not in scope %s: %s", unit, output)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		st, ok := readLimitsStatus(sup)
		if ok && st.State == "applied" && st.Unit == unit {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("limits status never applied: %+v ok=%v", st, ok)
		}
		time.Sleep(50 * time.Millisecond)
	}
	props, err := systemctlUser(context.Background(), "--user", "show", unit,
		"-p", "CPUQuotaPerSecUSec", "-p", "MemoryMax", "-p", "MemorySwapMax").Output()
	if err != nil {
		t.Fatalf("show scope properties: %v", err)
	}
	for _, want := range []string{"CPUQuotaPerSecUSec=500ms", "MemoryMax=536870912", "MemorySwapMax=0"} {
		if !strings.Contains(string(props), want) {
			t.Errorf("scope properties missing %q: %s", want, props)
		}
	}
	// Live apply against the real scope.
	if err := applyLimitsLive(sup, limits.Settings{
		CPUMode: "hard", CPUHardCores: 0.25, RAMMode: "hard", RAMMB: 256, SwapMode: "none",
	}); err != nil {
		t.Fatalf("live apply: %v", err)
	}
	props, err = systemctlUser(context.Background(), "--user", "show", unit,
		"-p", "CPUQuotaPerSecUSec", "-p", "MemoryMax", "-p", "MemorySwapMax").Output()
	if err != nil {
		t.Fatalf("show scope after live apply: %v", err)
	}
	for _, want := range []string{"CPUQuotaPerSecUSec=250ms", "MemoryMax=268435456", "MemorySwapMax=0"} {
		if !strings.Contains(string(props), want) {
			t.Errorf("live-applied properties missing %q: %s", want, props)
		}
	}
}

// systemd 258 expands $ variables in scope payload arguments by
// default. The wrapper must disable expansion where supported so
// literal game paths and launch assignments reach env unrewritten.
func TestWrapLaunchDisablesSystemdExpansion(t *testing.T) {
	runtimeDir := t.TempDir()
	if err := os.Chmod(runtimeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", filepath.Join(runtimeDir, "bus"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(runtimeDir, "bus"))
	oldCheck := systemdUserAvailableCheck
	systemdUserAvailableCheck = func() bool { return true }
	defer func() { systemdUserAvailableCheck = oldCheck }()
	oldFlag := systemdRunExpandFlag
	systemdRunExpandFlag = func() bool { return true }
	defer func() { systemdRunExpandFlag = oldFlag }()

	sup := New(Config{InstanceID: 43, Limits: limits.Settings{
		CPUMode: "hard", CPUHardCores: 0.5, RAMMode: "hard", RAMMB: 512, SwapMode: "none",
	}})
	wrapped, _, status, _, _ := wrapLaunch(
		[]string{"/srv/$HOME/game", "--name=${SERVER}"},
		[]string{"LD_LIBRARY_PATH=/srv/$LIB"}, sup)
	if status.State != "pending" {
		t.Fatalf("status = %+v, want pending", status)
	}
	joined := strings.Join(wrapped, " ")
	for _, want := range []string{"--expand-environment=no", "LD_LIBRARY_PATH=/srv/$LIB", "/srv/$HOME/game", "--name=${SERVER}"} {
		if !strings.Contains(joined, want) {
			t.Errorf("wrapped missing %q: %s", want, joined)
		}
	}
	if i := strings.Index(joined, "--expand-environment=no"); i > strings.Index(joined, " -- ") {
		t.Errorf("expand flag must precede --: %s", joined)
	}
}

// A scope-confirmation timeout while the game process is alive must
// stay pending, never failed: failed made Start report an error for a
// server that kept running.
func TestConfirmLimitsScopeTimeoutStaysPendingWhileAlive(t *testing.T) {
	sup := New(Config{Home: t.TempDir(), InstanceID: 44, RuntimeID: 44, Limits: limits.Settings{
		CPUMode: "hard", CPUHardCores: 0.5, RAMMode: "hard", RAMMB: 512, SwapMode: "none",
	}})
	sup.limitsUnit = "bonghos-game-nonexistent.scope"
	sup.limitsStatus = limits.Status{State: "pending", Platform: "linux-systemd-scope", Unit: sup.limitsUnit}
	sup.confirmLimitsScope(os.Getpid())
	if sup.limitsStatus.State != "pending" {
		t.Fatalf("limits state = %q, want pending while process alive", sup.limitsStatus.State)
	}
}

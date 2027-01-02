// Package systemd generates and manages Bonghos systemd user services. Normal operation never requires root; lingering is only ever
// explained, never enabled silently.
package systemd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/host"
)

const (
	ServiceControlPlane = "bonghos.service"
	ServicePlayit       = "bonghos-playit.service"
	ServiceMinecraft    = "bonghos-minecraft.service"
	ServerTemplate      = "bonghos-server@.service"
)

// unitDir returns ~/.config/systemd/user.
func unitDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "systemd", "user"), nil
}

// ControlPlaneUnit renders bonghos.service for the given runtime root.
func unitArgument(s string) string {
	return strconv.Quote(strings.ReplaceAll(s, "%", "%%"))
}

func ControlPlaneUnit(bonghosHome, binPath string) string {
	return fmt.Sprintf(`[Unit]
Description=Bonghos Game Server Control Panel
After=network.target

[Service]
Type=exec
Environment=%s
WorkingDirectory=%s
ExecStart=:%s --home %s serve
Restart=on-failure
RestartSec=5s
# Panel shutdown is bounded in code (~15s); without this systemd waits
# its ~90s default before SIGKILL when a stop wedges.
TimeoutStopSec=20s
NoNewPrivileges=true
PrivateTmp=true
ProtectControlGroups=true
ProtectKernelModules=true
ProtectKernelTunables=true
RestrictSUIDSGID=true

[Install]
WantedBy=default.target
`, unitArgument("BONGHOS_HOME="+bonghosHome), strings.ReplaceAll(bonghosHome, "%", "%%"), unitArgument(binPath), unitArgument(bonghosHome))
}

func ServerUnit(id int64) string { return fmt.Sprintf("bonghos-server@%d.service", id) }

// SupervisorUnit renders the template for server instances. Deliberately no [Install]
// section: the control plane starts it on demand / after validating autostart,
// so the game service is never unconditionally enabled at boot.
func SupervisorUnit(bonghosHome, binPath string, gracefulStopSeconds int) string {
	return fmt.Sprintf(`[Unit]
Description=Bonghos Supervisor %%i
StartLimitIntervalSec=120
StartLimitBurst=4
After=network.target

[Service]
Type=exec
Environment=%s
WorkingDirectory=%s
ExecStart=:%s --home %s supervisor --server %%i
Restart=on-failure
RestartSec=5s
KillMode=mixed
TimeoutStopSec=%d
NoNewPrivileges=true

# No [Install] section on purpose: started on demand by the Bonghos control
# plane, which validates the server and prevents duplicate starts.
`, unitArgument("BONGHOS_HOME="+bonghosHome), strings.ReplaceAll(bonghosHome, "%", "%%"), unitArgument(binPath), unitArgument(bonghosHome), gracefulStopSeconds+30)
}

// PlayitUnit renders the on-demand service for the shared host agent.
func PlayitUnit(home, bin string) string {
	return fmt.Sprintf(`[Unit]
Description=Bonghos Managed Playit.gg Agent
After=network-online.target
Wants=network-online.target

[Service]
Type=exec
Environment=%s
WorkingDirectory=%s
ExecStart=:%s --home %s playit-agent
Restart=always
RestartSec=5s
TimeoutStopSec=20s
NoNewPrivileges=true
PrivateTmp=true
RestrictSUIDSGID=true
`, unitArgument("BONGHOS_HOME="+home), strings.ReplaceAll(home, "%", "%%"), unitArgument(bin), unitArgument(home))
}

// Command is the process runner used by the user service manager.
var Command = host.HelperCommand

// Available reports whether a systemd user manager is reachable.
func Available() bool {
	if runtime.GOOS != "linux" || os.Getenv("BONGHOS_NO_SYSTEMD") == "1" {
		return false
	}
	return Command("systemctl", "--user", "show-environment").Run() == nil
}

// Install writes both unit files and reloads the user daemon.
func Install(bonghosHome string, gracefulStopSeconds int) error {
	if !filepath.IsAbs(bonghosHome) || strings.TrimSpace(bonghosHome) != bonghosHome || strings.ContainsAny(bonghosHome, "\r\n") {
		return errors.New("Bonghos home is not a valid systemd working directory")
	}
	dir, err := unitDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	binPath := filepath.Join(bonghosHome, "system", "bin", "bonghos")
	if _, err := os.Stat(binPath); err != nil {
		return fmt.Errorf("bonghos executable not found at %s", binPath)
	}
	if err := os.WriteFile(filepath.Join(dir, ServiceControlPlane),
		[]byte(ControlPlaneUnit(bonghosHome, binPath)), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, ServerTemplate),
		[]byte(SupervisorUnit(bonghosHome, binPath, gracefulStopSeconds)), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, ServicePlayit), []byte(PlayitUnit(bonghosHome, binPath)), 0o644); err != nil {
		return err
	}
	return DaemonReload()
}

// CheckHome prevents one installation from operating a different home's unit
// when both homes have the same numeric server ID.
func CheckHome(unit, home string) error {
	out, err := Command("systemctl", "--user", "show", "--property=WorkingDirectory", "--value", unit).Output()
	if err != nil {
		return fmt.Errorf("could not inspect %s: %w", unit, err)
	}
	path := strings.TrimSuffix(string(out), "\n")
	if !filepath.IsAbs(path) {
		return fmt.Errorf("%s is not configured for %s; run bonghos service repair", unit, home)
	}
	actual, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("%s is not configured for %s; run bonghos service repair", unit, home)
	}
	want, err := filepath.EvalSymlinks(home)
	if err != nil {
		return err
	}
	if actual != want {
		return fmt.Errorf("%s belongs to a different Bonghos home", unit)
	}
	return nil
}

func DaemonReload() error {
	return run("systemctl", "--user", "daemon-reload")
}

// Repair regenerates both units (after BONGHOS_HOME moves) then reloads.
func Repair(bonghosHome string, gracefulStopSeconds int) error {
	return Install(bonghosHome, gracefulStopSeconds)
}

// Uninstall stops and removes both unit files (data is untouched).
func Uninstall() error {
	run("systemctl", "--user", "stop", "bonghos-server@*.service")
	run("systemctl", "--user", "stop", ServiceMinecraft)
	run("systemctl", "--user", "stop", ServicePlayit)
	run("systemctl", "--user", "stop", ServiceControlPlane)
	run("systemctl", "--user", "disable", ServiceControlPlane)
	dir, err := unitDir()
	if err != nil {
		return err
	}
	os.Remove(filepath.Join(dir, ServiceControlPlane))
	os.Remove(filepath.Join(dir, ServiceMinecraft))
	os.Remove(filepath.Join(dir, ServicePlayit))
	os.Remove(filepath.Join(dir, ServerTemplate))
	return DaemonReload()
}

// Start / Stop / Enable / Status wrappers -------------------------------------

func Kill(unit string) error {
	if err := run("systemctl", "--user", "kill", "--signal=KILL", unit); err != nil {
		return err
	}
	return Stop(unit)
}

func Start(unit string) error   { return run("systemctl", "--user", "start", unit) }
func Stop(unit string) error    { return run("systemctl", "--user", "stop", unit) }
func Restart(unit string) error { return run("systemctl", "--user", "restart", unit) }
func Enable(unit string) error  { return run("systemctl", "--user", "enable", unit) }
func Disable(unit string) error { return run("systemctl", "--user", "disable", unit) }

// LoadedServers lists the supervisor units known to the current user manager.
func LoadedServers() ([]string, error) {
	cmd := Command("systemctl", "--user", "list-units", "--all", "--type=service",
		"--no-legend", "--plain", "--no-pager", "bonghos-server@*.service")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("list loaded game services: %w", err)
	}
	var units []string
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		unit := fields[0]
		idStr, ok := strings.CutPrefix(unit, "bonghos-server@")
		if !ok {
			continue
		}
		id, err := strconv.ParseInt(strings.TrimSuffix(idStr, ".service"), 10, 64)
		if err == nil && id > 0 && unit == ServerUnit(id) {
			units = append(units, unit)
		}
	}
	return units, nil
}

func Logs(unit string, lines int, follow bool) error {
	args := []string{"--user", "--unit", unit, "--lines", strconv.Itoa(lines), "--no-pager"}
	if follow {
		args = append(args, "--follow")
	}
	cmd := Command("journalctl", args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

// IsActive reports whether a unit is currently active.
func IsActive(unit string) bool {
	out, _ := Command("systemctl", "--user", "is-active", unit).CombinedOutput()
	return strings.TrimSpace(string(out)) == "active"
}

// IsEnabled reports whether a unit starts with the user manager.
func IsEnabled(unit string) (bool, error) {
	out, err := Command("systemctl", "--user", "is-enabled", unit).CombinedOutput()
	switch strings.TrimSpace(string(out)) {
	case "enabled", "enabled-runtime":
		return true, nil
	case "disabled", "static", "indirect", "masked", "generated", "transient":
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return false, nil
}

// State reports the short systemd service state.
func State(unit string) string {
	out, _ := Command("systemctl", "--user", "is-active", unit).Output()
	return strings.TrimSpace(string(out))
}

// Status returns human-readable unit status text.
func Status(unit string) string {
	out, _ := Command("systemctl", "--user", "status", "--no-pager", unit).CombinedOutput()
	return string(out)
}

func run(bin string, args ...string) error {
	cmd := Command(bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %v: %s", bin, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// LingerHint returns the exact command the user may run manually. Bonghos
// never runs it silently.
func LingerHint() (string, error) {
	u := os.Getenv("USER")
	if u == "" {
		return "", errors.New("cannot determine username")
	}
	return "sudo loginctl enable-linger " + u, nil
}

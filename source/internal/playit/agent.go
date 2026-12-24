package playit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/host"
)

var daemonVersionPattern = regexp.MustCompile(`(?i)\bv?(\d+\.\d+\.\d+(?:[-+][0-9a-z.-]+)?)\b`)

// FindDaemon locates the official Playit daemon without downloading or
// replacing software on the host. The Bonghos-local location allows a future
// installer to keep the dependency within BONGHOS_HOME.
func FindDaemon(home string) (string, error) {
	candidates := []string{
		filepath.Join(home, "system", "bin", "playitd"),
		"/opt/playit/playitd",
		"/usr/local/bin/playitd",
		"/usr/bin/playitd",
	}
	if runtime.GOOS == "windows" {
		candidates = []string{filepath.Join(home, "system", "bin", "playitd.exe")}
	}

	seen := map[string]bool{}
	for _, candidate := range candidates {
		if candidate == "" || seen[candidate] {
			continue
		}
		seen[candidate] = true
		if host.IsExecutable(candidate) {
			return candidate, nil
		}
	}
	return "", errors.New("official playitd executable not found")
}

func DaemonAvailable(home string) bool {
	_, err := FindDaemon(home)
	return err == nil
}

// DaemonVersion returns the official agent version used when registering a
// claim with Playit. The current official package exposes this through the
// `playit-cli version` subcommand; playitd itself does not expose a version
// flag. Legacy executable and flag forms remain as fallbacks for older
// supported packages.
func DaemonVersion(home string) (string, error) {
	probes := versionProbes(home)
	for _, probe := range probes {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		cmd := exec.CommandContext(ctx, probe.executable, probe.args...)
		cmd.Env = host.HelperEnvironment()
		output, _ := cmd.CombinedOutput()
		cancel()
		if version := parseDaemonVersion(string(output)); version != "" {
			return version, nil
		}
	}
	return "", errors.New("could not determine the installed official Playit agent version")
}

type versionProbe struct {
	executable string
	args       []string
}

func versionProbeCandidates(home, goos string) []string {
	if goos == "windows" {
		return []string{
			filepath.Join(home, "system", "bin", "playit-cli.exe"),
			filepath.Join(home, "system", "bin", "playit.exe"),
		}
	}
	return []string{
		filepath.Join(home, "system", "bin", "playit-cli"),
		filepath.Join(home, "system", "bin", "playit"),
		"/opt/playit/agent",
		"/opt/playit/playit-cli",
		"/opt/playit/playit",
		"/usr/local/bin/playit-cli",
		"/usr/local/bin/playit",
		"/usr/bin/playit-cli",
		"/usr/bin/playit",
	}
}

func versionProbes(home string) []versionProbe {
	cliCandidates := versionProbeCandidates(home, runtime.GOOS)

	probes := make([]versionProbe, 0, len(cliCandidates)*3+2)
	seen := map[string]bool{}
	for _, candidate := range cliCandidates {
		if !isExecutableFile(candidate) || seen[candidate] {
			continue
		}
		seen[candidate] = true
		probes = append(probes,
			versionProbe{executable: candidate, args: []string{"version"}},
			versionProbe{executable: candidate, args: []string{"--version"}},
			versionProbe{executable: candidate, args: []string{"-V"}},
		)
	}
	if daemon, err := FindDaemon(home); err == nil && !seen[daemon] {
		probes = append(probes,
			versionProbe{executable: daemon, args: []string{"--version"}},
			versionProbe{executable: daemon, args: []string{"-V"}},
		)
	}
	return probes
}

func isExecutableFile(path string) bool {
	return host.IsExecutable(path)
}

func parseDaemonVersion(output string) string {
	match := daemonVersionPattern.FindStringSubmatch(strings.TrimSpace(output))
	if len(match) < 2 {
		return ""
	}
	return match[1]
}

// CleanupRuntime removes only the credential and socket files created by the
// Bonghos-managed daemon. It also clears remnants after an unclean hard kill.
func CleanupRuntime(home string) {
	runtimeDir := filepath.Join(home, "system", "runtime", "playit")
	_ = os.Remove(filepath.Join(runtimeDir, "playit.toml"))
	if runtime.GOOS != "windows" {
		_ = os.Remove(filepath.Join(runtimeDir, "playitd.sock"))
	}
}

// RunManagedAgent runs the official daemon using a private runtime credential
// file. The long-lived credential remains encrypted in SQLite while stopped;
// it is materialized with mode 0600 only for the lifetime of the daemon.
func RunManagedAgent(ctx context.Context, home string, store *Store) error {
	daemon, err := FindDaemon(home)
	if err != nil {
		return err
	}
	secret, err := store.Secret()
	if err != nil {
		return err
	}
	runtimeDir := filepath.Join(home, "system", "runtime", "playit")
	if err := os.MkdirAll(runtimeDir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(runtimeDir, 0o700); err != nil {
		return err
	}
	secretPath := filepath.Join(runtimeDir, "playit.toml")
	socketPath := AgentSocketPath(home)
	logPath := filepath.Join(home, "system", "logs", "playit.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	CleanupRuntime(home)
	if err := os.WriteFile(secretPath, []byte("secret_key = "+strconv.Quote(secret)+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.Chmod(secretPath, 0o600); err != nil {
		_ = os.Remove(secretPath)
		return err
	}
	defer func() {
		_ = os.Remove(secretPath)
		if runtime.GOOS != "windows" {
			_ = os.Remove(socketPath)
		}
	}()

	cmd := exec.CommandContext(ctx, daemon,
		"--secret-path", secretPath,
		"--socket-path", socketPath,
		"--log-path", logPath)
	cmd.Env = host.HelperEnvironment()
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("playitd exited: %w", err)
	}
	return nil
}

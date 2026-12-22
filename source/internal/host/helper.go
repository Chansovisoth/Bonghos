package host

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// HelperPath searches only standard installation directories. Passing a
// name from a request is never supported.
func HelperPath(name string) (string, error) {
	if name == "" || name != filepath.Base(name) {
		return "", fmt.Errorf("invalid helper name: %q", name)
	}
	dirs := []string{"/usr/bin", "/usr/sbin", "/bin", "/sbin", "/usr/local/bin", "/usr/local/sbin"}
	if runtime.GOOS == "windows" {
		dirs = []string{filepath.Join(os.Getenv("SystemRoot"), "System32")}
		name += ".exe"
	}
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) {
			continue
		}
		path := filepath.Join(dir, name)
		if IsExecutable(path) {
			return path, nil
		}
	}
	return "", fmt.Errorf("helper %q is not installed in a trusted directory", name)
}

func IsExecutable(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() &&
		(runtime.GOOS == "windows" || info.Mode().Perm()&0o111 != 0 && info.Mode().Perm()&0o022 == 0)
}

func HelperEnvironment() []string {
	path := "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	if runtime.GOOS == "windows" {
		path = filepath.Join(os.Getenv("SystemRoot"), "System32")
	}
	env := []string{"PATH=" + path, "LANG=C.UTF-8"}
	for _, key := range strings.Fields("HOME USER LOGNAME TERM TMPDIR XDG_RUNTIME_DIR DBUS_SESSION_BUS_ADDRESS TMUX TMUX_TMPDIR SystemRoot TEMP TMP USERPROFILE LOCALAPPDATA APPDATA ProgramFiles COMSPEC PATHEXT") {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return env
}

func HelperCommand(name string, args ...string) *exec.Cmd {
	return HelperCommandContext(context.Background(), name, args...)
}

func HelperCommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	path, err := HelperPath(name)
	if err != nil {
		return &exec.Cmd{Err: err}
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = HelperEnvironment()
	return cmd
}

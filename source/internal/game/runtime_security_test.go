package game

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/minecraft"
)

func hostJavaFixture(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	path := filepath.Join(bin, "java")
	if err := os.WriteFile(path, []byte("unexecuted JDK fixture"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return path
}

func TestLaunchUsesHostJavaAndMinimalEnvironment(t *testing.T) {
	java := hostJavaFixture(t)
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", ".::"+os.Getenv("PATH")+":relative")
	for _, key := range []string{"JAVA_TOOL_OPTIONS", "BASH_ENV", "LD_PRELOAD", "PANEL_SECRET"} {
		t.Setenv(key, "private-marker")
	}
	for _, name := range []string{"java", "start.sh"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("unexecuted fixture"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	profile, _ := Lookup(ModdedJava)
	if err := os.Symlink("java", filepath.Join(dir, "link.sh")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"java", "link.sh", "../start.sh", filepath.Join(dir, "start.sh")} {
		if _, err := profile.Launch(dir, name, java, "", ""); err == nil {
			t.Errorf("accepted unexpected script selection %q", name)
		}
	}
	for _, selection := range []string{"./java", filepath.Join(dir, "java")} {
		if _, err := profile.Launch(dir, "start.sh", selection, "", ""); err == nil {
			t.Errorf("accepted project executable %q", selection)
		}
	}
	if err := os.Symlink(java, filepath.Join(dir, "jdk-link")); err != nil {
		t.Fatal(err)
	}
	if path, err := minecraft.ResolveJava(filepath.Join(dir, "jdk-link")); err != nil || path != java {
		t.Fatalf("expected canonical host path, got %q, %v", path, err)
	}
	launch, err := profile.Launch(dir, "start.sh", java, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(launch.Args, []string{"/bin/bash", "--noprofile", "--norc", "--", filepath.Join(dir, "start.sh")}) {
		t.Fatalf("unexpected launch arguments %q", launch.Args)
	}
	env := launch.Environment()
	if strings.Contains(strings.Join(env, "\n"), "private-marker") ||
		!slices.Contains(env, "PATH="+filepath.Dir(java)+":"+runtimePath) ||
		!slices.Contains(env, "JAVA="+java) {
		t.Fatal("game environment did not isolate host values or preserve the selected JDK")
	}
}

func TestSingleLineConsoleCommand(t *testing.T) {
	for _, raw := range []string{"", "   ", "list\n", "\rlist", "a\tb", "a\x00b", "a\u2028b", "a\u2029b", "\xff", strings.Repeat("é", 513)} {
		if _, err := ConsoleCommand(raw); err == nil {
			t.Errorf("accepted invalid command of %d bytes", len(raw))
		}
	}
	for _, raw := range []string{"  say hello 世界  ", strings.Repeat("é", 512)} {
		if cmd, err := ConsoleCommand(raw); err != nil || cmd != strings.TrimSpace(raw) {
			t.Errorf("printable command rejected or altered: %v", err)
		}
	}
}

package systemd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeneratedUnitsPassSystemdValidation(t *testing.T) {
	analyze, err := exec.LookPath("systemd-analyze")
	if err != nil {
		t.Skip("systemd-analyze is unavailable")
	}
	dir := t.TempDir()
	home := filepath.Join(dir, "test 100% home")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		ServiceControlPlane:         ControlPlaneUnit(home, "/bin/true"),
		"bonghos-server@17.service": SupervisorUnit(home, "/bin/true", 20),
		ServicePlayit:               PlayitUnit(home, "/bin/true"),
	} {
		unit := filepath.Join(dir, name)
		if err := os.WriteFile(unit, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if output, err := exec.Command(analyze, "verify", unit).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, output)
		}
	}
}

// The deploy/ templates are the manual-recovery copies of the generated
// units; they drifted once (hardening promised but not emitted, Playit
// Restart mismatch, no panel TimeoutStopSec). Keep them directive-equal.
func TestTemplatesMatchGeneratedUnits(t *testing.T) {
	home := "/home/test"
	cases := map[string]string{
		"bonghos.service.template":         ControlPlaneUnit(home, home+"/system/bin/bonghos"),
		"bonghos-playit.service.template":  PlayitUnit(home, home+"/system/bin/bonghos"),
		"bonghos-server@.service.template": SupervisorUnit(home, home+"/system/bin/bonghos", 20),
	}
	for name, generated := range cases {
		data, err := os.ReadFile(filepath.Join("..", "..", "..", "deploy", "systemd", name))
		if err != nil {
			t.Fatal(err)
		}
		want := unitDirectives(string(data))
		got := unitDirectives(strings.ReplaceAll(generated, home, "<resolved-root>"))
		if len(want) != len(got) {
			t.Fatalf("%s: template directives %v, generated %v", name, want, got)
		}
		for directive := range want {
			if !got[directive] {
				t.Errorf("%s: generated unit missing %q", name, directive)
			}
		}
	}
	if panel := ControlPlaneUnit(home, home+"/system/bin/bonghos"); !strings.Contains(panel, "TimeoutStopSec=20s") {
		t.Errorf("panel unit lacks TimeoutStopSec:\n%s", panel)
	}
}

func unitDirectives(unit string) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(unit, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		if strings.HasPrefix(line, "TimeoutStopSec=") && strings.Contains(line, "<") {
			line = "TimeoutStopSec=<configured>"
		} else if strings.HasPrefix(line, "TimeoutStopSec=") && strings.Contains(line, "50") {
			line = "TimeoutStopSec=<configured>"
		}
		out[line] = true
	}
	return out
}

package systemd

import (
	"os"
	"os/exec"
	"path/filepath"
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

package app

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/game"
)

// Phase 5: a manual jar swap outside the panel surfaces as version
// drift in Configuration and version-gated settings follow the proven
// version instead of the stale stored one.
func TestPhase5VersionDriftWarning(t *testing.T) {
	e := newTestEnv(t)
	const pass = "correct horse battery"
	owner := e.newClient()
	owner.mustLogin("owner", pass, e.createUser("owner", pass, authorization.RoleOwner))
	inst := phase1Fixture(t, e, "drift-java", game.VanillaJava,
		"motd=Test\nlevel-name=world\npvp=true\n", nil)
	inst.MinecraftVersion = "1.21.8"
	if err := e.app.Instances.Update(inst); err != nil {
		t.Fatal(err)
	}
	// Plant a server.jar proving 1.21.11, as after a manual swap.
	root := inst.AbsoluteDir(e.app.Home)
	f, err := os.Create(filepath.Join(root, "server.jar"))
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("version.json")
	_, _ = w.Write([]byte(`{"id":"1.21.11"}`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	prefix := "/api/servers/" + itoa(inst.ID)
	n, b := owner.do("GET", prefix+"/configuration", nil, nil)
	if n != 200 || !strings.Contains(b, `"version_drift"`) ||
		!strings.Contains(b, "1.21.8") || !strings.Contains(b, "1.21.11") ||
		!strings.Contains(b, `"minecraft_version":"1.21.11"`) {
		t.Fatalf("drift payload: %d %s", n, b)
	}
	// pvp property is unsupported at the proven version.
	if !strings.Contains(b, `"pvp_property":{"state":"unsupported"`) {
		t.Fatalf("pvp capability did not follow proven version: %s", b)
	}
}

// Phase 5: provider downloads refuse to run without a hash to verify.
func TestPhase5DownloadVerifiedRequiresHash(t *testing.T) {
	e := newTestEnv(t)
	err := e.app.downloadVerified(t.Context(), "op", "https://example.invalid/x.jar",
		filepath.Join(t.TempDir(), "x.jar"), []string{"example.invalid"}, "", 1<<20)
	if err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("empty hash accepted: %v", err)
	}
}

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
)

// B6: a Terraria world selected from inside config/ is secret-bearing by
// its project-relative path even though the scan root is the .wld file.
func TestTerrariaWorldInConfigDownloadOwnerOnly(t *testing.T) {
	e := newTestEnv(t)
	const pass = "correct horse battery"
	owner := e.newClient()
	owner.mustLogin("owner", pass, e.createUser("owner", pass, authorization.RoleOwner))
	member := e.newClient()
	member.mustLogin("member", pass, e.createUser("member", pass, authorization.RoleMember))
	perms := []string{string(authorization.PermServerView), string(authorization.PermFilesManage)}
	if n, b := putRolePermissions(owner, "member", perms, 0, nil); n != 200 {
		t.Fatal(n, b)
	}
	inst := &instance.Instance{Slug: "terraria-config-world", DisplayName: "terraria-config-world",
		ServerType: game.Terraria, SourceType: "existing-directory",
		ServerDirectory: instance.RelativeDirFor("terraria-config-world")}
	if err := e.app.Instances.Create(inst); err != nil {
		t.Fatal(err)
	}
	root := inst.AbsoluteDir(e.app.Home)
	for path, body := range map[string]string{
		"serverconfig.txt":    "world=config/world.wld\n",
		"config/world.wld":    "world-fixture",
		"config/settings.yml": "api-key: terraria-fixture-secret\n",
	} {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	prefix := "/api/servers/" + itoa(inst.ID)
	if n, b := member.do("GET", prefix+"/world.zip", nil, nil); n != 403 ||
		strings.Contains(b, "world-fixture") {
		t.Errorf("non-owner Terraria config world download: %d, want 403", n)
	}
	if n, _ := owner.do("GET", prefix+"/world.zip", nil, nil); n != 200 {
		t.Errorf("owner Terraria config world download: %d, want 200", n)
	}
}

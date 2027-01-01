package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
)

// B5 (existing copies): the durable console log may hold Hytale device
// codes from older supervisors; Files Manage must not read it as non-owner.
func TestNonOwnerCannotReadConsoleLog(t *testing.T) {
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
	inst, root := roadmapFixture(t, e, "console-log")
	if err := os.MkdirAll(filepath.Join(root, "logs"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "logs", "bonghos-console.log"),
		[]byte("Enter code: FIXTURE-CODE\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	prefix := "/api/servers/" + itoa(inst.ID)
	for _, route := range []string{"/files/content?path=logs/bonghos-console.log",
		"/files/download?path=logs/bonghos-console.log"} {
		if n, b := member.do("GET", prefix+route, nil, nil); n != 403 || strings.Contains(b, "FIXTURE-CODE") {
			t.Errorf("non-owner %s: %d, want 403 without device code", route, n)
		}
	}
}

// B6: a Terraria world selected from inside config/ is secret-bearing by
// its project-relative path even though the scan root is the .wld file.

package app

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
)

// B2: the secret guard must classify the canonical/resolved path the file
// manager will actually open, not the raw supplied spelling.
func TestNonOwnerSecretGuardCanonicalAndSymlink(t *testing.T) {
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
	inst, root := roadmapFixture(t, e, "secret-alias")
	prefix := "/api/servers/" + itoa(inst.ID)
	if err := os.Symlink("server.properties", filepath.Join(root, "notes.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink("config", filepath.Join(root, "cfg-link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "config", "plugin.yml"),
		[]byte("api-key: alias-fixture-secret\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		" server.properties", "./server.properties", "world/../server.properties",
		"notes.txt", "cfg-link/plugin.yml",
	} {
		q := url.QueryEscape(path)
		if n, b := member.do("GET", prefix+"/files/content?path="+q, nil, nil); n != 403 ||
			strings.Contains(b, "fixture-rcon-secret") || strings.Contains(b, "alias-fixture-secret") {
			t.Errorf("non-owner read %q: %d, want 403 without secret", path, n)
		}
		if n, b := member.do("GET", prefix+"/files/download?path="+q, nil, nil); n != 403 ||
			strings.Contains(b, "fixture-rcon-secret") || strings.Contains(b, "alias-fixture-secret") {
			t.Errorf("non-owner download %q: %d, want 403 without secret", path, n)
		}
	}
	// Writing through a symlink alias into a secret directory is refused too.
	if n, _ := member.do("POST", prefix+"/files/mkdir",
		map[string]any{"path": "cfg-link/planted"}, nil); n != 403 {
		t.Errorf("non-owner mkdir through secret-dir symlink: %d, want 403", n)
	}
}

// B5 (existing copies): the durable console log may hold Hytale device
// codes from older supervisors; Files Manage must not read it as non-owner.

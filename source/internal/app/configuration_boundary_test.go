package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
)

func TestStructuredConfigurationBoundary(t *testing.T) {
	e := newTestEnv(t)
	const pass = "correct horse battery"
	o := e.newClient()
	o.mustLogin("owner", pass, e.createUser("owner", pass, authorization.RoleOwner))
	c := e.newClient()
	c.mustLogin("member", pass, e.createUser("member", pass, authorization.RoleMember))
	if n, b := putRolePermissions(o, "member", []string{string(authorization.PermServerView), string(authorization.PermConfigManage)}, 0, nil); n != 200 {
		t.Fatal(n, b)
	}
	inst := createScopedFixture(t, e.app, "project")
	root := inst.AbsoluteDir(e.app.Home)
	path := filepath.Join(root, "server.properties")
	if err := os.WriteFile(path, []byte("motd=hello\nonline-mode=true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	prefix := "/api/servers/" + itoa(inst.ID) + "/configuration/"
	for _, tc := range []struct {
		k, v   string
		status int
	}{
		{"motd", "Good morning", 200}, {"motd", "line\nbreak", 400}, {"online-mode", "false", 400}, {"unsupported", "1", 400},
	} {
		if n, b := c.do("POST", prefix+"property", map[string]string{"key": tc.k, "value": tc.v}, nil); n != tc.status {
			t.Fatal(tc, n, b)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "motd=Good morning\nonline-mode=true\n" {
		t.Fatal(string(data), err)
	}
	if n, _ := c.do("POST", prefix+"jvm", map[string]string{"xms": "1G", "xmx": "2\nG"}, nil); n != 400 {
		t.Fatal(n)
	}
	if e.app.applyJVMMemory(inst, "2G", "8589934592G") == nil {
		t.Fatal("accepted invalid memory")
	}
}

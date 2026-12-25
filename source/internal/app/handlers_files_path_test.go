package app

import (
	"net/http"
	"path/filepath"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
)

func TestFilePathExposesFilesystemPathOnlyWithFilesPermission(t *testing.T) {
	env := newTestEnv(t)
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)
	inst := createScopedFixture(t, env.app, "moon")
	if err := env.app.Instances.SetActive(inst.ID); err != nil {
		t.Fatal(err)
	}

	var out struct {
		Path string `json:"path"`
	}
	status, body := owner.do(http.MethodGet, "/api/files/path?path=world/region", nil, &out)
	want := filepath.Join(inst.AbsoluteDir(env.home), "world", "region")
	if status != 200 || out.Path != want {
		t.Fatalf("project path: %d %s, want %q", status, body, want)
	}

	out.Path = ""
	status, body = owner.do(http.MethodGet, "/api/files/path?root=servers&path=minecraft-java", nil, &out)
	want = filepath.Join(env.home, config.DirServers, "minecraft-java")
	if status != 200 || out.Path != want {
		t.Fatalf("servers root path: %d %s, want %q", status, body, want)
	}

	if status, body := owner.do(http.MethodGet, "/api/files/path?path=../escape", nil, nil); status != 400 {
		t.Fatalf("escape path: %d %s, want 400", status, body)
	}

	memberSecret := env.createUser("member", "correct horse battery", authorization.RoleMember)
	member := env.newClient()
	member.mustLogin("member", "correct horse battery", memberSecret)
	if status, body := member.do(http.MethodGet, "/api/files/path?path=world", nil, nil); status != 403 {
		t.Fatalf("member without files permission: %d %s, want 403", status, body)
	}
}

package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/instance"
)

// Phase 0a-i reproduction fixtures (disposable): secret exposure to a
// non-owner role holding assignable permissions, and world-reset
// resurrection of Paper dimension siblings.

func roadmapFixture(t *testing.T, e *testEnv, slug string) (*instance.Instance, string) {
	t.Helper()
	inst := &instance.Instance{Slug: slug, DisplayName: slug, ServerType: "minecraft-java-vanilla",
		SourceType: "existing-directory", ServerDirectory: instance.RelativeDirFor(slug)}
	if err := e.app.Instances.Create(inst); err != nil {
		t.Fatal(err)
	}
	root := inst.AbsoluteDir(e.app.Home)
	for path, body := range map[string]string{
		"server.properties":          "motd=Test\nlevel-name=world\nwhite-list=true\npvp=true\nrcon.password=fixture-rcon-secret\nmanagement-server-secret=fixture-mgmt-secret\n",
		"world/level.dat":            "overworld",
		"world/session.lock":         "lock",
		"world/playerdata/a.dat":     "player",
		"world_nether/level.dat":     "nether",
		"world_nether/session.lock":  "lock",
		"world_the_end/level.dat":    "end",
		"world_backup_old/level.dat": "unrelated",
		"whitelist.json":             "[]",
	} {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.app.Instances.SetActive(inst.ID); err != nil {
		t.Fatal(err)
	}
	return inst, root
}

func TestNonOwnerSecretMatrix(t *testing.T) {
	e := newTestEnv(t)
	const pass = "correct horse battery"
	owner := e.newClient()
	owner.mustLogin("owner", pass, e.createUser("owner", pass, authorization.RoleOwner))
	member := e.newClient()
	member.mustLogin("member", pass, e.createUser("member", pass, authorization.RoleMember))
	perms := []string{string(authorization.PermServerView), string(authorization.PermConfigManage),
		string(authorization.PermFilesManage), string(authorization.PermBackupsView),
		string(authorization.PermBackupsCreate), string(authorization.PermBackupsRestore)}
	if n, b := putRolePermissions(owner, "member", perms, 0, nil); n != 200 {
		t.Fatal(n, b)
	}
	inst, _ := roadmapFixture(t, e, "secret-matrix")
	prefix := "/api/servers/" + itoa(inst.ID)

	// Configuration API must mask secret values for non-owners.
	if n, b := member.do("GET", prefix+"/configuration", nil, nil); n != 200 ||
		strings.Contains(b, "fixture-rcon-secret") || strings.Contains(b, "fixture-mgmt-secret") {
		t.Errorf("config GET leaked secret to non-owner: %d", n)
	}
	// Owner config GET is masked too; reveal is explicit and audited.
	if n, b := owner.do("GET", prefix+"/configuration", nil, nil); n != 200 ||
		strings.Contains(b, "fixture-rcon-secret") {
		t.Errorf("owner config GET should mask secret values: %d", n)
	}
	if n, b := owner.do("GET", prefix+"/configuration/secrets", nil, nil); n != 200 ||
		!strings.Contains(b, "fixture-rcon-secret") {
		t.Errorf("owner secret reveal should include values: %d", n)
	}
	if n, b := member.do("GET", prefix+"/configuration/secrets", nil, nil); n != 403 ||
		strings.Contains(b, "fixture-rcon-secret") {
		t.Errorf("non-owner secret reveal must be refused: %d", n)
	}
	// File manager must not bypass the config masking.
	if n, b := member.do("GET", prefix+"/files/content?path=server.properties", nil, nil); n == 200 ||
		strings.Contains(b, "fixture-rcon-secret") {
		t.Errorf("file read leaked secret file to non-owner: %d", n)
	}
	if n, b := member.do("GET", prefix+"/files/download?path=server.properties", nil, nil); n == 200 ||
		strings.Contains(b, "fixture-rcon-secret") {
		t.Errorf("file download leaked secret file to non-owner: %d", n)
	}
	// Secret-bearing backup download is owner-only; listing flags it.
	rec, err := e.app.RunBackup(context.Background(), inst, backup.TypeWorld, "offline", "manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := member.do("GET", prefix+"/backups/"+rec.BackupID+"/download", nil, nil); n == 200 {
		t.Errorf("secret-bearing backup downloadable by non-owner")
	}
	if n, b := member.do("GET", prefix+"/backups", nil, nil); n != 200 ||
		!strings.Contains(b, `"secret_bearing":true`) {
		t.Errorf("backup list should flag secret-bearing backup: %d %s", n, b)
	}
	if n, _ := owner.do("GET", prefix+"/backups/"+rec.BackupID+"/download", nil, nil); n != 200 {
		t.Errorf("owner backup download: %d", n)
	}
	// Whole-server download contains server.properties: owner-only.
	if n, _ := member.do("GET", prefix+"/download", nil, nil); n == 200 {
		t.Errorf("whole-server download allowed for non-owner despite secrets")
	}
}

func TestWorldResetRemovesPaperSiblings(t *testing.T) {
	e := newTestEnv(t)
	const pass = "correct horse battery"
	owner := e.newClient()
	owner.mustLogin("owner", pass, e.createUser("owner", pass, authorization.RoleOwner))
	inst, root := roadmapFixture(t, e, "reset-siblings")
	prefix := "/api/servers/" + itoa(inst.ID)
	if n, b := owner.do("POST", prefix+"/world/reset", map[string]any{"confirm": true}, nil); n != 200 {
		t.Fatalf("reset: %d %s", n, b)
	}
	for _, gone := range []string{"world", "world_nether", "world_the_end"} {
		if _, err := os.Stat(filepath.Join(root, gone)); !os.IsNotExist(err) {
			t.Errorf("%s survived world reset (resurrection)", gone)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "world_backup_old", "level.dat")); err != nil {
		t.Errorf("unrelated world_backup_old must survive reset: %v", err)
	}
	// The protected pre-reset backup must contain the full scope.
	list, err := e.app.Backups.List(inst.ID)
	if err != nil || len(list) != 1 || !list[0].Protected {
		t.Fatalf("pre-reset backup: %+v %v", list, err)
	}
	preview, err := e.app.Backups.StoredPreview(list[0])
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, entry := range preview.Entries {
		paths[entry.Path] = true
	}
	for _, want := range []string{"world", "world_nether", "world_the_end"} {
		if !paths[want] {
			t.Errorf("pre-reset backup missing %s (entries %v)", want, paths)
		}
	}
	if paths["world_backup_old"] {
		t.Errorf("pre-reset backup wrongly includes world_backup_old")
	}
}

// Loona pre-stable review: whole secret directories (keys/config/plugins)
// must be owner-only in the file manager, not only their children.
func TestNonOwnerSecretDirectoryMatrix(t *testing.T) {
	e := newTestEnv(t)
	const pass = "correct horse battery"
	owner := e.newClient()
	owner.mustLogin("owner", pass, e.createUser("owner", pass, authorization.RoleOwner))
	member := e.newClient()
	member.mustLogin("member", pass, e.createUser("member", pass, authorization.RoleMember))
	perms := []string{string(authorization.PermServerView), string(authorization.PermConfigManage),
		string(authorization.PermFilesManage), string(authorization.PermBackupsView),
		string(authorization.PermBackupsCreate), string(authorization.PermBackupsRestore)}
	if n, b := putRolePermissions(owner, "member", perms, 0, nil); n != 200 {
		t.Fatal(n, b)
	}
	inst, root := roadmapFixture(t, e, "secret-dirs")
	prefix := "/api/servers/" + itoa(inst.ID)
	for path, body := range map[string]string{
		"keys/identity.key":                 "key-fixture",
		"config/default/secrets.json":       `{"api-key":"dir-fixture-secret"}`,
		"config/plugin.yml":                 "api-key: dir-fixture-secret\n",
		"plugins/Essentials/config.yml":     "webhook-url: dir-fixture-secret\n",
		"plugins/Essentials/Essentials.jar": "jar",
	} {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"keys", "config", "plugins"} {
		if n, b := member.do("GET", prefix+"/files?path="+dir, nil, nil); n != 403 || strings.Contains(b, "config.yml") {
			t.Errorf("non-owner listed %s: %d %s", dir, n, b)
		}
		if n, _ := member.do("POST", prefix+"/files/rename",
			map[string]any{"from": dir, "to": dir + "2"}, nil); n != 403 {
			t.Errorf("non-owner renamed %s: %d", dir, n)
		}
		if n, _ := member.do("POST", prefix+"/files/copy-file",
			map[string]any{"from": dir, "to": dir + "2"}, nil); n != 403 {
			t.Errorf("non-owner copied %s: %d", dir, n)
		}
		if n, _ := member.do("POST", prefix+"/files/delete",
			map[string]any{"path": dir, "confirm": true}, nil); n != 403 {
			t.Errorf("non-owner deleted %s: %d", dir, n)
		}
		if n, _ := member.do("POST", prefix+"/files/mkdir",
			map[string]any{"path": dir + "/planted"}, nil); n != 403 {
			t.Errorf("non-owner created directory inside %s: %d", dir, n)
		}
		if _, err := os.Stat(filepath.Join(root, dir)); err != nil {
			t.Errorf("%s missing after non-owner attempts: %v", dir, err)
		}
		if _, err := os.Stat(filepath.Join(root, dir+"2")); !os.IsNotExist(err) {
			t.Errorf("%s2 was created by non-owner copy/rename", dir)
		}
	}
	// Reading a plugin config file directly must not leak its secret.
	if n, b := member.do("GET", prefix+"/files/content?path=plugins/Essentials/config.yml", nil, nil); n != 403 ||
		strings.Contains(b, "dir-fixture-secret") {
		t.Errorf("non-owner read plugin config: %d", n)
	}
	// Search must not reveal secret-directory contents to non-owners.
	if n, b := member.do("GET", prefix+"/files?q=config.yml", nil, nil); n == 200 &&
		strings.Contains(b, "plugins/Essentials/config.yml") {
		t.Errorf("search revealed secret path to non-owner: %s", b)
	}
	// A plain parent folder containing a nested secret is owner-only
	// to delete/rename/copy, even though its own name is harmless.
	if err := os.MkdirAll(filepath.Join(root, "data"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "data", ".env"), []byte("api-key=x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, _ := member.do("POST", prefix+"/files/delete",
		map[string]any{"path": "data", "confirm": true}, nil); n != 403 {
		t.Errorf("non-owner deleted folder containing secret: %d", n)
	}
	if n, _ := member.do("POST", prefix+"/files/rename",
		map[string]any{"from": "data", "to": "data2"}, nil); n != 403 {
		t.Errorf("non-owner renamed folder containing secret: %d", n)
	}
	// World download is fine while the world is clean, owner-only once
	// a secret file lives inside the world scope.
	if n, _ := member.do("GET", prefix+"/world.zip", nil, nil); n != 200 {
		t.Errorf("non-owner clean world download: %d", n)
	}
	if err := os.MkdirAll(filepath.Join(root, "world", "config"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "world", "config", "secret.yml"),
		[]byte("api-key: dir-fixture-secret"), 0o640); err != nil {
		t.Fatal(err)
	}
	if n, b := member.do("GET", prefix+"/world.zip", nil, nil); n != 403 ||
		strings.Contains(b, "dir-fixture-secret") {
		t.Errorf("non-owner world download with nested secret: %d", n)
	}
	// Owner keeps full access.
	if n, _ := owner.do("GET", prefix+"/files?path=plugins", nil, nil); n != 200 {
		t.Errorf("owner list plugins: %d", n)
	}
}

// Whole-server download detection must not be shallow: a server whose
// only secrets live in plugins/ (or a nested .env) is still owner-only.
func TestServerContainsSecretsDeep(t *testing.T) {
	for name, files := range map[string][]string{
		"plugins only": {"plugins/Essentials/config.yml"},
		"config only":  {"config/plugin.yml"},
		"nested env":   {"mods/example/.env"},
		"nested key":   {"data/tls/cert.pem"},
		"velocity":     {"velocity.toml"},
		"paper global": {"config/paper-global.yml"},
		"clean":        {"world/level.dat", "whitelist.json"},
	} {
		root := t.TempDir()
		for _, f := range files {
			full := filepath.Join(root, f)
			if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte("x"), 0o640); err != nil {
				t.Fatal(err)
			}
		}
		want := name != "clean"
		if got := serverContainsSecrets(root); got != want {
			t.Errorf("%s: serverContainsSecrets=%v want %v", name, got, want)
		}
	}
}

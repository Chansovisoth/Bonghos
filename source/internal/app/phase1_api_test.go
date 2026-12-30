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

func phase1Fixture(t *testing.T, e *testEnv, slug, serverType, props string, files map[string]string) *instance.Instance {
	t.Helper()
	inst := &instance.Instance{Slug: slug, DisplayName: slug, ServerType: serverType,
		SourceType: "existing-directory", ServerDirectory: instance.RelativeDirFor(slug)}
	if err := e.app.Instances.Create(inst); err != nil {
		t.Fatal(err)
	}
	root := inst.AbsoluteDir(e.app.Home)
	if err := os.MkdirAll(root, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "server.properties"), []byte(props), 0o640); err != nil {
		t.Fatal(err)
	}
	for path, body := range files {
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
	return inst
}

func TestPhase1LockedCreationSettingsAPI(t *testing.T) {
	e := newTestEnv(t)
	const pass = "correct horse battery"
	owner := e.newClient()
	owner.mustLogin("owner", pass, e.createUser("owner", pass, authorization.RoleOwner))
	inst := phase1Fixture(t, e, "locked-java", game.VanillaJava,
		"motd=Test\nlevel-name=world\nlevel-seed=111\nlevel-type=minecraft:normal\nhardcore=false\n",
		map[string]string{"world/level.dat": "x"})
	inst.MinecraftVersion = "1.21.8"
	if err := e.app.Instances.Update(inst); err != nil {
		t.Fatal(err)
	}
	prefix := "/api/servers/" + itoa(inst.ID)
	if n, b := owner.do("GET", prefix+"/configuration", nil, nil); n != 200 ||
		!strings.Contains(b, `"world_exists":true`) || !strings.Contains(b, `"level-type"`) ||
		!strings.Contains(b, `"editor_fields"`) {
		t.Fatalf("config GET lock/catalog state: %d %s", n, b)
	}
	// Locked keys refuse changes once the world exists.
	for _, kv := range [][2]string{{"level-seed", "222"}, {"hardcore", "true"}, {"level-type", "minecraft:flat"}} {
		if n, b := owner.do("POST", prefix+"/configuration/property",
			map[string]any{"key": kv[0], "value": kv[1]}, nil); n != 409 || !strings.Contains(b, "locked") {
			t.Errorf("locked %s change: %d %s", kv[0], n, b)
		}
	}
	// Unchanged locked value and ordinary fields still save; invalid rejected.
	if n, b := owner.do("POST", prefix+"/configuration/property",
		map[string]any{"key": "level-seed", "value": "111"}, nil); n != 200 {
		t.Errorf("unchanged locked value: %d %s", n, b)
	}
	if n, b := owner.do("POST", prefix+"/configuration/property",
		map[string]any{"key": "spawn-protection", "value": "16"}, nil); n != 200 {
		t.Errorf("curated field save: %d %s", n, b)
	}
	if n, _ := owner.do("POST", prefix+"/configuration/property",
		map[string]any{"key": "spawn-protection", "value": "-5"}, nil); n != 400 {
		t.Errorf("invalid curated value accepted: %d", n)
	}
}

func TestPhase1BedrockPermissionActionAPI(t *testing.T) {
	e := newTestEnv(t)
	const pass = "correct horse battery"
	owner := e.newClient()
	owner.mustLogin("owner", pass, e.createUser("owner", pass, authorization.RoleOwner))
	inst := phase1Fixture(t, e, "bedrock-perms", game.Bedrock,
		"server-name=Test\nlevel-name=Bedrock level\nallow-list=true\n",
		map[string]string{
			"allowlist.json":   `[{"name":"DemoPlayer","xuid":"123456789","ignoresPlayerLimit":false}]`,
			"permissions.json": `[]`,
		})
	prefix := "/api/servers/" + itoa(inst.ID)
	// Set by gamertag while stopped: resolves XUID from allowlist.
	if n, b := owner.do("POST", prefix+"/players/action",
		map[string]any{"username": "DemoPlayer", "action": "permission_set", "permission": "operator"}, nil); n != 200 {
		t.Fatalf("permission_set: %d %s", n, b)
	}
	if n, b := owner.do("GET", prefix+"/players", nil, nil); n != 200 ||
		!strings.Contains(b, `"bedrock_permissions"`) || !strings.Contains(b, `"operator"`) ||
		!strings.Contains(b, `"ignores_player_limit"`) {
		t.Fatalf("players payload: %d %s", n, b)
	}
	if n, b := owner.do("POST", prefix+"/players/action",
		map[string]any{"username": "DemoPlayer", "action": "whitelist_ignores", "ignores_player_limit": true}, nil); n != 200 {
		t.Fatalf("whitelist_ignores: %d %s", n, b)
	}
	if n, _ := owner.do("POST", prefix+"/players/action",
		map[string]any{"username": "Nobody", "action": "permission_set", "permission": "member"}, nil); n == 200 {
		t.Error("permission for unknown gamertag without XUID accepted")
	}
	// Removing the last operator needs explicit lockout confirmation.
	if n, b := owner.do("POST", prefix+"/players/action",
		map[string]any{"username": "123456789", "action": "permission_remove"}, nil); n != 409 {
		t.Errorf("last operator removal without confirmation: %d %s", n, b)
	}
	if n, b := owner.do("POST", prefix+"/players/action",
		map[string]any{"username": "123456789", "action": "permission_remove", "confirm_lockout": true}, nil); n != 200 {
		t.Fatalf("permission_remove: %d %s", n, b)
	}
}

func TestPhase1AdmissionSettingsAPI(t *testing.T) {
	e := newTestEnv(t)
	const pass = "correct horse battery"
	owner := e.newClient()
	owner.mustLogin("owner", pass, e.createUser("owner", pass, authorization.RoleOwner))
	if n, b := owner.do("GET", "/api/admission", nil, nil); n != 200 ||
		!strings.Contains(b, `"warn_percent":85`) || !strings.Contains(b, `"confirm_percent":100`) {
		t.Fatalf("admission defaults: %d %s", n, b)
	}
	if n, b := owner.do("PUT", "/api/admission", map[string]any{
		"warn_percent": 80, "confirm_percent": 95, "bedrock_mb": 2048,
		"terraria_mb": 1024, "hytale_mb": 4096, "modded_mb": 4096}, nil); n != 200 {
		t.Fatalf("admission update: %d %s", n, b)
	}
	if e.app.Cfg.AdmissionWarnPercent != 80 || e.app.Cfg.AdmissionBedrockMB != 2048 {
		t.Fatalf("admission config not applied: %+v", e.app.Cfg)
	}
	if n, _ := owner.do("PUT", "/api/admission", map[string]any{
		"warn_percent": 100, "confirm_percent": 90, "bedrock_mb": 2048,
		"terraria_mb": 1024, "hytale_mb": 4096, "modded_mb": 4096}, nil); n != 400 {
		t.Errorf("confirm below warn accepted: %d", n)
	}
}

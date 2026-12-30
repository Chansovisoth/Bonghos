package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/game"
)

func TestPhase3BedrockPacksScaleAndLockoutAPI(t *testing.T) {
	e := newTestEnv(t)
	const pass = "correct horse battery"
	owner := e.newClient()
	owner.mustLogin("owner", pass, e.createUser("owner", pass, authorization.RoleOwner))
	inst := phase1Fixture(t, e, "bedrock-phase3", game.Bedrock,
		"server-name=Test\nlevel-name=Bedrock level\nallow-list=true\nonline-mode=true\ndefault-player-permission-level=member\nview-distance=32\ntick-distance=4\nmax-players=10\ncompression-threshold=1\ncompression-algorithm=zlib\n",
		map[string]string{
			"allowlist.json":                               `[{"name":"Owner One","xuid":"111","ignoresPlayerLimit":true}]`,
			"permissions.json":                             `[{"permission":"operator","xuid":"111"}]`,
			"worlds/Bedrock level/level.dat":               "x",
			"behavior_packs/vanilla_1.21.62/manifest.json": `{"format_version":2,"header":{"name":"Vanilla","uuid":"aaaaaaaa-0000-0000-0000-000000000001","version":[1,21,62]},"modules":[{"type":"data","uuid":"aaaaaaaa-0000-0000-0000-000000000002","version":[1,0,0]}]}`,
			"resource_packs/cool_textures/manifest.json":   `{"format_version":2,"header":{"name":"Cool Textures","uuid":"cccccccc-0000-0000-0000-000000000001","version":[1,0,0]},"modules":[{"type":"resources","uuid":"cccccccc-0000-0000-0000-000000000002","version":[1,0,0]}]}`,
		})
	prefix := "/api/servers/" + itoa(inst.ID)
	if n, b := owner.do("GET", prefix+"/configuration", nil, nil); n != 200 ||
		!strings.Contains(b, `"bedrock_packs"`) || !strings.Contains(b, "Cool Textures") ||
		!strings.Contains(b, `"system_count":1`) || !strings.Contains(b, `"bedrock_scale_presets"`) {
		t.Fatalf("config packs/presets payload: %d %s", n, b)
	}
	// Pack activate/deactivate round-trip.
	if n, b := owner.do("POST", prefix+"/configuration/bedrock-packs",
		map[string]any{"path": "resource_packs/cool_textures", "action": "activate"}, nil); n != 200 ||
		!strings.Contains(b, `"active":true`) || !strings.Contains(b, `"restart_required":true`) {
		t.Fatalf("pack activate: %d %s", n, b)
	}
	if n, b := owner.do("POST", prefix+"/configuration/bedrock-packs",
		map[string]any{"path": "behavior_packs/vanilla_1.21.62", "action": "activate"}, nil); n != 409 {
		t.Errorf("system pack toggle: %d %s", n, b)
	}
	if n, b := owner.do("POST", prefix+"/configuration/bedrock-packs",
		map[string]any{"path": "resource_packs/cool_textures", "action": "deactivate"}, nil); n != 200 ||
		strings.Contains(b, `"active":true`) {
		t.Fatalf("pack deactivate: %d %s", n, b)
	}
	// Scale preset applies atomically and reports current.
	if n, b := owner.do("POST", prefix+"/configuration/bedrock-scale",
		map[string]any{"preset": "friends"}, nil); n != 200 || !strings.Contains(b, `"preset":"friends"`) {
		t.Fatalf("scale preset: %d %s", n, b)
	}
	data, _ := os.ReadFile(filepath.Join(inst.AbsoluteDir(e.app.Home), "server.properties"))
	if !strings.Contains(string(data), "view-distance=12") || !strings.Contains(string(data), "max-players=20") {
		t.Errorf("properties after preset:\n%s", data)
	}
	if n, b := owner.do("GET", prefix+"/configuration", nil, nil); n != 200 ||
		!strings.Contains(b, `"bedrock_scale_current":"friends"`) {
		t.Errorf("current preset payload: %d %s", n, b)
	}
	if n, _ := owner.do("POST", prefix+"/configuration/bedrock-scale",
		map[string]any{"preset": "huge"}, nil); n != 400 {
		t.Errorf("unknown preset accepted: %d", n)
	}
	// Lockout guards: last allowlist entry and last operator.
	if n, b := owner.do("POST", prefix+"/players/action",
		map[string]any{"username": "Owner One", "action": "whitelist_remove"}, nil); n != 409 ||
		!strings.Contains(b, "last player") {
		t.Errorf("last allowlist removal: %d %s", n, b)
	}
	if n, b := owner.do("POST", prefix+"/players/action",
		map[string]any{"username": "111", "action": "permission_set", "permission": "member"}, nil); n != 409 ||
		!strings.Contains(b, "last operator") {
		t.Errorf("last operator demotion: %d %s", n, b)
	}
	// BDS start refusal combo and empty-allowlist enable are refused.
	if n, b := owner.do("POST", prefix+"/configuration/property",
		map[string]any{"key": "online-mode", "value": "false"}, nil); n != 409 ||
		!strings.Contains(b, "refuses to start") {
		t.Errorf("online-mode off with allowlist: %d %s", n, b)
	}
	// Confirmed lockout proceeds (intentional).
	if n, b := owner.do("POST", prefix+"/players/action",
		map[string]any{"username": "Owner One", "action": "whitelist_remove", "confirm_lockout": true}, nil); n != 200 {
		t.Errorf("confirmed last removal: %d %s", n, b)
	}
	// Now empty: turning allowlist off then on is refused until a
	// player is added back.
	if n, b := owner.do("POST", prefix+"/configuration/property",
		map[string]any{"key": "allow-list", "value": "false"}, nil); n != 200 {
		t.Fatalf("allowlist off: %d %s", n, b)
	}
	if n, b := owner.do("POST", prefix+"/configuration/property",
		map[string]any{"key": "allow-list", "value": "true"}, nil); n != 409 ||
		!strings.Contains(b, "empty") {
		t.Errorf("empty allowlist enable: %d %s", n, b)
	}
}

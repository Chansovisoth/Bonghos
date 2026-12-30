package app

import (
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/limits"
)

func TestPhase4LimitsAPI(t *testing.T) {
	e := newTestEnv(t)
	const pass = "correct horse battery"
	owner := e.newClient()
	owner.mustLogin("owner", pass, e.createUser("owner", pass, authorization.RoleOwner))
	inst := phase1Fixture(t, e, "bedrock-phase4", game.Bedrock,
		"server-name=Test\nlevel-name=Bedrock level\nallow-list=true\nonline-mode=true\n", nil)
	prefix := "/api/servers/" + itoa(inst.ID)

	// Defaults: unrestricted, idle off, ceiling visible in payload.
	if n, b := owner.do("GET", prefix+"/configuration", nil, nil); n != 200 ||
		!strings.Contains(b, `"limits"`) || !strings.Contains(b, `"cpu_mode":"unrestricted"`) ||
		!strings.Contains(b, `"idle_enabled":false`) || !strings.Contains(b, `"safety_ceiling_percent":90`) {
		t.Fatalf("config limits payload: %d %s", n, b)
	}
	// Save priority + target + idle opt-in.
	body := map[string]any{"cpu_mode": "priority", "cpu_priority": 3, "cpu_hard_cores": 2,
		"ram_mode": "target", "ram_mb": 4096, "swap_mode": "none", "swap_mb": 0,
		"idle_enabled": true, "idle_minutes": 15}
	if n, b := owner.do("POST", prefix+"/configuration/limits", body, nil); n != 200 ||
		!strings.Contains(b, `"applied":"saved"`) {
		t.Fatalf("save limits: %d %s", n, b)
	}
	if got := limits.Get(e.app.DB, inst.ID); got.CPUPriority != 3 || got.RAMMode != "target" || !got.IdleEnabled || got.IdleMinutes != 15 {
		t.Fatalf("stored limits: %+v", got)
	}
	// Invalid priority refused.
	body["cpu_priority"] = 10
	if n, _ := owner.do("POST", prefix+"/configuration/limits", body, nil); n != 400 {
		t.Errorf("priority 10 accepted: %d", n)
	}
	body["cpu_priority"] = 3
	// Above the visible ceiling needs explicit confirmation.
	body["ram_mode"] = "hard"
	body["ram_mb"] = 1048576
	if n, b := owner.do("POST", prefix+"/configuration/limits", body, nil); n != 409 ||
		!strings.Contains(b, "limits_ceiling_confirm_required") {
		t.Errorf("ceiling confirm: %d %s", n, b)
	}
	body["confirm_above_ceiling"] = true
	if n, b := owner.do("POST", prefix+"/configuration/limits", body, nil); n != 200 {
		t.Errorf("ceiling confirmed save: %d %s", n, b)
	}
	// Disable clears back to unrestricted/off.
	body = map[string]any{"cpu_mode": "unrestricted", "cpu_priority": 5, "cpu_hard_cores": 2,
		"ram_mode": "unrestricted", "ram_mb": 4096, "swap_mode": "inherit", "swap_mb": 0,
		"idle_enabled": false, "idle_minutes": 30}
	if n, b := owner.do("POST", prefix+"/configuration/limits", body, nil); n != 200 {
		t.Fatalf("disable limits: %d %s", n, b)
	}
	if got := limits.Get(e.app.DB, inst.ID); got.Active() || got.IdleEnabled {
		t.Fatalf("disabled limits still active: %+v", got)
	}
	// Host settings round-trip.
	if n, b := owner.do("PUT", "/api/limits-settings",
		map[string]any{"safety_ceiling_percent": 80, "swap_default_mb": 1024}, nil); n != 200 ||
		!strings.Contains(b, `"safety_ceiling_percent":80`) {
		t.Fatalf("limits settings: %d %s", n, b)
	}
	if e.app.Cfg.LimitsSwapDefaultMB != 1024 {
		t.Errorf("swap default not applied: %d", e.app.Cfg.LimitsSwapDefaultMB)
	}
}

func TestPhase4IdleUnsupportedAndHeapCrossCheck(t *testing.T) {
	e := newTestEnv(t)
	const pass = "correct horse battery"
	owner := e.newClient()
	owner.mustLogin("owner", pass, e.createUser("owner", pass, authorization.RoleOwner))
	terraria := phase1Fixture(t, e, "terraria-phase4", game.Terraria, "", nil)
	prefix := "/api/servers/" + itoa(terraria.ID)
	body := map[string]any{"cpu_mode": "unrestricted", "cpu_priority": 5, "cpu_hard_cores": 2,
		"ram_mode": "unrestricted", "ram_mb": 4096, "swap_mode": "inherit", "swap_mb": 0,
		"idle_enabled": true, "idle_minutes": 15}
	if n, b := owner.do("POST", prefix+"/configuration/limits", body, nil); n != 400 ||
		!strings.Contains(b, "unsupported") {
		t.Errorf("terraria idle: %d %s", n, b)
	}

	java := phase1Fixture(t, e, "java-phase4", game.VanillaJava, "level-name=world\n", nil)
	java.JVMXms, java.JVMXmx = "2G", "4G"
	if err := e.app.Instances.Update(java); err != nil {
		t.Fatal(err)
	}
	prefix = "/api/servers/" + itoa(java.ID)
	body["idle_enabled"] = false
	body["ram_mode"] = "hard"
	body["ram_mb"] = 4096 // == Xmx, no overhead room
	if n, b := owner.do("POST", prefix+"/configuration/limits", body, nil); n != 400 ||
		!strings.Contains(b, "Xmx") {
		t.Errorf("heap cross-check: %d %s", n, b)
	}
	body["ram_mb"] = 6144
	if n, b := owner.do("POST", prefix+"/configuration/limits", body, nil); n != 200 {
		t.Fatalf("valid ram hard: %d %s", n, b)
	}
	// Raising Xmx into the cap is refused from the JVM side too.
	if n, b := owner.do("POST", prefix+"/configuration/jvm",
		map[string]any{"xms": "2G", "xmx": "6G"}, nil); n != 400 || !strings.Contains(b, "RAM hard limit") {
		t.Errorf("jvm cross-check: %d %s", n, b)
	}
}

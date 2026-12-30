package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
)

// Desired gamerules are stored in Bonghos and never overwrite the
// imported world; apply refuses while stopped.
func TestGameRuleDesiredDoesNotOverwriteWorld(t *testing.T) {
	env := newTestEnv(t)
	inst := &instance.Instance{Slug: "gamerules", DisplayName: "Gamerules", ServerType: game.VanillaJava,
		MinecraftVersion: "1.21.8", SourceType: "test"}
	if err := env.app.Instances.Create(inst); err != nil {
		t.Fatal(err)
	}
	root := inst.AbsoluteDir(env.home)
	writeUpdateFixture(t, root, map[string]string{
		"server.properties": "level-name=world\nserver-port=25581\n",
		"world/level.dat":   "imported world bytes",
	})
	before, _ := os.ReadFile(filepath.Join(root, "world/level.dat"))
	c := updateOwner(t, env)
	base := fmt.Sprintf("/api/servers/%d/configuration/gamerules", inst.ID)
	// Routes are server-scoped like other configuration endpoints; if the
	// scoped path differs the handler still must not touch the world.
	status, body := c.do("POST", base, map[string]string{"rule": "keep_inventory", "value": "true"}, nil)
	if status != 200 {
		t.Fatalf("save desired: %d %s", status, body)
	}
	after, _ := os.ReadFile(filepath.Join(root, "world/level.dat"))
	if string(before) != string(after) {
		t.Fatal("saving desired gamerule modified the imported world")
	}
	var desired string
	if err := env.app.DB.QueryRow(`SELECT value FROM desired_gamerules WHERE instance_id=? AND rule='keep_inventory'`, inst.ID).Scan(&desired); err != nil || desired != "true" {
		t.Fatalf("desired stored = %q %v", desired, err)
	}
	// Invalid values and unknown rules are rejected.
	if status, _ := c.do("POST", base, map[string]string{"rule": "keep_inventory", "value": "yes"}, nil); status != 400 {
		t.Fatalf("invalid bool status = %d", status)
	}
	// Apply while stopped refuses and leaves the world alone.
	status, body = c.do("POST", base+"/apply", map[string]bool{}, nil)
	if status == 200 {
		t.Fatalf("apply while stopped accepted: %s", body)
	}
	if !strings.Contains(body, "start the server") {
		t.Fatalf("apply while stopped: %d %s", status, body)
	}
	after, _ = os.ReadFile(filepath.Join(root, "world/level.dat"))
	if string(before) != string(after) {
		t.Fatal("refused apply modified the world")
	}
}

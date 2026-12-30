package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

func bedrockFixture(t *testing.T, env *testEnv) (*instance.Instance, string, string) {
	t.Helper()
	inst := &instance.Instance{
		Slug: "bedrock-update", DisplayName: "Bedrock update", ServerType: game.Bedrock,
		MinecraftVersion: "1.26.50.1", GameVersion: "1.26.50.1", SourceType: "test",
	}
	if err := env.app.Instances.Create(inst); err != nil {
		t.Fatal(err)
	}
	root := inst.AbsoluteDir(env.home)
	writeUpdateFixture(t, root, map[string]string{
		"bedrock_server":                               "#!/bin/sh\necho old-binary\n",
		"server.properties":                            "server-name=Friends\nlevel-name=Friends\nserver-port=19140\ntransport=nethernet\nallow-list=true\n",
		"allowlist.json":                               `[{"name":"Alice"}]`,
		"permissions.json":                             `[{"permission":"operator","xuid":"123"}]`,
		"keys/key.pem":                                 "identity-key",
		"config/default/secrets.json":                  `{"secret":"keep"}`,
		"worlds/Friends/level.dat":                     "original world",
		"behavior_packs/vanilla_1.26.50/manifest.json": `{"header":{"min_engine_version":[1,26,50]}}`,
		"behavior_packs/custom_pack/manifest.json":     `{"header":{"uuid":"custom"}}`,
		"development_behavior_packs/dev/manifest.json": `{"header":{"uuid":"dev"}}`,
	})
	if err := os.Chmod(filepath.Join(root, "bedrock_server"), 0o755); err != nil {
		t.Fatal(err)
	}
	return inst, root, fmt.Sprintf("/api/servers/%d/update", inst.ID)
}

func bedrockPackDir(t *testing.T, binary string) string {
	t.Helper()
	src := t.TempDir()
	writeUpdateFixture(t, src, map[string]string{
		"bedrock_server":    binary,
		"server.properties": "server-name=SHOULD NOT WIN\nlevel-name=Bedrock level\nallow-list=false\n",
		"allowlist.json":    "[]",
		"permissions.json":  "[]",
		"behavior_packs/vanilla_1.26.99/manifest.json": `{"header":{"min_engine_version":[1,26,99]}}`,
		"release-notes.txt":                            "new release",
	})
	if err := os.Chmod(filepath.Join(src, "bedrock_server"), 0o755); err != nil {
		t.Fatal(err)
	}
	return src
}

func TestBedrockUpdatePreservesIdentityAndRollsBack(t *testing.T) {
	env := newTestEnv(t)
	inst, root, path := bedrockFixture(t, env)
	src := bedrockPackDir(t, "#!/bin/sh\necho new-binary\n")
	c := updateOwner(t, env)
	var review serverUpdateReview
	if status, body := c.do("POST", path+"/prepare", updateSource{Method: "dir", Path: src}, &review); status != 200 {
		t.Fatalf("prepare bedrock update: %d %s", status, body)
	}
	if review.Target.MinecraftVersion != "1.26.99" {
		t.Fatalf("review target version = %+v", review.Target)
	}
	if status, body := c.do("POST", path+"/"+review.OperationID+"/apply", serverUpdateRequest{Confirm: true}, nil); status != 202 {
		t.Fatalf("apply bedrock update: %d %s", status, body)
	}
	waitServerUpdate(t, env, review.OperationID)
	// New binary + shipped packs; identity, lists, keys, config, world kept.
	assertUpdatedFile(t, root, "bedrock_server", "#!/bin/sh\necho new-binary\n")
	assertUpdatedFile(t, root, "allowlist.json", `[{"name":"Alice"}]`)
	assertUpdatedFile(t, root, "permissions.json", `[{"permission":"operator","xuid":"123"}]`)
	assertUpdatedFile(t, root, "keys/key.pem", "identity-key")
	assertUpdatedFile(t, root, "config/default/secrets.json", `{"secret":"keep"}`)
	assertUpdatedFile(t, root, "worlds/Friends/level.dat", "original world")
	assertUpdatedFile(t, root, "behavior_packs/custom_pack/manifest.json", `{"header":{"uuid":"custom"}}`)
	assertUpdatedFile(t, root, "development_behavior_packs/dev/manifest.json", `{"header":{"uuid":"dev"}}`)
	if props, _ := os.ReadFile(filepath.Join(root, "server.properties")); !strings.Contains(string(props), "server-name=Friends") {
		t.Fatalf("server.properties overwritten by package: %s", props)
	}
	if _, err := os.Stat(filepath.Join(root, "behavior_packs/vanilla_1.26.50")); !os.IsNotExist(err) {
		t.Fatal("stale vanilla pack layer kept")
	}
	if _, err := os.Stat(filepath.Join(root, "behavior_packs/vanilla_1.26.99/manifest.json")); err != nil {
		t.Fatal("new vanilla pack layer missing")
	}
	// Protected snapshot exists and rollback restores whole state.
	rollback, err := env.app.updateRollback(inst.ID)
	if err != nil || rollback == nil {
		t.Fatalf("rollback record: %+v %v", rollback, err)
	}
	rec, err := env.app.Backups.Get(rollback.BackupID)
	if err != nil || !rec.Protected {
		t.Fatalf("pre-update backup not protected: %+v %v", rec, err)
	}
	var job struct{ ID string }
	if status, body := c.do("POST", path+"/rollback", serverUpdateRequest{Confirm: true}, &job); status != 202 {
		// rollback response shape mirrors apply: operation_id
		var alt struct {
			OperationID string `json:"operation_id"`
		}
		if status2, body2 := c.do("POST", path+"/rollback", serverUpdateRequest{Confirm: true}, &alt); status2 != 202 {
			t.Fatalf("rollback: %d %s / %d %s", status, body, status2, body2)
		}
		job.ID = alt.OperationID
	}
	if job.ID == "" {
		var alt struct {
			OperationID string `json:"operation_id"`
		}
		// job id was in operation_id field
		job.ID = alt.OperationID
	}
	// Poll whichever operation is running for this server.
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if content, _ := os.ReadFile(filepath.Join(root, "bedrock_server")); strings.Contains(string(content), "old-binary") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	assertUpdatedFile(t, root, "bedrock_server", "#!/bin/sh\necho old-binary\n")
	assertUpdatedFile(t, root, "worlds/Friends/level.dat", "original world")
	if _, err := os.Stat(filepath.Join(root, "release-notes.txt")); !os.IsNotExist(err) {
		t.Fatal("rollback left a file from the updated package (not whole-state)")
	}
	_ = operations.StageCompleted
}

// Forced failure: the updated binary never becomes ready, so the health
// check must roll the whole state back automatically.
func TestBedrockUpdateHealthFailureRollsBackWholeState(t *testing.T) {
	if testing.Short() {
		t.Skip("supervisor integration")
	}
	env := newTestEnv(t)
	_, root, path := bedrockFixture(t, env)
	src := bedrockPackDir(t, "#!/bin/sh\nsleep 30\n")
	oldTimeout := updateHealthTimeout
	updateHealthTimeout = 3 * time.Second
	defer func() { updateHealthTimeout = oldTimeout }()
	c := updateOwner(t, env)
	var review serverUpdateReview
	if status, body := c.do("POST", path+"/prepare", updateSource{Method: "dir", Path: src}, &review); status != 200 {
		t.Fatalf("prepare: %d %s", status, body)
	}
	if status, body := c.do("POST", path+"/"+review.OperationID+"/apply",
		serverUpdateRequest{Confirm: true, StartAfter: true}, nil); status != 202 {
		t.Fatalf("apply: %d %s", status, body)
	}
	deadline := time.Now().Add(60 * time.Second)
	var op *operations.Operation
	for time.Now().Before(deadline) {
		var err error
		op, err = env.app.Operations.Get(review.OperationID)
		if err == nil && operations.Terminal(op.Stage) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if op == nil || !operations.Terminal(op.Stage) {
		t.Fatalf("update did not finish: %+v", op)
	}
	if op.Stage != operations.StageFailed || !strings.Contains(op.Error, "rolled back") {
		t.Fatalf("health failure outcome: stage=%s error=%q", op.Stage, op.Error)
	}
	assertUpdatedFile(t, root, "bedrock_server", "#!/bin/sh\necho old-binary\n")
	assertUpdatedFile(t, root, "worlds/Friends/level.dat", "original world")
	assertUpdatedFile(t, root, "allowlist.json", `[{"name":"Alice"}]`)
	if _, err := os.Stat(filepath.Join(root, "release-notes.txt")); !os.IsNotExist(err) {
		t.Fatal("health rollback left updated-package files behind")
	}
}

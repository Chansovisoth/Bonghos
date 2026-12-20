package app

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"golang.org/x/sys/unix"
)

func writeUpdateFixture(t *testing.T, root string, fixtures map[string]string) {
	t.Helper()
	for path, content := range fixtures {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func updateFixture(t *testing.T, env *testEnv, edition string) (*instance.Instance, string, string) {
	t.Helper()
	inst := &instance.Instance{
		Slug: "update-fixture", DisplayName: "Update fixture", ServerType: edition,
		MinecraftVersion: "1.21.1", SourceType: "test",
	}
	if edition == game.ModdedJava {
		inst.Modloader, inst.ModloaderVersion, inst.StartupScript = "neoforge", "21.1.1", "start.sh"
	}
	if err := env.app.Instances.Create(inst); err != nil {
		t.Fatal(err)
	}
	root := inst.AbsoluteDir(env.home)
	writeUpdateFixture(t, root, map[string]string{
		"server.properties": "level-name=Friends\nserver-port=25580\n",
		"Friends/level.dat": "original world", "eula.txt": "eula=true\n", "ops.json": "[{\"name\":\"fixture\"}]",
	})
	return inst, root, fmt.Sprintf("/api/servers/%d/update", inst.ID)
}

func updateOwner(t *testing.T, env *testEnv) *client {
	t.Helper()
	secret := env.createUser("update-owner", "correct horse battery", authorization.RoleOwner)
	c := env.newClient()
	c.mustLogin("update-owner", "correct horse battery", secret)
	return c
}

func waitServerUpdate(t *testing.T, env *testEnv, id string) *operations.Operation {
	t.Helper()
	for until := time.Now().Add(15 * time.Second); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
		op, err := env.app.Operations.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if operations.Terminal(op.Stage) {
			if op.Stage != operations.StageCompleted {
				t.Fatalf("update failed: %s", op.Error)
			}
			return op
		}
	}
	t.Fatal("update did not finish")
	return nil
}

func assertUpdatedFile(t *testing.T, root, name, want string) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, name))
	if err != nil || string(content) != want {
		t.Fatalf("%s after update: %q, %v, want %q", name, content, err, want)
	}
}

func recordUpdateProgress(env *testEnv) func(*testing.T, string, int64, int64) {
	events := make(chan operations.Operation, 128)
	env.app.Operations.OnUpdate(func(op *operations.Operation) { events <- *op })
	return func(t *testing.T, id string, backupBytes, replacementBytes int64) {
		t.Helper()
		var milestones []string
		timeout := time.After(2 * time.Second)
		for {
			select {
			case op := <-events:
				if op.ID != id {
					continue
				}
				switch op.Stage {
				case "backing_up_update", "applying_update":
					want := backupBytes
					if op.Stage == "applying_update" {
						want = replacementBytes
					}
					if op.TotalBytes == 0 {
						continue
					}
					if op.TotalBytes != want || op.BytesProcessed > want {
						t.Fatalf("%s: %d / %d, want %d bytes", op.Stage, op.BytesProcessed, op.TotalBytes, want)
					}
					if op.BytesProcessed == 0 || op.BytesProcessed == want {
						milestones = append(milestones, fmt.Sprintf("%s:%d", op.Stage, op.BytesProcessed))
					}
				case "verifying_update_backup", "finalizing_update":
					milestones = append(milestones, op.Stage)
				case operations.StageCompleted:
					want := []string{"backing_up_update:0", fmt.Sprintf("backing_up_update:%d", backupBytes),
						"verifying_update_backup", "applying_update:0", fmt.Sprintf("applying_update:%d", replacementBytes), "finalizing_update"}
					if !slices.Equal(slices.Compact(milestones), want) {
						t.Fatalf("update progress: %v, want %v", milestones, want)
					}
					return
				}
			case <-timeout:
				t.Fatalf("incomplete progress: %v", milestones)
			}
		}
	}
}

func updateZip(t *testing.T, name, contents string) string {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	entry, err := z.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(entry, contents); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestVanillaServerUpdateKeepsWorldAndCanRollBack(t *testing.T) {
	javaPath := t.TempDir()
	if err := os.WriteFile(filepath.Join(javaPath, "java"), []byte("#!/bin/sh\necho 'openjdk version \"21.0.1\"' >&2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", javaPath+":"+os.Getenv("PATH"))
	env := newTestEnv(t)
	inst, root, path := updateFixture(t, env, game.VanillaJava)
	writeUpdateFixture(t, root, map[string]string{"server.jar": "old jar"})
	originalBytes := files.DirSize(root)
	writeUpdateFixture(t, root, map[string]string{"logs/latest.log": "excluded"})
	newJar := updateZip(t, "version.json", `{"id":"1.21.2"}`)
	before := mojangHTTP
	t.Cleanup(func() { mojangHTTP = before })
	mojangHTTP = &http.Client{Transport: officialTestTransport(func(r *http.Request) (*http.Response, error) {
		body := ""
		switch r.URL.String() {
		case vanillaManifest:
			body = `{"latest":{"release":"1.21.2"},"versions":[
			  {"id":"1.21.3-pre1","url":"https://piston-meta.mojang.com/test-pre","type":"snapshot"},
			  {"id":"1.21.2","url":"https://piston-meta.mojang.com/test","type":"release"},
			  {"id":"1.21.1","url":"https://piston-meta.mojang.com/old","type":"release"}]}`
		case "https://piston-meta.mojang.com/test":
			body = fmt.Sprintf(`{"javaVersion":{"majorVersion":21},"downloads":{"server":{"url":"https://piston-data.mojang.com/test.jar","size":%d,"sha1":"%x"}}}`, len(newJar), sha1.Sum([]byte(newJar)))
		case "https://piston-data.mojang.com/test.jar":
			body = newJar
		default:
			return nil, fmt.Errorf("unexpected Mojang URL: %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body))}, nil
	})}
	c := updateOwner(t, env)
	var options updateVersions
	if status, body := c.do("GET", path, nil, &options); status != 200 || !slices.Equal(options.Releases, []string{"1.21.2"}) {
		t.Fatalf("update options: %d %s", status, body)
	}
	folder := t.TempDir()
	writeUpdateFixture(t, folder, map[string]string{
		"server.jar": newJar, "server.zip": updateZip(t, "server/server.jar", newJar),
		"modified.jar": newJar + "tampered",
	})
	if status, body := c.do("POST", path+"/prepare", updateSource{Method: "local", Path: filepath.Join(folder, "modified.jar")}, nil); status != 400 || !strings.Contains(body, "does not match Mojang") {
		t.Fatalf("unverified JAR: %d %s", status, body)
	}
	for _, source := range []updateSource{
		{Method: "dir", Path: folder},
		{Method: "local", Path: filepath.Join(folder, "server.jar")},
		{Method: "local", Path: filepath.Join(folder, "server.zip")},
	} {
		var staged serverUpdateReview
		if status, body := c.do("POST", path+"/prepare", source, &staged); status != 200 || staged.Target.MinecraftVersion != "1.21.2" {
			t.Fatalf("prepare %+v: %d %s", source, status, body)
		}
		assertUpdatedFile(t, env.app.updateStage(staged.OperationID), "server.jar", newJar)
		if status, body := c.do("DELETE", path+"/"+staged.OperationID, nil, nil); status != 200 {
			t.Fatalf("discard: %d %s", status, body)
		}
		assertUpdatedFile(t, folder, "server.jar", newJar)
	}
	assertProgress := recordUpdateProgress(env)
	var review serverUpdateReview
	if status, body := c.do("POST", path+"/prepare", map[string]string{"version": "1.21.2"}, &review); status != 200 || review.JavaMajor != 21 {
		t.Fatalf("prepare: %d %s", status, body)
	}
	assertUpdatedFile(t, root, "server.jar", "old jar")
	if status, body := c.do("POST", path+"/"+review.OperationID+"/apply", serverUpdateRequest{Confirm: true}, nil); status != 202 {
		t.Fatalf("apply: %d %s", status, body)
	}
	waitServerUpdate(t, env, review.OperationID)
	assertProgress(t, review.OperationID, originalBytes, int64(len(newJar)))
	assertUpdatedFile(t, root, "server.jar", newJar)
	assertUpdatedFile(t, root, "Friends/level.dat", "original world")
	current, err := env.app.Instances.ByID(inst.ID)
	if err != nil || current.MinecraftVersion != "1.21.2" || current.JavaSelection != "java-21" || current.ServerDirectory != inst.ServerDirectory {
		t.Fatalf("updated project: %+v, %v", current, err)
	}
	saved, err := env.app.updateRollback(inst.ID)
	if err != nil || saved == nil {
		t.Fatalf("rollback metadata missing: %+v, %v", saved, err)
	}
	backupRecord, err := env.app.Backups.Get(saved.BackupID)
	if err != nil || !backupRecord.Protected || backupRecord.VerificationStatus != "verified" {
		t.Fatalf("pre-update backup: %+v, %v", backupRecord, err)
	}
	writeUpdateFixture(t, root, map[string]string{"Friends/level.dat": "new world state", "new-generated.txt": "new"})
	rollbackBytes := files.DirSize(root) - files.DirSize(filepath.Join(root, "logs"))
	var rollback struct {
		ID string `json:"operation_id"`
	}
	if status, body := c.do("POST", path+"/rollback", serverUpdateRequest{Confirm: true}, &rollback); status != 202 {
		t.Fatalf("rollback: %d %s", status, body)
	}
	waitServerUpdate(t, env, rollback.ID)
	assertProgress(t, rollback.ID, rollbackBytes, originalBytes)
	assertUpdatedFile(t, root, "server.jar", "old jar")
	assertUpdatedFile(t, root, "Friends/level.dat", "original world")
	if _, err := os.Stat(filepath.Join(root, "new-generated.txt")); !os.IsNotExist(err) {
		t.Fatalf("rollback retained a file from the updated release: %v", err)
	}
	current, err = env.app.Instances.ByID(inst.ID)
	if err != nil || current.MinecraftVersion != inst.MinecraftVersion || current.JavaSelection != inst.JavaSelection {
		t.Fatalf("rolled-back project: %+v, %v", current, err)
	}
}

func TestModdedServerUpdateFromHostFolder(t *testing.T) {
	env := newTestEnv(t)
	inst, root, path := updateFixture(t, env, game.ModdedJava)
	preservedBytes := files.DirSize(root)
	src := t.TempDir()
	const args = "libraries/net/neoforged/neoforge/21.1.224/unix_args.txt"
	const script = "#!/bin/bash\njava @user_jvm_args.txt @" + args + " \"$@\"\n"
	writeUpdateFixture(t, src, map[string]string{"run.sh": strings.ReplaceAll(script, "21.1.224", "21.1.267"), "mods/new.jar": "reviewed"})
	// Linked servers can have only a startup script and a loader hint on file.
	inst.StartupScript, inst.MinecraftVersion, inst.ModloaderVersion = "run.sh", "", ""
	inst.JavaSelection = fixtureUpdateJava(t)
	if err := env.app.Instances.Update(inst); err != nil {
		t.Fatal(err)
	}
	writeUpdateFixture(t, root, map[string]string{
		"run.sh": script, "mods/old.jar": "old",
		args: "--fml.neoForgeVersion 21.1.224\n--fml.mcVersion 1.21.1\n",
	})
	c := updateOwner(t, env)
	var options updateVersions
	if status, body := c.do("GET", path, nil, &options); status != 200 || options.Installed != "1.21.1" {
		t.Fatalf("installed version: %d %s", status, body)
	}
	if saved, err := env.app.Instances.ByID(inst.ID); err != nil || saved.MinecraftVersion != "" || saved.ModloaderVersion != "" {
		t.Fatalf("opening Update changed the linked project: %+v, %v", saved, err)
	}
	for _, source := range []updateSource{
		{Method: "official", Version: "1.21.2"}, {Method: "dir", Path: root},
		{Method: "dir", Path: filepath.Join(env.home, "system")}, {Method: "dir", Path: "relative"},
		{Method: "url", URL: "https://127.0.0.1/pack.zip?secret=sensitive"},
		{Method: "url", URL: "file:///tmp/pack.zip"},
	} {
		if status, body := c.do("POST", path+"/prepare", source, nil); status != 400 || strings.Contains(body, "sensitive") {
			t.Fatalf("invalid source %+v: %d %s", source, status, body)
		}
	}
	source := updateSource{Method: "dir", Path: src}
	oldLimit := env.app.Cfg.MaxArchiveBytes
	env.app.Cfg.MaxArchiveBytes = 4
	if status, body := c.do("POST", path+"/prepare", source, nil); status != 400 || !strings.Contains(body, "size limit") {
		t.Fatalf("oversized source: %d %s", status, body)
	}
	env.app.Cfg.MaxArchiveBytes = oldLimit
	assertProgress := recordUpdateProgress(env)
	backupBytes, packBytes := files.DirSize(root), files.DirSize(src)
	var review serverUpdateReview
	if status, body := c.do("POST", path+"/prepare", source, &review); status != 200 {
		t.Fatalf("prepare host folder: %d %s", status, body)
	}
	if review.Target.MinecraftVersion != "1.21.1" || review.Target.ModloaderVersion != "21.1.267" {
		t.Fatalf("review target: %+v", review.Target)
	}
	assertUpdatedFile(t, root, "mods/old.jar", "old")
	writeUpdateFixture(t, root, map[string]string{args: "--fml.neoForgeVersion 21.1.225\n--fml.mcVersion 1.21.1\n"})
	if status, body := c.do("POST", path+"/"+review.OperationID+"/apply", serverUpdateRequest{Confirm: true}, nil); status != 409 || !strings.Contains(body, "settings changed") {
		t.Fatalf("apply after a loader change: %d %s", status, body)
	}
	writeUpdateFixture(t, root, map[string]string{args: "--fml.neoForgeVersion 21.1.224\n--fml.mcVersion 1.21.1\n"})
	writeUpdateFixture(t, src, map[string]string{"mods/new.jar": "changed after review"})
	if status, body := c.do("POST", path+"/"+review.OperationID+"/apply", serverUpdateRequest{Confirm: true}, nil); status != 202 {
		t.Fatalf("apply folder: %d %s", status, body)
	}
	waitServerUpdate(t, env, review.OperationID)
	assertProgress(t, review.OperationID, backupBytes, packBytes+preservedBytes)
	if rollback, err := env.app.updateRollback(inst.ID); err != nil || rollback == nil || rollback.Previous.MinecraftVersion != "1.21.1" || rollback.Previous.ModloaderVersion != "21.1.224" {
		t.Fatalf("rollback metadata: %+v, %v", rollback, err)
	}
	assertUpdatedFile(t, root, "mods/new.jar", "reviewed")
	assertUpdatedFile(t, root, "Friends/level.dat", "original world")
	assertUpdatedFile(t, src, "mods/new.jar", "changed after review")
}

func fixtureUpdateJava(t *testing.T) string {
	t.Helper()
	java := filepath.Join(t.TempDir(), "java")
	if err := os.WriteFile(java, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(java)+":"+os.Getenv("PATH"))
	return java
}

func TestModdedServerUpdateReplacesPackAndPreservesServerData(t *testing.T) {
	env := newTestEnv(t)
	inst, root, path := updateFixture(t, env, game.ModdedJava)
	inst.JavaSelection = fixtureUpdateJava(t)
	if err := env.app.Instances.Update(inst); err != nil {
		t.Fatal(err)
	}
	writeUpdateFixture(t, root, map[string]string{
		"start.sh": "old script", "mods/removed.jar": "old mod", "config/rules.cfg": "local config",
	})
	var payload bytes.Buffer
	form := multipart.NewWriter(&payload)
	part, err := form.CreateFormFile("archive", "new-server.zip")
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(part)
	for path, content := range map[string]string{
		"pack/start.sh":          "#!/bin/bash\nMINECRAFT_VERSION=1.21.1\nNEOFORGE_VERSION=21.1.2\njava @libraries/net/neoforged/neoforge/unix_args.txt\n",
		"pack/mods/new.jar":      "new mod",
		"pack/config/rules.cfg":  "archive config",
		"pack/server.properties": "level-name=Different\nserver-port=29999\n",
		"pack/whitelist.json":    "[{\"name\":\"pack-user\"}]",
		"pack/ops.json":          "[{\"name\":\"pack-admin\"}]",
	} {
		part, err := archive.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	c := updateOwner(t, env)
	var options updateVersions
	if code, body := c.do("GET", path, nil, &options); code != 200 || options.Releases == nil {
		t.Fatalf("modded update options: %d %s", code, body)
	}
	req, err := http.NewRequest("POST", env.server.URL+path+"/prepare", &payload)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("X-Bonghos-CSRF", c.csrf)
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	res.Body.Close()
	var review serverUpdateReview
	if err != nil || res.StatusCode != 200 || json.Unmarshal(body, &review) != nil {
		t.Fatalf("prepare archive: %d %s %v", res.StatusCode, body, err)
	}
	if !slices.Equal(review.AddedMods, []string{"new.jar"}) || !slices.Equal(review.RemovedMods, []string{"removed.jar"}) {
		t.Fatalf("mod changes: %+v", review)
	}
	assertUpdatedFile(t, root, "mods/removed.jar", "old mod")
	if (&executor{app: env.app}).OperationInProgress(inst.ID) {
		t.Fatal("reviewing an update blocked scheduled tasks")
	}
	if status, body := c.do("POST", path+"/"+review.OperationID+"/apply", serverUpdateRequest{Confirm: true, KeepConfig: true}, nil); status != 202 {
		t.Fatalf("apply pack: %d %s", status, body)
	}
	waitServerUpdate(t, env, review.OperationID)
	assertUpdatedFile(t, root, "mods/new.jar", "new mod")
	assertUpdatedFile(t, root, "Friends/level.dat", "original world")
	assertUpdatedFile(t, root, "config/rules.cfg", "local config")
	assertUpdatedFile(t, root, "ops.json", "[{\"name\":\"fixture\"}]")
	if _, err := os.Stat(filepath.Join(root, "whitelist.json")); !os.IsNotExist(err) {
		t.Fatalf("unexpected bundled access list: %v", err)
	}
	assertUpdatedFile(t, root, "server.properties", "level-name=Friends\nserver-port=25580\n")
	if _, err := os.Stat(filepath.Join(root, "mods", "removed.jar")); !os.IsNotExist(err) {
		t.Fatalf("removed mod remained present: %v", err)
	}
	current, err := env.app.Instances.ByID(inst.ID)
	if err != nil || current.ModloaderVersion != "21.1.2" || current.MinecraftVersion != "1.21.1" {
		t.Fatalf("updated pack metadata: %+v, %v", current, err)
	}
}

func TestServerUpdateRecoveryAfterFileExchange(t *testing.T) {
	env := newTestEnv(t)
	inst, root, _ := updateFixture(t, env, game.VanillaJava)
	writeUpdateFixture(t, root, map[string]string{"server.jar": "old"})
	op, err := env.app.Operations.Create(serverUpdateKind, inst.ID, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	target := updateMetadata(inst)
	target.MinecraftVersion = "1.21.2"
	swap, err := env.app.beginServerUpdateSwap(op.ID, inst, filepath.Join(root, "server.jar"), target, nil)
	if err != nil {
		t.Fatal(err)
	}
	writeUpdateFixture(t, swap.Work, map[string]string{"candidate": "new"})
	swap.After, err = updateIdentity(swap.candidate())
	if err != nil {
		t.Fatal(err)
	}
	if err := env.app.saveServerUpdateSwap(inst.ID, swap); err != nil {
		t.Fatal(err)
	}
	if err := unix.Renameat2(unix.AT_FDCWD, swap.Target, unix.AT_FDCWD, swap.candidate(), unix.RENAME_EXCHANGE); err != nil {
		t.Fatal(err)
	}
	if unlock, err := operations.ServerLock(env.home, inst.ID); err == nil {
		unlock()
		t.Fatal("allowed another operation before recovery")
	}
	env.app.recoverServerUpdates()
	assertUpdatedFile(t, root, "server.jar", "new")
	updated, err := env.app.Instances.ByID(inst.ID)
	if err != nil || updated.MinecraftVersion != target.MinecraftVersion {
		t.Fatalf("recovered metadata: %+v %v", updated, err)
	}
	if _, err := os.Stat(swap.Work); !os.IsNotExist(err) {
		t.Fatalf("unexpected staging directory: %v", err)
	}
	unlock, err := operations.ServerLock(env.home, inst.ID)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	waitServerUpdate(t, env, op.ID)
}

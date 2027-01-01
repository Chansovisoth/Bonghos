package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/limits"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

// Gate A rc.8: the backups list API returned null instead of [] when
// empty, in both response shapes.
func TestEmptyBackupsListIsArrayBothShapes(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	inst := env.newServerProject(t, "empty-backups")
	c := env.newClient()
	c.mustLogin("owner", "correct horse battery", secret)
	status, body := c.do("GET", fmt.Sprintf("/api/servers/%d/backups", inst.ID), nil, nil)
	if status != 200 || body != "[]" {
		t.Fatalf("backups list = %d %s, want 200 []", status, body)
	}
	status, body = c.do("GET", fmt.Sprintf("/api/servers/%d/backups?view=details", inst.ID), nil, nil)
	if status != 200 || !strings.Contains(body, `"backups":[]`) {
		t.Fatalf("backups details = %d %s, want backups:[]", status, body)
	}
}

func TestEmptyStoreListsAreNonNil(t *testing.T) {
	env := newTestEnv(t)
	backups, err := env.app.Backups.List(999999)
	if err != nil || backups == nil || len(backups) != 0 {
		t.Fatalf("backups list = %v, %v; want empty non-nil", backups, err)
	}
	ops, err := env.app.Operations.ListFor(999999, false)
	if err != nil || ops == nil || len(ops) != 0 {
		t.Fatalf("operations list = %v, %v; want empty non-nil", ops, err)
	}
	servers, err := env.app.Instances.List()
	if err != nil || servers == nil || len(servers) != 0 {
		t.Fatalf("instances list = %v, %v; want empty non-nil", servers, err)
	}
	schedules, err := env.app.Sched.List(999999)
	if err != nil || schedules == nil || len(schedules) != 0 {
		t.Fatalf("schedules list = %v, %v; want empty non-nil", schedules, err)
	}
}

// Gate A rc.8: a .mrpack import wrote no eula.txt, so first start was
// blocked even though the create wizard asks for EULA acceptance on the
// official path. Import acceptance must write eula.txt, never overwrite
// an existing one, and never write without explicit acceptance.
func TestImportSettingsEULA(t *testing.T) {
	for _, serverType := range []string{game.ModdedJava, game.VanillaJava, game.PaperJava, ""} {
		if err := (importSettings{AcceptEULA: true}).validate(serverType); err != nil {
			t.Errorf("accept_eula rejected for %q: %v", serverType, err)
		}
	}
	for _, serverType := range []string{game.Bedrock, game.Terraria, game.Hytale} {
		if err := (importSettings{AcceptEULA: true}).validate(serverType); err == nil {
			t.Errorf("accept_eula accepted for non-Java %q", serverType)
		}
	}
	dir := t.TempDir()
	wrote, err := (importSettings{}).apply(dir)
	if err != nil || wrote {
		t.Fatalf("no acceptance: wrote=%v err=%v", wrote, err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "eula.txt")); !os.IsNotExist(err) {
		t.Fatal("eula.txt written without explicit acceptance")
	}
	wrote, err = (importSettings{AcceptEULA: true}).apply(dir)
	if err != nil || !wrote {
		t.Fatalf("acceptance: wrote=%v err=%v", wrote, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "eula.txt"))
	if err != nil || !strings.Contains(string(data), "eula=true") {
		t.Fatalf("eula.txt = %q, %v", data, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "eula.txt"), []byte("eula=false\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	wrote, err = (importSettings{AcceptEULA: true}).apply(dir)
	if err != nil || wrote {
		t.Fatalf("existing file: wrote=%v err=%v", wrote, err)
	}
	data, _ = os.ReadFile(filepath.Join(dir, "eula.txt"))
	if string(data) != "eula=false\n" {
		t.Fatalf("existing eula.txt overwritten: %q", data)
	}
}

// A failed archive import must not leave an unusable project behind:
// the reservation is removed, the operation becomes an orphan failure
// the Servers page can surface, and the same name can be retried.
func TestFailedArchiveImportDeletesUnpublishedProject(t *testing.T) {
	env := newTestEnv(t)
	inst, err := env.app.createProjectForImport("Broken Pack", "", "archive-upload", "", game.ModdedJava)
	if err != nil {
		t.Fatal(err)
	}
	op, err := env.app.Operations.Create("import-upload", inst.ID, 0,
		map[string]string{"display_name": inst.DisplayName})
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "broken.mrpack")
	if err := os.WriteFile(archive, []byte("not a zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	env.app.installArchive(context.Background(), op.ID, inst, archive, importSettings{})
	if _, err := env.app.Instances.ByID(inst.ID); err == nil {
		t.Fatal("failed import left the unpublished project behind")
	}
	got, err := env.app.Operations.Get(op.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Stage != "failed" || got.InstanceID != 0 || got.Error == "" {
		t.Fatalf("operation = %+v, want failed orphan with error", got)
	}
	if _, err := os.Lstat(inst.AbsoluteDir(env.app.Home)); !os.IsNotExist(err) {
		t.Fatalf("destination exists after failed import: %v", err)
	}
	// Same name retries cleanly.
	retry, err := env.app.createProjectForImport("Broken Pack", "", "archive-upload", "", game.ModdedJava)
	if err != nil {
		t.Fatalf("same-name retry blocked: %v", err)
	}
	_ = env.app.Instances.Delete(retry.ID)
}

func TestImportDirectoryCLIFailurePreservesDestinationAndDropsProject(t *testing.T) {
	env := newTestEnv(t)
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "start.sh"), []byte("#!/bin/bash\n"), 0o750); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(env.app.Home, filepath.FromSlash(instance.RelativeDirFor("clash")))
	if err := os.MkdirAll(dest, 0o750); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dest, "keep.txt")
	if err := os.WriteFile(keep, []byte("keep"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.ImportDirectoryCLI(context.Background(), "Clash", "clash", src, game.ModdedJava); err == nil {
		t.Fatal("import into occupied destination succeeded")
	}
	servers, err := env.app.Instances.ListIncludingUnlinked()
	if err != nil || len(servers) != 0 {
		t.Fatalf("projects after failed CLI import = %v, %v", servers, err)
	}
	data, err := os.ReadFile(keep)
	if err != nil || string(data) != "keep" {
		t.Fatalf("pre-existing destination changed: %q, %v", data, err)
	}
}

// Recent failed setup operations are bounded, kind-filtered and only
// visible to their creator or an import manager, so a failure survives
// a page refresh without leaking to every viewer.
func TestRecentFailedSetupOperations(t *testing.T) {
	env := newTestEnv(t)
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	viewerSecret := env.createUser("viewer", "correct horse battery", authorization.RoleViewer)
	owner, err := env.app.Auth.UserByName("owner")
	if err != nil {
		t.Fatal(err)
	}
	mk := func(kind string, creator int64, stage string, finished time.Time) string {
		op, err := env.app.Operations.Create(kind, 0, creator,
			map[string]string{"display_name": kind})
		if err != nil {
			t.Fatal(err)
		}
		env.app.Operations.Finish(op.ID, stage, "boom")
		if _, err := env.app.DB.Exec(`UPDATE operations SET finished_at=? WHERE id=?`,
			finished.UTC().Format(time.RFC3339), op.ID); err != nil {
			t.Fatal(err)
		}
		return op.ID
	}
	now := time.Now()
	want := mk("install-paper", owner.ID, "failed", now)
	mk("install-paper", owner.ID, "failed", now.Add(-30*24*time.Hour)) // too old
	mk("move-server", owner.ID, "failed", now)                         // not setup
	mk("import-upload", owner.ID, "completed", now)                    // not failed
	mk("duplicate-server", 0, "cancelled", now)                        // manager only

	ops, err := env.app.Operations.ListRecentFailedSetup(owner.ID, false)
	if err != nil || len(ops) != 1 || ops[0].ID != want {
		t.Fatalf("creator view = %v, %v; want only %s", ops, err, want)
	}
	ops, err = env.app.Operations.ListRecentFailedSetup(999999, false)
	if err != nil || len(ops) != 0 {
		t.Fatalf("other viewer view = %v, %v; want empty", ops, err)
	}
	ops, err = env.app.Operations.ListRecentFailedSetup(999999, true)
	if err != nil || len(ops) != 2 {
		t.Fatalf("manager view = %v, %v; want 2", ops, err)
	}

	c := env.newClient()
	c.mustLogin("viewer", "correct horse battery", viewerSecret)
	status, body := c.do("GET", "/api/operations?recent_failed=true", nil, nil)
	if status != 200 || body != "[]" {
		t.Fatalf("viewer recent_failed = %d %s, want 200 []", status, body)
	}
	status, body = c.do("GET", "/api/operations", nil, nil)
	if status != 200 || strings.Contains(body, want) {
		t.Fatalf("viewer legacy operations = %d %s, must not contain %s", status, body, want)
	}
	c2 := env.newClient()
	c2.mustLogin("owner", "correct horse battery", ownerSecret)
	status, body = c2.do("GET", "/api/operations?recent_failed=true", nil, nil)
	if status != 200 || !strings.Contains(body, want) {
		t.Fatalf("owner recent_failed = %d %s, want %s", status, body, want)
	}
}

func TestFinishInstallEULAAuditAndLinkedFolder(t *testing.T) {
	env := newTestEnv(t)
	env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	owner, err := env.app.Auth.UserByName("owner")
	if err != nil {
		t.Fatal(err)
	}
	inst := env.newServerProject(t, "eula-import")
	if err := os.Remove(filepath.Join(inst.AbsoluteDir(env.app.Home), "eula.txt")); err != nil {
		t.Fatal(err)
	}
	op, err := env.app.Operations.Create("import-upload", inst.ID, owner.ID,
		map[string]string{"display_name": inst.DisplayName})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.app.finishInstall(op.ID, inst, importSettings{AcceptEULA: true}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(inst.AbsoluteDir(env.app.Home), "eula.txt"))
	if err != nil || !strings.Contains(string(data), "eula=true") {
		t.Fatalf("managed import eula.txt = %q, %v", data, err)
	}
	var audits int
	if err := env.app.DB.QueryRow(`SELECT COUNT(*) FROM audit_log
		WHERE action='eula_accepted' AND instance_id=?`, inst.ID).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("eula audits = %d, %v; want 1", audits, err)
	}

	linkedDir := t.TempDir()
	linked := &instance.Instance{
		Slug: "linked-eula", DisplayName: "linked-eula",
		ServerType: game.ModdedJava, SourceType: "external-directory-link",
		ServerDirectory: linkedDir, ExternalDirectory: true, StartupScript: "start.sh",
	}
	if err := env.app.Instances.Create(linked); err != nil {
		t.Fatal(err)
	}
	op2, err := env.app.Operations.Create("import-directory", linked.ID, owner.ID,
		map[string]string{"display_name": linked.DisplayName})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.app.finishInstall(op2.ID, linked, importSettings{AcceptEULA: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(linkedDir, "eula.txt")); !os.IsNotExist(err) {
		t.Fatal("linked folder was written to at import time")
	}
}

func TestPublishImportedRootValidatesBeforePublishing(t *testing.T) {
	env := newTestEnv(t)
	inst, err := env.app.createProjectForImport("No Jar", "", "archive-upload", "", game.VanillaJava)
	if err != nil {
		t.Fatal(err)
	}
	op, err := env.app.Operations.Create("import-upload", inst.ID, 0,
		map[string]string{"display_name": inst.DisplayName})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "server.properties"), []byte("motd=x\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	published := false
	failed := ""
	env.app.publishImportedRoot(context.Background(), op.ID, inst, root, importSettings{},
		func(err error) { failed = err.Error() }, func() { published = true })
	if published || !strings.Contains(failed, "missing") {
		t.Fatalf("published=%v failed=%q, want staged validation failure", published, failed)
	}
	if _, err := os.Lstat(inst.AbsoluteDir(env.app.Home)); !os.IsNotExist(err) {
		t.Fatalf("destination published despite missing server.jar: %v", err)
	}
}

func TestProtectedPackPath(t *testing.T) {
	for _, path := range []string{"eula.txt", "EULA.TXT", ".bonghos/pack-lock.json", ".BONGHOS/pack-lock.json", "Forwarding.Secret"} {
		if !protectedPackPath(path) {
			t.Errorf("%s not protected", path)
		}
	}
	for _, path := range []string{"mods/example.jar", "config/eula.txt", "server.properties"} {
		if protectedPackPath(path) {
			t.Errorf("%s wrongly protected", path)
		}
	}
}

// The console-history fallback after a limits-scope failure reads the
// durable log; it must apply the same secret/operator filtering as
// live history instead of returning raw log lines to Console View.
func TestConsoleHistoryFallbackFiltersLog(t *testing.T) {
	env := newTestEnv(t)
	inst := env.newServerProject(t, "console-fallback")
	logDir := filepath.Join(inst.AbsoluteDir(env.app.Home), "logs")
	if err := os.MkdirAll(logDir, 0o750); err != nil {
		t.Fatal(err)
	}
	logBody := "rcon.password=fallbacksecret\nServer started\n"
	if err := os.WriteFile(filepath.Join(logDir, "bonghos-console.log"), []byte(logBody), 0o600); err != nil {
		t.Fatal(err)
	}
	ps := supervisor.PersistedState{InstanceID: inst.ID,
		LimitsStatus: &limits.Status{State: "failed", Platform: "linux-systemd-scope"}}
	b, _ := json.Marshal(ps)
	if err := config.AtomicWrite(config.SupervisorState(env.home, inst.ID), b, 0o600); err != nil {
		t.Fatal(err)
	}
	c := env.newClient()
	c.mustLogin("owner", "correct horse battery", env.createUser("owner", "correct horse battery", authorization.RoleOwner))
	status, body := c.do("GET", fmt.Sprintf("/api/servers/%d/console/history", inst.ID), nil, nil)
	if status != 200 {
		t.Fatalf("console history = %d %s", status, body)
	}
	if strings.Contains(body, "fallbacksecret") {
		t.Fatalf("console fallback leaked secret: %s", body)
	}
	if !strings.Contains(body, "Server started") || !strings.Contains(body, "could not create the limits scope") {
		t.Fatalf("console fallback missing log/failure lines: %s", body)
	}
}

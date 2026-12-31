package app

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

func TestHytaleWorldDownloadAndBackupOptions(t *testing.T) {
	env := newTestEnv(t)
	client := updateOwner(t, env)
	inst, root, _ := updateFixture(t, env, game.Hytale)
	writeUpdateFixture(t, root, map[string]string{
		"Server/HytaleServer.jar": "jar",
		"Server/config.json":      "{}",
		"Assets.zip":              "assets",
	})
	prefix := fmt.Sprintf("/api/servers/%d", inst.ID)
	checkTypes := func(hasWorld bool) {
		t.Helper()
		var result struct {
			Types []backup.Type `json:"available_types"`
		}
		if status, body := client.do(http.MethodGet, prefix+"/backups?view=details", nil, &result); status != http.StatusOK {
			t.Fatalf("backup options: %d %s", status, body)
		}
		if slices.Contains(result.Types, backup.TypeWorld) != hasWorld ||
			!slices.Contains(result.Types, backup.TypeFull) || !slices.Contains(result.Types, backup.TypeConfig) {
			t.Fatalf("world present %t, got backup options %v", hasWorld, result.Types)
		}
	}
	checkTypes(false)
	saves := map[string]string{
		"universe/worlds/default/chunk.bin": "saved world",
		"universe/players/player.json":      "saved inventory",
	}
	checkDownload := func(worldPath string) {
		t.Helper()
		var preview files.ArchivePreview
		if status, body := client.do(http.MethodGet, prefix+"/world.zip?preview=true", nil, &preview); status != http.StatusOK {
			t.Fatalf("world download preview: %d %s", status, body)
		}
		if len(preview.Entries) != 1 || preview.Entries[0].Path != worldPath ||
			preview.Entries[0].IsDir == nil || !*preview.Entries[0].IsDir {
			t.Fatalf("unexpected world export preview: %+v", preview)
		}
		status, body := client.do(http.MethodGet, prefix+"/world.zip", nil, nil)
		if status != http.StatusOK {
			t.Fatalf("world download: %d %s", status, body)
		}
		archive, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, entry := range archive.File {
			if entry.FileInfo().IsDir() {
				continue
			}
			want, ok := saves[entry.Name]
			if !ok {
				t.Fatalf("world download includes unrelated file %s", entry.Name)
			}
			file, err := entry.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(file)
			_ = file.Close()
			if err != nil || string(data) != want {
				t.Fatalf("%s: %q (%v)", entry.Name, data, err)
			}
			count++
		}
		if count != len(saves) {
			t.Fatalf("expected %d save files, got %d", len(saves), count)
		}
	}
	for path, data := range saves {
		writeUpdateFixture(t, root, map[string]string{filepath.Join("Server", path): data})
	}
	checkTypes(true)
	checkDownload("Server/universe")
	var configPreview files.ArchivePreview
	status, body := client.do(http.MethodGet, prefix+"/backups/preview?type=configuration", nil, &configPreview)
	if status != http.StatusOK || len(configPreview.Entries) != 1 || configPreview.Entries[0].Path != "Server/config.json" {
		t.Fatalf("configuration backup preview: %d %s", status, body)
	}
	for _, name := range []string{"universe", "config.json"} {
		if err := os.Rename(filepath.Join(root, "Server", name), filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	checkTypes(true)
	checkDownload("universe")
}

func TestServerWorldActionsUseRequestedServer(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)
	selected := createScopedFixture(t, env.app, "selected-world")
	target := createScopedFixture(t, env.app, "requested-world")
	if err := env.app.Instances.SetActive(selected.ID); err != nil {
		t.Fatal(err)
	}
	selectedPath := filepath.Join(selected.AbsoluteDir(env.app.Home), "world", "level.dat")
	targetPath := filepath.Join(target.AbsoluteDir(env.app.Home), "world", "level.dat")
	for path, contents := range map[string]string{selectedPath: "selected", targetPath: "requested"} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	prefix := fmt.Sprintf("/api/servers/%d", target.ID)
	status, body := client.do(http.MethodGet, prefix+"/world.zip", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("download: %d %s", status, body)
	}
	archive, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	level, err := archive.Open("world/level.dat")
	if err != nil {
		t.Fatal(err)
	}
	contents, err := io.ReadAll(level)
	_ = level.Close()
	if err != nil || string(contents) != "requested" {
		t.Fatalf("incorrect world download: %q, %v", contents, err)
	}
	var copyResponse struct {
		Operation string `json:"operation_id"`
		Server    struct {
			ID int64 `json:"id"`
		} `json:"server"`
	}
	status, body = client.do(http.MethodPost, prefix+"/duplicate", map[string]string{"display_name": "Requested Copy"}, &copyResponse)
	if status != http.StatusAccepted {
		t.Fatalf("duplicate: %d %s", status, body)
	}
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		op, err := env.app.Operations.Get(copyResponse.Operation)
		if err != nil {
			t.Fatal(err)
		}
		if op.Stage == operations.StageCompleted {
			break
		}
		if op.Stage == operations.StageFailed || time.Now().After(deadline) {
			t.Fatalf("duplicate did not complete: %+v", op)
		}
	}
	clone, err := env.app.Instances.ByID(copyResponse.Server.ID)
	if err != nil {
		t.Fatal(err)
	}
	if contents, err := os.ReadFile(filepath.Join(clone.AbsoluteDir(env.app.Home), "world", "level.dat")); err != nil || string(contents) != "requested" || clone.AutostartEnabled {
		t.Fatalf("incorrect clone: %q, %v, autostart %t", contents, err, clone.AutostartEnabled)
	}
	var reset struct {
		BackupID string `json:"backup_id"`
	}
	status, body = client.do(http.MethodPost, prefix+"/world/reset", map[string]bool{"confirm": true}, &reset)
	if status != http.StatusOK || reset.BackupID == "" {
		t.Fatalf("reset: %d %s", status, body)
	}
	if err := env.app.Backups.Verify(reset.BackupID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(targetPath); !os.IsNotExist(err) {
		t.Fatalf("requested world remains: %v", err)
	}
	if contents, err := os.ReadFile(selectedPath); err != nil || string(contents) != "selected" {
		t.Fatalf("selected world changed: %q, %v", contents, err)
	}
}

func TestWorldResetPartialFailureReturnsSafetyBackup(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)
	inst := createScopedFixture(t, env.app, "partial-reset")
	root := inst.AbsoluteDir(env.app.Home)
	for _, name := range []string{"world", "world_nether"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, "level.dat"), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Make the nether undeletable so removal stops after the main world.
	nether := filepath.Join(root, "world_nether")
	if err := os.Chmod(nether, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(nether, 0o700) })
	var result struct {
		Error    string   `json:"error"`
		BackupID string   `json:"backup_id"`
		Partial  bool     `json:"partial"`
		Removed  []string `json:"removed"`
	}
	status, body := client.do(http.MethodPost,
		fmt.Sprintf("/api/servers/%d/world/reset", inst.ID),
		map[string]bool{"confirm": true}, &result)
	if status != http.StatusInternalServerError || !result.Partial || result.BackupID == "" {
		t.Fatalf("partial reset = %d %+v body %s", status, result, body)
	}
	if !strings.Contains(result.Error, result.BackupID) {
		t.Errorf("error does not name safety backup: %q", result.Error)
	}
	rec, err := env.app.Backups.Get(result.BackupID)
	if err != nil || !rec.Protected {
		t.Fatalf("safety backup not protected: %+v %v", rec, err)
	}
	if err := env.app.Backups.Verify(result.BackupID); err != nil {
		t.Fatalf("safety backup does not verify: %v", err)
	}
}

// World reset is a destructive project operation. It follows the
// catalog: project management, not configuration management.
func TestWorldResetRequiresImportManageNotConfigManage(t *testing.T) {
	env := newTestEnv(t)
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	adminSecret := env.createUser("admin", "correct horse battery", authorization.RoleAdmin)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)
	admin := env.newClient()
	admin.mustLogin("admin", "correct horse battery", adminSecret)
	inst := createScopedFixture(t, env.app, "reset-perm")
	path := fmt.Sprintf("/api/servers/%d/world/reset", inst.ID)
	grant := func(perms ...authorization.Permission) {
		t.Helper()
		list := []string{string(authorization.PermServerView)}
		for _, perm := range perms {
			list = append(list, string(perm))
		}
		payload := getRolePermissions(t, owner)
		if status, body := putRolePermissions(owner, "admin", list, payload.Roles["admin"].Revision, nil); status != 200 {
			t.Fatalf("grant %v = %d %s", perms, status, body)
		}
	}
	grant(authorization.PermConfigManage)
	if status, body := admin.do(http.MethodPost, path, map[string]bool{"confirm": true}, nil); status != 403 {
		t.Fatalf("config-only reset = %d %s, want 403", status, body)
	}
	grant(authorization.PermImportManage)
	if status, _ := admin.do(http.MethodPost, path, map[string]bool{"confirm": true}, nil); status == 403 {
		t.Fatal("import-manage reset still forbidden")
	}
}

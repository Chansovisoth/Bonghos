package app

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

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

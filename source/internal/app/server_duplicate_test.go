package app

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

func TestDuplicateServerUsesSourceParent(t *testing.T) {
	for _, storage := range []string{"managed", "custom managed parent", "standalone external", "linked directory"} {
		t.Run(storage, func(t *testing.T) {
			env := newTestEnv(t)
			client := updateOwner(t, env)
			source := &instance.Instance{
				Slug: "original", DisplayName: "Original", ServerType: game.ModdedJava,
				ServerDirectory: instance.DirectoryFor(game.ModdedJava, "original"), StartupScript: "start.sh",
				AutostartEnabled: true,
			}
			switch storage {
			case "custom managed parent":
				source.ServerDirectory = filepath.Join("servers", "custom", "original")
			case "standalone external", "linked directory":
				parent := t.TempDir()
				source.ServerDirectory = filepath.Join(parent, "original")
				source.ExternalDirectory = true
				if storage == "linked directory" {
					var directory directoryDiscovery
					if status, body := client.do(http.MethodPost, "/api/server-directories", map[string]string{"path": parent}, &directory); status != http.StatusOK {
						t.Fatalf("link directory: %d %s", status, body)
					}
					source.ServerDirectoryID = directory.ID
				}
			}
			if err := env.app.Instances.Create(source); err != nil {
				t.Fatal(err)
			}
			original := source.AbsoluteDir(env.home)
			parent := filepath.Dir(original)
			writeUpdateFixture(t, original, map[string]string{
				"start.sh": "#!/bin/bash\njava -jar server.jar\n", "world/level.dat": "original world",
			})
			if err := os.Symlink("world/level.dat", filepath.Join(original, "world-link")); err != nil {
				t.Fatal(err)
			}
			if err := env.app.recordMount(source); err != nil {
				t.Fatal(err)
			}
			occupied := filepath.Join(parent, "original-copy")
			writeUpdateFixture(t, occupied, map[string]string{"marker": "keep me"})
			var queued struct {
				OperationID string            `json:"operation_id"`
				Server      instance.Instance `json:"server"`
			}
			if status, body := client.do(http.MethodPost, "/api/servers/"+itoa(source.ID)+"/duplicate", map[string]string{}, &queued); status != http.StatusAccepted {
				t.Fatalf("duplicate: %d %s", status, body)
			}
			waitOfficialInstall(t, env, queued.OperationID, operations.StageCompleted)
			clone, err := env.app.Instances.ByID(queued.Server.ID)
			if err != nil {
				t.Fatal(err)
			}
			want := filepath.Join(parent, "original-copy-2")
			if clone.AbsoluteDir(env.home) != want || queued.Server.AbsoluteDir(env.home) != want ||
				clone.ExternalDirectory != source.ExternalDirectory || clone.ServerDirectoryID != source.ServerDirectoryID ||
				clone.AutostartEnabled {
				t.Fatalf("unexpected duplicate location or settings: %+v, want %s", clone, want)
			}
			if clone.ExternalDirectory {
				marker := config.ServerRuntimePath(env.home, clone.ID, ".mount")
				got, err := os.ReadFile(marker)
				mount, mountErr := mountFor(parent)
				if err != nil || mountErr != nil || string(got) != mount {
					t.Fatalf("missing duplicate mount record: %q %v %v", got, err, mountErr)
				}
			}
			assertUpdatedFile(t, original, "world/level.dat", "original world")
			assertUpdatedFile(t, want, "world-link", "original world")
			assertUpdatedFile(t, occupied, "marker", "keep me")
			if err := os.WriteFile(filepath.Join(want, "world/level.dat"), []byte("changed copy"), 0o600); err != nil {
				t.Fatal(err)
			}
			assertUpdatedFile(t, original, "world/level.dat", "original world")
		})
	}
}

func TestDuplicateDoesNotOverwriteFolderCreatedDuringCopy(t *testing.T) {
	env := newTestEnv(t)
	source := env.newServerProject(t, "original")
	parent := filepath.Dir(source.AbsoluteDir(env.home))
	destination := filepath.Join(parent, "new-copy")
	occupy := make(chan error, 1)
	env.app.Operations.OnUpdate(func(op *operations.Operation) {
		if op.Kind == "duplicate-server" && op.Stage == operations.StageMoving {
			occupy <- os.Mkdir(destination, 0o700)
		}
	})
	client := updateOwner(t, env)
	var queued struct {
		OperationID string            `json:"operation_id"`
		Server      instance.Instance `json:"server"`
	}
	if status, body := client.do(http.MethodPost, "/api/servers/"+itoa(source.ID)+"/duplicate",
		map[string]string{"display_name": "New Copy"}, &queued); status != http.StatusAccepted {
		t.Fatalf("duplicate: %d %s", status, body)
	}
	waitOfficialInstall(t, env, queued.OperationID, operations.StageFailed)
	select {
	case err := <-occupy:
		if err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("copy never reached the destination collision")
	}
	entries, err := os.ReadDir(destination)
	if err != nil || len(entries) != 0 {
		t.Fatalf("the occupied destination was overwritten or removed: %v %v", entries, err)
	}
	if _, err := env.app.Instances.ByID(queued.Server.ID); err == nil {
		t.Fatal("failed duplicate left a registered project")
	}
	if staged, err := filepath.Glob(filepath.Join(parent, ".bonghos-duplicate-*")); err != nil || len(staged) != 0 {
		t.Fatalf("failed duplicate left staging folders: %v (%v)", staged, err)
	}
	if _, err := os.Stat(source.AbsoluteDir(env.home)); err != nil {
		t.Fatalf("the original server is unavailable: %v", err)
	}
}

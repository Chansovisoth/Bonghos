package app

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

func TestMoveServerBetweenManagedAndLinkedStorage(t *testing.T) {
	for _, cross := range []bool{false, true} {
		name := "same-filesystem"
		if cross {
			name = "cross-filesystem"
		}
		t.Run(name, func(t *testing.T) {
			env := newTestEnv(t)
			server := env.newServerProject(t, "moving-server")
			original := server.AbsoluteDir(env.home)
			root := t.TempDir()
			if cross {
				var err error
				root, err = os.MkdirTemp("/dev/shm", "bonghos-move-test-")
				if err != nil {
					t.Skipf("no writable second filesystem: %v", err)
				}
				t.Cleanup(func() { _ = os.RemoveAll(root) })
				from, err := moveIdentity(original)
				if err != nil {
					t.Fatal(err)
				}
				to, err := moveIdentity(root)
				if err != nil {
					t.Fatal(err)
				}
				if from.Device == to.Device {
					t.Skip("the test home and /dev/shm are on the same device")
				}
			}
			if err := os.Symlink("world/level.dat", filepath.Join(original, "world-link")); err != nil {
				t.Fatal(err)
			}
			expectedBytes := files.DirSize(original)
			const password = "correct horse battery"
			secret := env.createUser("owner", password, authorization.RoleOwner)
			client := env.newClient()
			client.mustLogin("owner", password, secret)
			var directory directoryDiscovery
			if status, body := client.do(http.MethodPost, "/api/server-directories", map[string]string{"path": root}, &directory); status != http.StatusOK {
				t.Fatalf("link directory: %d %s", status, body)
			}

			path := "/api/servers/" + itoa(server.ID) + "/move"
			destination := filepath.Join(root, server.Slug)
			if err := os.Mkdir(destination, 0o700); err != nil {
				t.Fatal(err)
			}
			if status, body := client.do(http.MethodPost, path, map[string]int64{"directory_id": directory.ID}, nil); status != http.StatusConflict {
				t.Fatalf("move into an occupied folder: %d %s", status, body)
			}
			if err := os.Remove(destination); err != nil {
				t.Fatal(err)
			}
			release, err := operations.RuntimeLock(env.home, server.ID, ".supervisor.lock")
			if err != nil {
				t.Fatal(err)
			}
			status, body := client.do(http.MethodPost, path, map[string]int64{"directory_id": directory.ID}, nil)
			release()
			if status != http.StatusConflict {
				t.Fatalf("move with a running supervisor lease: %d %s", status, body)
			}

			move := func(dir int64) *instance.Instance {
				t.Helper()
				var response struct {
					OperationID string               `json:"operation_id"`
					Operation   operations.Operation `json:"operation"`
				}
				if status, body := client.do(http.MethodPost, path, map[string]int64{"directory_id": dir}, &response); status != http.StatusAccepted {
					t.Fatalf("move server: %d %s", status, body)
				}
				if response.Operation.ID != response.OperationID || response.Operation.InstanceID != server.ID || response.Operation.Stage != operations.StageQueued {
					t.Fatalf("move response did not include the initial progress: %+v", response)
				}
				for deadline := time.Now().Add(6 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
					op, err := env.app.Operations.Get(response.OperationID)
					if err != nil {
						t.Fatal(err)
					}
					if op.Stage == operations.StageFailed {
						t.Fatalf("move failed: %s", op.Error)
					}
					if op.Stage == operations.StageCompleted {
						if cross && (op.BytesProcessed != expectedBytes || op.TotalBytes != expectedBytes) {
							t.Fatalf("cross-filesystem move reported %d / %d bytes, want %d", op.BytesProcessed, op.TotalBytes, expectedBytes)
						}
						if !cross && (op.BytesProcessed != 0 || op.TotalBytes != 0) {
							t.Fatalf("same-filesystem rename reported copied bytes: %+v", op)
						}
						project, err := env.app.Instances.ByID(server.ID)
						if err != nil {
							t.Fatal(err)
						}
						return project
					}
				}
				t.Fatal("move did not finish")
				return nil
			}
			checkMove := func(project *instance.Instance, from, to string, dir int64) {
				t.Helper()
				if project.ID != server.ID || project.DisplayName != server.DisplayName || project.ServerDirectoryID != dir ||
					project.ExternalDirectory != (dir != 0) || project.AbsoluteDir(env.home) != to {
					t.Fatalf("unexpected moved server: %+v", project)
				}
				if err := env.app.checkStorage(project); err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(from); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("original folder still present: %v", err)
				}
				data, err := os.ReadFile(filepath.Join(to, "world-link"))
				if err != nil || string(data) != "ORIGINAL WORLD" {
					t.Fatalf("world link did not survive move: %q, %v", data, err)
				}
				if _, err := os.Lstat(config.ServerRuntimePath(env.home, server.ID, serverMoveSuffix)); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("completed move left a journal: %v", err)
				}
			}
			checkMove(move(directory.ID), original, destination, directory.ID)
			checkMove(move(0), destination, original, 0)
		})
	}
}

func TestInterruptedServerMoveRestoresOriginalDirectory(t *testing.T) {
	env := newTestEnv(t)
	server := env.newServerProject(t, "interrupted-move")
	root := t.TempDir()
	result, err := env.app.DB.Exec("INSERT INTO server_directories(path,linked) VALUES(?,1)", root)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	move, _, err := env.app.prepareServerMove(server, dir)
	if err != nil {
		t.Fatal(err)
	}
	move.OperationID = "interrupted-before-commit"
	if err := env.app.saveServerMove(move); err != nil {
		t.Fatal(err)
	}
	if err := renameMoveDirectory(move.Source, move.Destination); err != nil {
		t.Fatal(err)
	}
	env.app.recoverServerMoves()
	if !moveMatches(move.Source, move.SourceIdentity) {
		t.Fatal("recovery did not restore the original directory")
	}
	if _, err := os.Stat(move.Destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("uncommitted move remained in the destination: %v", err)
	}
}

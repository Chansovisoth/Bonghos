package app

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/instance"
)

func makeDirectoryFixture(t *testing.T, dir, folder string) string {
	t.Helper()
	path := filepath.Join(dir, folder)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "server.properties"), []byte("motd=Drive fixture\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func linkDirectoryTest(t *testing.T, c *client, path string) instance.ServerDirectory {
	t.Helper()
	var dir instance.ServerDirectory
	if status, body := c.do(http.MethodPost, "/api/server-directories", map[string]string{"path": path}, &dir); status != 200 || dir.ID == 0 {
		t.Fatalf("link directory: %d %s", status, body)
	}
	return dir
}

func TestServerDirectoryRelinkUnlinkAndRestoreIdentity(t *testing.T) {
	env := newTestEnv(t)
	c := env.newClient()
	c.mustLogin("owner", "correct horse battery", env.createUser("owner", "correct horse battery", authorization.RoleOwner))
	project := env.newServerProject(t, "moved-pack")
	project.JavaSelection = "auto"
	project.JVMXmx = "7G"
	if err := env.app.Instances.Update(project); err != nil {
		t.Fatal(err)
	}
	if err := env.app.Instances.SetActive(project.ID); err != nil {
		t.Fatal(err)
	}
	old := project.AbsoluteDir(env.home)
	if err := os.WriteFile(filepath.Join(old, "server.properties"), []byte("motd=Moved world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hdd := t.TempDir()
	dir := linkDirectoryTest(t, c, hdd)
	endpoint := "/api/server-directories/" + itoa(dir.ID)
	add := endpoint + "/projects"
	makeDirectoryFixture(t, hdd, "unrelated")
	if status, _ := c.do(http.MethodPost, add, map[string]any{"folder": "unrelated", "project_id": project.ID}, nil); status != 409 {
		t.Fatalf("existing original folder was overridden: %d", status)
	}
	destination := filepath.Join(hdd, "moved-pack")
	if err := os.Rename(old, destination); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(destination, filepath.Join(hdd, "alias")); err != nil {
		t.Fatal(err)
	}
	var listing struct {
		Candidates []directoryCandidate
		Missing    []struct{ ID int64 } `json:"missing_projects"`
	}
	if status, body := c.do(http.MethodGet, add, nil, &listing); status != 200 {
		t.Fatalf("scan: %d %s", status, body)
	}
	found := false
	for _, candidate := range listing.Candidates {
		if candidate.Folder == "alias" {
			t.Fatal("directory scan followed a symlink")
		}
		if candidate.Folder == "moved-pack" && len(candidate.Suggested) == 1 && candidate.Suggested[0] == project.ID {
			found = true
		}
	}
	if !found || len(listing.Missing) != 1 || listing.Missing[0].ID != project.ID {
		t.Fatalf("moved project was not suggested: %+v", listing)
	}
	if status, _ := c.do(http.MethodPost, add, map[string]any{"folder": "moved-pack"}, nil); status != 409 {
		t.Fatalf("implicit duplicate accepted: %d", status)
	}
	var relinked instance.Instance
	if status, body := c.do(http.MethodPost, add, map[string]any{"folder": "moved-pack", "project_id": project.ID}, &relinked); status != 200 {
		t.Fatalf("relink: %d %s", status, body)
	}
	if relinked.ID != project.ID || relinked.Slug != project.Slug || relinked.JVMXmx != "7G" || relinked.ServerDirectoryID != dir.ID || !relinked.ExternalDirectory {
		t.Fatalf("project identity/settings lost: %+v", relinked)
	}
	assertActive := func(expected int64) {
		t.Helper()
		active, err := env.app.Instances.ActiveID()
		if err != nil || active != expected {
			t.Fatalf("active project = %d, %v; want %d", active, err, expected)
		}
	}
	assertActive(project.ID)
	scopedFiles := "/api/files/content?server_id=" + itoa(project.ID) + "&path=server.properties"
	if status, body := c.do(http.MethodGet, scopedFiles, nil, nil); status != 200 || !strings.Contains(body, "Moved world") {
		t.Fatalf("Files did not resolve to the HDD: %d %s", status, body)
	}
	if status, _ := c.do(http.MethodPost, add, map[string]any{"folder": "moved-pack", "confirm_new": true}, nil); status != 409 {
		t.Fatalf("duplicate location accepted: %d", status)
	}
	if status, _ := c.do(http.MethodPost, add, map[string]any{"folder": "alias", "confirm_new": true}, nil); status != 400 {
		t.Fatalf("symlink accepted: %d", status)
	}
	if status, body := c.do(http.MethodDelete, endpoint, nil, nil); status != 200 {
		t.Fatalf("unlink: %d %s", status, body)
	}
	assertActive(0)
	assertFileContains(t, filepath.Join(destination, "server.properties"), "motd=Moved world")
	if status, _ := c.do(http.MethodGet, scopedFiles, nil, nil); status != 409 {
		t.Fatalf("unlinked project accessible from Files: %d", status)
	}
	projects, err := env.app.Instances.List()
	if err != nil || len(projects) != 0 {
		t.Fatalf("unlinked projects in active inventory: %+v %v", projects, err)
	}
	if reattached := linkDirectoryTest(t, c, hdd); reattached.ID != dir.ID {
		t.Fatalf("reattachment did not reuse the directory: %+v", reattached)
	}
	if inst, err := env.app.Instances.ByID(project.ID); err != nil || inst.ServerDirectory != destination || inst.JVMXmx != "7G" {
		t.Fatalf("reattachment did not restore the project: %+v %v", inst, err)
	}
}

func TestServerDirectoryValidationAndLegacyLink(t *testing.T) {
	env := newTestEnv(t)
	c := env.newClient()
	c.mustLogin("owner", "correct horse battery", env.createUser("owner", "correct horse battery", authorization.RoleOwner))
	viewer := env.newClient()
	viewer.mustLogin("viewer", "correct horse battery", env.createUser("viewer", "correct horse battery", authorization.RoleViewer))
	hdd := t.TempDir()
	other := t.TempDir()
	first := makeDirectoryFixture(t, hdd, "same-name")
	makeDirectoryFixture(t, other, "same-name")
	if status, _ := viewer.do(http.MethodPost, "/api/server-directories", map[string]string{"path": hdd}, nil); status != 403 {
		t.Fatalf("viewer linked a directory: %d", status)
	}
	for _, path := range []string{".", "/", env.home, filepath.Join(env.home, "system")} {
		if status, _ := c.do(http.MethodPost, "/api/server-directories", map[string]string{"path": path}, nil); status != 400 {
			t.Fatalf("unsafe root %s accepted: %d", path, status)
		}
	}
	var legacy struct{ Server instance.Instance }
	if status, body := c.do(http.MethodPost, "/api/imports/existing-directory",
		map[string]any{"path": first, "display_name": "Same Name", "mode": "link", "confirm_link": true}, &legacy); status != 200 {
		t.Fatalf("legacy project link: %d %s", status, body)
	}
	if !legacy.Server.ExternalDirectory || legacy.Server.ServerDirectory != first {
		t.Fatalf("legacy project location not persisted: %+v", legacy.Server)
	}
	firstDir := linkDirectoryTest(t, c, hdd)
	if adopted, err := env.app.Instances.ByID(legacy.Server.ID); err != nil || adopted.ServerDirectoryID != firstDir.ID {
		t.Fatalf("existing child was not grouped: %+v %v", adopted, err)
	}
	for _, path := range []string{hdd, first} {
		if status, _ := c.do(http.MethodPost, "/api/server-directories", map[string]string{"path": path}, nil); status != 409 {
			t.Fatalf("duplicate or overlapping directory accepted: %d", status)
		}
	}
	rootAlias := filepath.Join(t.TempDir(), "hdd")
	if err := os.Symlink(hdd, rootAlias); err != nil {
		t.Fatal(err)
	}
	if status, _ := c.do(http.MethodPost, "/api/server-directories", map[string]string{"path": rootAlias}, nil); status != 409 {
		t.Fatalf("directory alias accepted: %d", status)
	}
	secondDir := linkDirectoryTest(t, c, other)
	secondRoute := "/api/server-directories/" + itoa(secondDir.ID) + "/projects"
	var second instance.Instance
	if status, body := c.do(http.MethodPost, secondRoute, map[string]any{"folder": "same-name"}, &second); status != 200 {
		t.Fatalf("distinct server with same folder name: %d %s", status, body)
	}
	if second.Slug == legacy.Server.Slug || second.ServerDirectoryID != secondDir.ID {
		t.Fatalf("same name collided with an existing project: %+v", second)
	}
	if status, _ := c.do(http.MethodPost, secondRoute, map[string]any{"folder": "../same-name"}, nil); status != 400 {
		t.Fatalf("non-child path accepted: %d", status)
	}
}

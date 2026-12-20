package app

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
)

func TestHytaleDiscoveryAudit(t *testing.T) {
	for _, command := range []string{"discovery link secret", " /Discovery\tlink secret"} {
		if consoleAuditDetail(command) != "[redacted]" {
			t.Fatal("discovery credential visible in audit")
		}
	}
	if consoleAuditDetail("say hello") != "say hello" {
		t.Fatal("unrelated command changed")
	}
}

func TestHytaleRejectsAssetsOnlyBeforePublishing(t *testing.T) {
	env := newTestEnv(t)
	client := updateOwner(t, env)
	src := t.TempDir()
	osPath := filepath.Join(src, "Assets.zip")
	assetZip := updateZip(t, "Server/NPC/example.json", "{}")
	if err := os.WriteFile(osPath, []byte(assetZip), 0o600); err != nil {
		t.Fatal(err)
	}
	var queued struct {
		OperationID string            `json:"operation_id"`
		Server      instance.Instance `json:"server"`
	}
	request := map[string]any{"path": osPath, "display_name": "Only assets", "server_type": game.Hytale}
	if status, body := client.do(http.MethodPost, "/api/imports/local-archive", request, &queued); status != http.StatusOK {
		t.Fatalf("import: %d %s", status, body)
	}
	waitOfficialInstall(t, env, queued.OperationID, "failed")
	op, err := env.app.Operations.Get(queued.OperationID)
	if err != nil || !strings.Contains(op.Error, "complete Hytale server pack") {
		t.Fatalf("incorrect failure for assets-only archive: %+v %v", op, err)
	}
	if _, err := os.Stat(queued.Server.AbsoluteDir(env.home)); !os.IsNotExist(err) {
		t.Fatalf("published assets-only archive: %v", err)
	}
	request["path"] = src
	request["display_name"] = "Only assets folder"
	request["mode"] = "move"
	if status, body := client.do(http.MethodPost, "/api/imports/existing-directory", request, nil); status != http.StatusBadRequest ||
		!strings.Contains(body, "complete Hytale server pack") {
		t.Fatalf("assets-only directory: %d %s", status, body)
	}
	if _, err := os.Stat(osPath); err != nil {
		t.Fatalf("invalid import changed the source: %v", err)
	}
}

func TestHytaleImportConfiguresSelectedRuntimeAndPort(t *testing.T) {
	env := newTestEnv(t)
	client := env.newClient()
	const password = "correct horse battery"
	secret := env.createUser("owner", password, authorization.RoleOwner)
	client.mustLogin("owner", password, secret)
	files := t.TempDir()
	javaHome := filepath.Join(files, "jdk-25")
	javaPath := filepath.Join(javaHome, "bin", "java")
	if err := os.MkdirAll(filepath.Dir(javaPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(javaPath, []byte("unexecuted Java fixture"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(javaHome, "release"), []byte("JAVA_VERSION=\"25.0.1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	existing := &instance.Instance{Slug: "existing-hytale", DisplayName: "Existing Hytale", ServerType: game.Hytale, JavaSelection: javaPath}
	if err := env.app.Instances.Create(existing); err != nil {
		t.Fatal(err)
	}
	var installs []minecraft.JavaInstall
	if status, body := client.do(http.MethodGet, "/api/java?server_type=hytale", nil, &installs); status != http.StatusOK {
		t.Fatalf("Java runtimes: %d %s", status, body)
	}
	for _, java := range installs {
		if java.Path == javaPath {
			t.Fatal("saved project metadata must not authorize an extra JDK")
		}
	}
	t.Setenv("PATH", filepath.Dir(javaPath)+":"+os.Getenv("PATH"))
	if status, body := client.do(http.MethodGet, "/api/java?server_type=hytale", nil, &installs); status != http.StatusOK {
		t.Fatalf("Java runtimes: %d %s", status, body)
	}
	found := false
	for _, java := range installs {
		if java.Path == javaPath && java.Version == "25" {
			found = true
		}
	}
	if !found {
		t.Fatal("the JDK on the host PATH was omitted")
	}

	var jarData bytes.Buffer
	jar := zip.NewWriter(&jarData)
	manifest, err := jar.Create("META-INF/MANIFEST.MF")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(manifest, "Manifest-Version: 1.0\r\nImplementation-Version: 2026.12.\r\n 11-test\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	if err := jar.Close(); err != nil {
		t.Fatal(err)
	}
	var payload bytes.Buffer
	archive := zip.NewWriter(&payload)
	for path, data := range map[string]string{
		"game/Server/HytaleServer.jar":   jarData.String(),
		"game/Assets.zip":                "test assets",
		"game/hytale-network.properties": "port=5520\nbind-address=127.0.0.1\n# retained\n",
	} {
		file, err := archive.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(file, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(files, "game.zip")
	if err := os.WriteFile(archivePath, payload.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	request := map[string]any{
		"path": archivePath, "display_name": "Hytale Test", "server_type": game.Hytale,
		"settings": importSettings{Port: "65536", JavaSelection: javaPath},
	}
	if status, body := client.do(http.MethodPost, "/api/imports/local-archive", request, nil); status != http.StatusBadRequest {
		t.Fatalf("invalid port: %d %s", status, body)
	}
	request["settings"] = importSettings{Port: "5521", JavaSelection: javaPath}
	var queued struct {
		OperationID string            `json:"operation_id"`
		Server      instance.Instance `json:"server"`
	}
	if status, body := client.do(http.MethodPost, "/api/imports/local-archive", request, &queued); status != http.StatusOK {
		t.Fatalf("install: %d %s", status, body)
	}
	waitOfficialInstall(t, env, queued.OperationID, "completed")
	project, err := env.app.Instances.ByID(queued.Server.ID)
	if err != nil || project.JavaSelection != javaPath {
		t.Fatalf("runtime selection: %+v %v", project, err)
	}
	var listed struct {
		Servers []instance.Instance `json:"servers"`
	}
	if status, body := client.do(http.MethodGet, "/api/servers", nil, &listed); status != http.StatusOK {
		t.Fatalf("server list: %d %s", status, body)
	}
	for _, server := range listed.Servers {
		if server.ID == project.ID {
			if server.GameVersion != "2026.12.11-test" {
				t.Fatalf("Hytale version: %q", server.GameVersion)
			}
			goto versionFound
		}
	}
	t.Fatal("imported Hytale server missing from list")
versionFound:
	profile, _ := game.Lookup(game.Hytale)
	dir := project.AbsoluteDir(env.app.Home)
	endpoints, err := profile.Endpoints(dir)
	if err != nil || len(endpoints) != 1 || endpoints[0].Protocol != "udp" || endpoints[0].Port != 5521 || endpoints[0].Address != "127.0.0.1" {
		t.Fatalf("Hytale endpoints: %+v %v", endpoints, err)
	}
	if info, err := os.Stat(filepath.Join(dir, "Server", "mods")); err != nil || !info.IsDir() {
		t.Fatalf("mods folder was not created: %v", err)
	}
}

package app

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/game"
)

type officialTestTransport func(*http.Request) (*http.Response, error)

func (f officialTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOfficialBedrockInstallConfiguresVersionAndWorld(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("official Bedrock distribution is x86-64")
	}
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for name, content := range map[string]string{
		"bedrock_server":    "test fixture executable",
		"server.properties": "server-name=Original\ntransport=nethernet\nserver-udp-ports=19132\n# preserved\n",
	} {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(file, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	const archiveURL = "https://www.minecraft.net/bedrockdedicatedserver/bin-linux/bedrock-server-1.26.66.1.zip"
	previous := mojangHTTP
	defer func() { mojangHTTP = previous }()
	mojangHTTP = &http.Client{Transport: officialTestTransport(func(r *http.Request) (*http.Response, error) {
		if !strings.HasPrefix(r.UserAgent(), "Mozilla/5.0") {
			t.Errorf("Mojang request user agent = %q, want browser user agent", r.UserAgent())
		}
		var body []byte
		status := http.StatusOK
		switch r.URL.String() {
		case bedrockCatalog:
			body = []byte(`{"result":{"links":[{"downloadType":"serverBedrockLinux","downloadUrl":"` + archiveURL + `"}]}}`)
		case archiveURL:
			body = archive.Bytes()
		default:
			status = http.StatusNotFound
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body))}, nil
	})}

	env := newTestEnv(t)
	customRoot := t.TempDir()
	// Exercise an actual cross-filesystem install when Linux shared memory is available.
	if shared, err := os.MkdirTemp("/dev/shm", "bonghos-install-test-"); err == nil {
		customRoot = shared
		t.Cleanup(func() { _ = os.RemoveAll(shared) })
	}
	secret := env.createUser("creator", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("creator", "correct horse battery", secret)
	var catalog officialCatalog
	if code, body := client.do("GET", "/api/official-versions?server_type="+game.Bedrock, nil, &catalog); code != 200 || catalog.Latest != "1.26.66.1" || len(catalog.Versions) != 1 {
		t.Fatalf("load versions: %d %s", code, body)
	}
	setup := officialSetup{
		DisplayName: "Bedrock fixture", ServerType: game.Bedrock, Version: catalog.Latest, Port: 29010,
		Message: "Fixture name", World: "Fixture world", MaxPlayers: 7, Difficulty: "hard", Mode: "creative",
		AllowList: &[]bool{true}[0], ServerPath: filepath.Join(customRoot, "bedrock-fixture"),
	}
	if code, body := client.do("POST", "/api/servers/official", setup, nil); code != 400 || !strings.Contains(body, "EULA") {
		t.Fatalf("unaccepted license: %d %s", code, body)
	}
	setup.AcceptEULA = true
	var queued struct {
		OperationID string `json:"operation_id"`
		Server      struct {
			ID int64 `json:"id"`
		}
	}
	if code, body := client.do("POST", "/api/servers/official", setup, &queued); code != 202 {
		t.Fatalf("create Bedrock: %d %s", code, body)
	}
	waitOfficialInstall(t, env, queued.OperationID, "completed")
	inst, err := env.app.Instances.ByID(queued.Server.ID)
	if err != nil || inst.MinecraftVersion != catalog.Latest || !inst.ExternalDirectory || inst.ServerDirectory != setup.ServerPath {
		t.Fatalf("installed metadata: %+v, %v", inst, err)
	}
	dir := inst.AbsoluteDir(env.home)
	cfg, err := os.ReadFile(filepath.Join(dir, "server.properties"))
	if err != nil {
		t.Fatal(err)
	}
	for _, prop := range []string{"server-name=Fixture name", "level-name=Fixture world", "gamemode=creative", "difficulty=hard",
		"server-port=29010", "server-udp-ports=29010", "max-players=7", "allow-list=true", "# preserved"} {
		if !strings.Contains(string(cfg), prop) {
			t.Errorf("missing %q in installed settings", prop)
		}
	}
	if entry, err := os.Stat(filepath.Join(dir, "bedrock_server")); err != nil || entry.Mode().Perm()&0o100 == 0 {
		t.Fatalf("Bedrock binary was not prepared: %v, %v", entry, err)
	}

	setup.ServerPath = ""
	setup.DisplayName = "Retry fixture"
	setup.Version = "1.25.99.1"
	for range 2 {
		if code, body := client.do("POST", "/api/servers/official", setup, &queued); code != 202 {
			t.Fatalf("retry creation after unavailable archive: %d %s", code, body)
		}
		waitOfficialInstall(t, env, queued.OperationID, "failed")
		if _, err := env.app.Instances.ByID(queued.Server.ID); err == nil {
			t.Fatal("failed creation left a pending server")
		}
	}
	setup.DisplayName = "Local ZIP fixture"
	setup.Version = ""
	setup.ServerPath = filepath.Join(customRoot, "bedrock-local")
	setup.ArchivePath = filepath.Join(t.TempDir(), "bedrock-server-1.26.63.1.zip")
	if err := os.WriteFile(setup.ArchivePath, archive.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, body := client.do("POST", "/api/servers/official", setup, &queued); code != 202 {
		t.Fatalf("install local Bedrock ZIP: %d %s", code, body)
	}
	waitOfficialInstall(t, env, queued.OperationID, "completed")
	inst, err = env.app.Instances.ByID(queued.Server.ID)
	if err != nil || inst.MinecraftVersion != "1.26.63.1" || inst.SourceType != "local-archive" ||
		!inst.ExternalDirectory || inst.ServerDirectory != setup.ServerPath {
		t.Fatalf("local install metadata: %+v, %v", inst, err)
	}

}

func waitOfficialInstall(t *testing.T, env *testEnv, id, expected string) {
	t.Helper()
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); {
		op, err := env.app.Operations.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		switch op.Stage {
		case "completed", "cancelled", "failed":
			if op.Stage != expected {
				t.Fatalf("installation ended at %s, want %s: %s", op.Stage, expected, op.Error)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("installation did not finish")
}

func TestOfficialJavaSettingsAreReadyBeforeFirstStart(t *testing.T) {
	setup := officialSetup{ServerType: game.VanillaJava, DisplayName: "New Java", World: "Fresh Java world", AcceptEULA: true}
	if err := setup.defaults(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := writeOfficialSettings(dir, setup); err != nil {
		t.Fatal(err)
	}
	p, _ := game.Lookup(game.VanillaJava)
	props, err := game.ReadSettings(dir, p)
	if err != nil || props["level-name"] != setup.World || props["online-mode"] != "true" || props["server-port"] != "25565" ||
		props["white-list"] != "true" || props["enforce-whitelist"] != "true" {
		t.Fatalf("properties: %v, %v", props, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "eula.txt"))
	if err != nil || !containsEulaTrue(string(data)) {
		t.Fatalf("license: %v, %v", data, err)
	}
}

func TestRecommendJavaReleaseUsesInstalledRuntime(t *testing.T) {
	catalog := officialCatalog{Latest: "26.3", Versions: []officialVersion{
		{ID: "26.4-pre-1", Channel: "snapshot", url: "https://piston-meta.mojang.com/test/preview"},
		{ID: "26.3", Channel: "release", url: "https://piston-meta.mojang.com/test/latest"},
		{ID: "1.21.11", Channel: "release", url: "https://piston-meta.mojang.com/test/compatible"},
	}}
	previous := mojangHTTP
	defer func() { mojangHTTP = previous }()
	mojangHTTP = &http.Client{Transport: officialTestTransport(func(r *http.Request) (*http.Response, error) {
		major := 25
		if r.URL.Path == "/test/compatible" {
			major = 21
		}
		if r.URL.Path == "/test/preview" {
			t.Fatal("recommendation queried a snapshot")
		}
		body := fmt.Sprintf(`{"javaVersion":{"majorVersion":%d},"downloads":{"server":{
			"url":"https://piston-data.mojang.com/test/server.jar","SHA1":"%s","size":100}}}`, major, strings.Repeat("a", 40))
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	recommendJavaRelease(context.Background(), &catalog, map[int]bool{21: true}, 1000)
	if catalog.LatestJavaMajor != 25 || catalog.Recommended != "1.21.11" {
		t.Fatalf("catalog recommendation = %q (latest needs Java %d)", catalog.Recommended, catalog.LatestJavaMajor)
	}
}

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
)

func TestParsePaperCatalogAndBuildsPinStable(t *testing.T) {
	catalog, err := parsePaperCatalog([]byte(
		`{"versions":{"1.21":["1.21.11-rc3","1.21.8","1.21.4"],"26.1":["26.1.2","26.1.1"],"1.20":["1.20.6"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if catalog.Latest != "26.1.2" || len(catalog.Versions) != 5 {
		t.Fatalf("catalog %+v", catalog)
	}
	sha := strings.Repeat("a", 64)
	artifact, err := parsePaperBuilds([]byte(`[
	 {"id":61,"channel":"ALPHA","downloads":{"server:default":{"name":"paper.jar","checksums":{"sha256":"`+sha+`"},"size":10,"url":"https://fill-data.papermc.io/v1/objects/x/paper.jar"}}},
	 {"id":59,"channel":"STABLE","downloads":{"server:default":{"name":"paper.jar","checksums":{"sha256":"`+sha+`"},"size":10,"url":"https://fill-data.papermc.io/v1/objects/x/paper.jar"}}},
	 {"id":60,"channel":"STABLE","downloads":{"server:default":{"name":"paper.jar","checksums":{"sha256":"`+sha+`"},"size":10,"url":"https://fill-data.papermc.io/v1/objects/x/paper.jar"}}}
	]`), "1.21.8", 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	if artifact.Build != 60 || artifact.SHA256 != sha || artifact.JavaMajor != 21 {
		t.Fatalf("artifact %+v", artifact)
	}
	if _, err := parsePaperBuilds([]byte(`[{"id":1,"channel":"ALPHA","downloads":{}}]`),
		"26.4", 1<<30); err == nil || !strings.Contains(err.Error(), "no stable build") {
		t.Fatalf("alpha-only accepted: %v", err)
	}
}

func TestPaperLockRoundTrip(t *testing.T) {
	root := t.TempDir()
	lock := paperLock{MinecraftVersion: "1.21.8", Build: 60, Channel: "STABLE",
		SHA256: strings.Repeat("b", 64), DownloadHost: "fill-data.papermc.io"}
	if err := writePaperLock(root, lock); err != nil {
		t.Fatal(err)
	}
	got, ok := readPaperLock(root)
	if !ok || got.Build != 60 || got.MinecraftVersion != "1.21.8" || got.InstalledAt == "" {
		t.Fatalf("%+v ok=%v", got, ok)
	}
}

func TestOfficialSetupPaperAndModdedDefaults(t *testing.T) {
	paper := officialSetup{DisplayName: "Paper", ServerType: game.PaperJava, Version: "1.21.8"}
	if err := paper.defaults(); err != nil {
		t.Fatal(err)
	}
	if !paper.allowList() || paper.Port != 25565 {
		t.Fatalf("paper defaults %+v allow=%v", paper, paper.allowList())
	}
	modded := officialSetup{DisplayName: "Modded", ServerType: game.ModdedJava,
		Version: "1.21.1", Loader: "NeoForge"}
	if err := modded.defaults(); err != nil {
		t.Fatal(err)
	}
	if modded.Loader != "neoforge" || !modded.allowList() {
		t.Fatalf("modded defaults %+v", modded)
	}
	bad := officialSetup{DisplayName: "Bad", ServerType: game.ModdedJava, Version: "1.21.1", Loader: "quilt"}
	if err := bad.defaults(); err == nil {
		t.Fatal("quilt loader accepted")
	}
	cross := officialSetup{DisplayName: "Cross", ServerType: game.PaperJava, Version: "1.21.8", Loader: "fabric"}
	if err := cross.defaults(); err == nil {
		t.Fatal("loader option accepted for Paper")
	}
}

func TestOverrideLayersPrecedenceAndProtectedPaths(t *testing.T) {
	pack := t.TempDir()
	root := t.TempDir()
	write := func(base, rel, content string) {
		path := filepath.Join(base, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	write(pack, "overrides/config/a.toml", "base")
	write(pack, "overrides/eula.txt", "eula=true")
	write(pack, "server-overrides/config/a.toml", "server")
	write(pack, "client-overrides/config/a.toml", "client")
	for _, layer := range []string{"overrides", "server-overrides"} {
		if _, _, err := copyOverrideLayer(filepath.Join(pack, layer), root, 1<<20); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "config", "a.toml"))
	if err != nil || string(data) != "server" {
		t.Fatalf("precedence: %q %v", data, err)
	}
	if _, err := os.Lstat(filepath.Join(root, "eula.txt")); !os.IsNotExist(err) {
		t.Fatal("override planted eula.txt")
	}
}

func TestFinishLoaderInstallFabricFixture(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"fabric-server-launch.jar", "server.jar"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("jar"), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	adapter, err := minecraft.LoaderAdapterFor("fabric")
	if err != nil {
		t.Fatal(err)
	}
	script, err := finishLoaderInstall(root, "fabric", adapter)
	if err != nil {
		t.Fatal(err)
	}
	if script != "run.sh" && script != "run.bat" {
		t.Fatalf("script %s", script)
	}
	args, err := os.ReadFile(filepath.Join(root, "user_jvm_args.txt"))
	if err != nil || !strings.Contains(string(args), "-Xmx2G") {
		t.Fatalf("jvm args %q %v", args, err)
	}
	if info, err := os.Lstat(filepath.Join(root, "mods")); err != nil || !info.IsDir() {
		t.Fatalf("mods dir missing: %v", err)
	}
}

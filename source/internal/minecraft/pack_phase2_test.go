package minecraft

import (
	"archive/zip"
	"crypto/sha1"
	"crypto/sha512"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectPackRefusesCurseForgeClientPack(t *testing.T) {
	got := InspectPackNames([]string{"manifest.json", "modlist.html", "overrides/config/a.toml", "overrides/mods/only.jar"})
	if !got.Refuse || got.Kind != PackCurseForgeClient {
		t.Fatalf("got %+v", got)
	}
	if !strings.Contains(got.Reason, "Additional Files") {
		t.Fatalf("reason not actionable: %s", got.Reason)
	}
}

func TestInspectPackAcceptsCurseForgeServerPackWithWarning(t *testing.T) {
	got := InspectPackNames([]string{"ServerFiles/mods/a.jar", "ServerFiles/mods/b.jar",
		"ServerFiles/startserver.sh", "ServerFiles/options.txt", "ServerFiles/config/x.toml"})
	if got.Refuse || got.Kind != PackServer {
		t.Fatalf("got %+v", got)
	}
	joined := strings.Join(got.Warnings, " ")
	if !strings.Contains(joined, "not run during inspection") || !strings.Contains(joined, "options.txt") {
		t.Fatalf("warnings missing: %v", got.Warnings)
	}
}

func TestInspectPackVelocityDeferredAndClientRefused(t *testing.T) {
	v := InspectPackNames([]string{"velocity.toml", "forwarding.secret", "plugins/x.jar"})
	if !v.Refuse || v.Kind != PackVelocity || !strings.Contains(v.Reason, "deferred") {
		t.Fatalf("velocity: %+v", v)
	}
	c := InspectPackNames([]string{"launcher_profiles.json", "options.txt", "servers.dat", "saves/world/level.dat"})
	if !c.Refuse || c.Kind != PackClient {
		t.Fatalf("client: %+v", c)
	}
	m := InspectPackNames([]string{"modrinth.index.json", "overrides/config/a.toml", "server-overrides/config/b.toml"})
	if m.Refuse || m.Kind != PackModrinth {
		t.Fatalf("mrpack: %+v", m)
	}
}

func TestInspectZipPackReadsNamesOnly(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "pack.zip")
	f, _ := os.Create(archive)
	w := zip.NewWriter(f)
	for _, name := range []string{"manifest.json", "overrides/config/a.toml"} {
		entry, _ := w.Create(name)
		_, _ = entry.Write([]byte("{}"))
	}
	_ = w.Close()
	_ = f.Close()
	got, ok := InspectZipPack(archive, 100)
	if !ok || !got.Refuse {
		t.Fatalf("got %+v ok=%v", got, ok)
	}
}

func mrpackFixture(t *testing.T) (MrpackIndex, []byte) {
	t.Helper()
	content := []byte("mod-bytes")
	h512 := sha512.Sum512(content)
	h1 := sha1.Sum(content)
	indexJSON := `{"formatVersion":1,"game":"minecraft","versionId":"1.0","name":"Pack",
	 "files":[
	  {"path":"mods/a.jar","hashes":{"sha512":"` + hex.EncodeToString(h512[:]) + `","sha1":"` + hex.EncodeToString(h1[:]) + `"},
	   "env":{"client":"required","server":"required"},
	   "downloads":["https://cdn.modrinth.com/data/x/versions/y/a.jar"],"fileSize":9},
	  {"path":"mods/client.jar","hashes":{"sha512":"` + strings.Repeat("a", 128) + `"},
	   "env":{"client":"required","server":"unsupported"},
	   "downloads":["https://github.com/example/mod/releases/download/v1/client.jar"],"fileSize":3}],
	 "dependencies":{"minecraft":"1.21.8","fabric-loader":"0.17.2"}}`
	index, err := ParseMrpackIndex([]byte(indexJSON))
	if err != nil {
		t.Fatal(err)
	}
	return index, content
}

func TestMrpackParseEnvAndVerify(t *testing.T) {
	index, content := mrpackFixture(t)
	loader, version, err := index.Loader()
	if err != nil || loader != "fabric" || version != "0.17.2" || index.MinecraftVersion() != "1.21.8" {
		t.Fatalf("%s %s %v", loader, version, err)
	}
	install, skipped := index.ServerFiles()
	if len(install) != 1 || install[0].Path != "mods/a.jar" || len(skipped) != 1 {
		t.Fatalf("install=%v skipped=%v", install, skipped)
	}
	path := filepath.Join(t.TempDir(), "a.jar")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyMrpackFile(path, install[0]); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("tampered!"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyMrpackFile(path, install[0]); err == nil {
		t.Fatal("tampered file verified")
	}
}

func TestMrpackRejectsUnsafeAndUnverified(t *testing.T) {
	cases := []string{
		`{"formatVersion":1,"game":"minecraft","files":[{"path":"../evil.jar","hashes":{"sha512":"` + strings.Repeat("a", 128) + `"},"downloads":["https://cdn.modrinth.com/x.jar"]}],"dependencies":{"minecraft":"1.21.8","forge":"52.0.0"}}`,
		`{"formatVersion":1,"game":"minecraft","files":[{"path":"mods/a.jar","hashes":{},"downloads":["https://cdn.modrinth.com/x.jar"]}],"dependencies":{"minecraft":"1.21.8","forge":"52.0.0"}}`,
		`{"formatVersion":1,"game":"minecraft","files":[{"path":"mods/a.jar","hashes":{"sha512":"` + strings.Repeat("a", 128) + `"},"downloads":["https://evil.example/x.jar"]}],"dependencies":{"minecraft":"1.21.8","forge":"52.0.0"}}`,
		`{"formatVersion":1,"game":"minecraft","files":[],"dependencies":{"minecraft":"1.21.8","quilt-loader":"0.26.0"}}`,
	}
	for i, data := range cases {
		if _, err := ParseMrpackIndex([]byte(data)); err == nil {
			t.Fatalf("case %d accepted", i)
		}
	}
}

func TestLoaderAdaptersSeparate(t *testing.T) {
	forge, _ := LoaderAdapterFor("forge")
	jar, sha, err := forge.InstallerURL("1.20.1", "47.4.0")
	if err != nil || !strings.Contains(jar, "maven.minecraftforge.net") || sha != jar+".sha256" {
		t.Fatalf("%s %s %v", jar, sha, err)
	}
	if got := forge.InstallArgs("installer.jar", "1.20.1", "47.4.0"); got[len(got)-1] != "--installServer" {
		t.Fatalf("forge args %v", got)
	}
	neo, _ := LoaderAdapterFor("neoforge")
	jar, _, err = neo.InstallerURL("1.21.1", "21.1.200")
	if err != nil || !strings.Contains(jar, "maven.neoforged.net") {
		t.Fatalf("%s %v", jar, err)
	}
	fabric, _ := LoaderAdapterFor("fabric")
	args := fabric.InstallArgs("installer.jar", "1.21.8", "0.17.2")
	if !strings.Contains(strings.Join(args, " "), "-downloadMinecraft") {
		t.Fatalf("fabric args %v", args)
	}
	if name, _ := fabric.StartupScript(); name != "run.sh" {
		t.Fatalf("fabric script %s", name)
	}
	if _, err := LoaderAdapterFor("quilt"); err == nil {
		t.Fatal("quilt accepted")
	}
}

func TestLoaderLatestParsing(t *testing.T) {
	v, err := ParseFabricLoaderVersions([]byte(`[{"loader":{"version":"0.18.0","stable":false}},{"loader":{"version":"0.17.2","stable":true}}]`))
	if err != nil || v != "0.17.2" {
		t.Fatalf("%s %v", v, err)
	}
	v, err = ParseForgePromotions([]byte(`{"promos":{"1.20.1-latest":"47.4.10","1.20.1-recommended":"47.4.0"}}`), "1.20.1")
	if err != nil || v != "47.4.0" {
		t.Fatalf("%s %v", v, err)
	}
	v, err = ParseNeoForgeVersions([]byte(`{"versions":["21.1.90","21.1.200","21.1.201-beta","21.4.10"]}`), "1.21.1")
	if err != nil || v != "21.1.200" {
		t.Fatalf("%s %v", v, err)
	}
	if mc, ok := NeoForgeMinecraftVersion("26.3.0.119"); !ok || mc != "26.3" {
		t.Fatalf("%s %v", mc, ok)
	}
}

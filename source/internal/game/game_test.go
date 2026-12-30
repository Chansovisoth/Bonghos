package game

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestBedrockLANPortsAndCustomIPv6(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "server.properties")
	p, _ := Lookup(Bedrock)
	if err := os.WriteFile(cfg, []byte("transport=raknet\nserver-port=20000\nserver-portv6=20001\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ports, err := p.Endpoints(dir)
	if err != nil || len(ports) != 4 || ports[2].Port != 19132 || ports[3].Port != 19133 {
		t.Fatalf("LAN ports: %+v %v", ports, err)
	}
	if err := os.WriteFile(cfg, []byte("transport=raknet\nserver-port=20000\nserver-portv6=20001\nenable-lan-visibility=false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ports, err = p.Endpoints(dir)
	if err != nil || len(ports) != 2 || ports[1].Address != "::" || ports[1].Port != 20001 {
		t.Fatalf("custom ports: %+v %v", ports, err)
	}
}

func TestHytaleLaunchUsesItsOwnAssetsAndUDPBind(t *testing.T) {
	dir := t.TempDir()
	java := hostJavaFixture(t)
	for name, contents := range map[string]string{
		"HytaleServer.jar": "fixture", "Assets.zip": "fixture",
		"hytale-network.properties": "port=25591\nbind-address=127.0.0.1\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	p, _ := Lookup(Hytale)
	launch, err := p.Launch(dir, "", java, "256M", "1G")
	if err != nil {
		t.Fatal(err)
	}
	args := launch.Args
	if len(args) != 9 || args[0] != java || args[len(args)-2] != "--bind" || args[len(args)-1] != "127.0.0.1:25591" {
		t.Fatalf("Hytale launch: %#v", args)
	}
	endpoints, err := p.Endpoints(dir)
	if err != nil || len(endpoints) != 1 || endpoints[0].Protocol != "udp" || endpoints[0].Port != 25591 {
		t.Fatalf("Hytale endpoints: %#v %v", endpoints, err)
	}
}

func TestNetherNetDeclaresSeparateTCPAndUDPRange(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "server.properties")
	p, _ := Lookup(Bedrock)
	if err := os.WriteFile(cfg, []byte("transport=nethernet\nserver-ip=127.0.0.1\nserver-port=23001\nserver-portv6=23002\nserver-udp-ports=[2001:db8::1]:33001-33003:24001-24003\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ports, err := p.Endpoints(dir)
	if err != nil || len(ports) != 3 ||
		ports[0] != (Endpoint{Protocol: "tcp", Address: "127.0.0.1", Port: 23001}) ||
		ports[1] != (Endpoint{Protocol: "udp", Address: "127.0.0.1", Port: 24001, EndPort: 24003}) ||
		ports[2] != (Endpoint{Protocol: "udp", Address: "0.0.0.0", Port: 7551}) {
		t.Fatalf("NetherNet endpoints: %+v %v", ports, err)
	}
	if _, _, err := netherNetPorts("24001-24003:30001-30005"); err == nil {
		t.Fatal("accepted unmatched public and local UDP ranges")
	}
}

func TestHytaleLaunchKeepsOfficialAndExistingStateLayouts(t *testing.T) {
	dir := t.TempDir()
	server := filepath.Join(dir, "Server")
	if err := os.Mkdir(server, 0o700); err != nil {
		t.Fatal(err)
	}
	java := hostJavaFixture(t)
	for name, content := range map[string]string{
		filepath.Join(server, "HytaleServer.jar"): "fixture",
		filepath.Join(server, "config.json"):      "{}",
		filepath.Join(dir, "Assets.zip"):          "fixture",
	} {
		if err := os.WriteFile(name, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	p, _ := Lookup(Hytale)
	launch, err := p.Launch(dir, "", java, "", "")
	if err != nil || launch.Dir != server || launch.Args[2] != filepath.Join(server, "HytaleServer.jar") {
		t.Fatalf("official layout launch: %+v, %v", launch, err)
	}
	if path := p.ConfigurationPath(dir); path != "Server/config.json" {
		t.Fatalf("official configuration path: %q", path)
	}
	if err := p.Prepare(dir); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(server, "mods")); err != nil || !info.IsDir() {
		t.Fatalf("mods folder missing from the active runtime directory: %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "universe"), 0o700); err != nil {
		t.Fatal(err)
	}
	launch, err = p.Launch(dir, "", java, "", "")
	if err != nil || launch.Dir != dir {
		t.Fatalf("upgrade should keep flat state: %+v, %v", launch, err)
	}
	if path := p.ConfigurationPath(dir); path != "config.json" {
		t.Fatalf("legacy configuration path: %q", path)
	}
}

func TestHytaleDiscoveryCommandRedaction(t *testing.T) {
	hytale, _ := Lookup(Hytale)
	java, _ := Lookup(VanillaJava)
	line := "[CommandManager] Console: /Discovery  link\tabc-xyz.123=="
	want := "[CommandManager] Console: /Discovery  link\t[redacted]"
	if got := hytale.RedactConsoleLine(line); got != want || hytale.RedactConsoleLine(got) != want {
		t.Fatalf("unexpected redaction %q", got)
	}
	if java.RedactConsoleLine(line) != line || hytale.RedactConsoleLine("discovery unlink") != "discovery unlink" {
		t.Fatal("unrelated console output changed")
	}
}

func TestHytaleAuthorizationLinesAreOperatorOnly(t *testing.T) {
	hytale, _ := Lookup(Hytale)
	java, _ := Lookup(VanillaJava)
	for _, line := range []string{
		"[Hytale] Enter code: TEST-FIXTURE",
		"[Hytale] Or visit: https://accounts.hytale.com/device?user_code=TEST-FIXTURE",
		"[Hytale] Or visit: https://oauth.accounts.hytale.com/oauth2/device/verify?user_code=TEST-FIXTURE",
	} {
		if !hytale.OperatorConsoleLine(line) || java.OperatorConsoleLine(line) {
			t.Fatalf("incorrect authorization classification: %q", line)
		}
	}
	if hytale.OperatorConsoleLine("Hytale Server Booted!") {
		t.Fatal("ordinary game output was restricted")
	}
}

func TestHytaleLaunchAOTCacheAndEarlyPlugins(t *testing.T) {
	dir := t.TempDir()
	java := hostJavaFixture(t)
	for _, name := range []string{"HytaleServer.jar", "Assets.zip", "HytaleServer.aot"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("fixture"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	p, _ := Lookup(Hytale)
	launch, err := p.Launch(dir, "", java, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(launch.Args, "-XX:AOTCache="+filepath.Join(dir, "HytaleServer.aot")) {
		t.Fatalf("AOT cache flag missing: %#v", launch.Args)
	}
	if slices.Contains(launch.Args, "--accept-early-plugins") {
		t.Fatalf("early plugins accepted without any present: %#v", launch.Args)
	}
	if err := os.MkdirAll(filepath.Join(dir, "earlyplugins"), 0o700); err != nil {
		t.Fatal(err)
	}
	launch, err = p.Launch(dir, "", java, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(launch.Args, "--accept-early-plugins") {
		t.Fatalf("early plugins accepted for empty folder: %#v", launch.Args)
	}
	if err := os.WriteFile(filepath.Join(dir, "earlyplugins", "early.jar"), []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	launch, err = p.Launch(dir, "", java, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(launch.Args, "--accept-early-plugins") {
		t.Fatalf("early plugins not accepted: %#v", launch.Args)
	}
}

func TestHytaleRequiredJavaFromJar(t *testing.T) {
	writeJar := func(classMajor uint16) string {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, err := zw.Create("com/example/Main.class")
		if err != nil {
			t.Fatal(err)
		}
		header := []byte{0xCA, 0xFE, 0xBA, 0xBE, 0, 0, 0, 0}
		binary.BigEndian.PutUint16(header[6:8], classMajor)
		if _, err := w.Write(header); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "HytaleServer.jar")
		if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	if got := hytaleRequiredJava(writeJar(69)); got != 25 {
		t.Fatalf("Java 25 jar requires %d", got)
	}
	if got := hytaleRequiredJava(writeJar(71)); got != 27 {
		t.Fatalf("Java 27 jar requires %d", got)
	}
	if got := hytaleRequiredJava(filepath.Join(t.TempDir(), "missing.jar")); got != 25 {
		t.Fatalf("missing jar floor = %d", got)
	}
}

package game

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTerrariaNativeLaunch(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("official binary requires amd64")
	}
	dir := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Mkdir(filepath.Join(dir, "Linux"), 0750))
	must(os.WriteFile(filepath.Join(dir, "Linux/TerrariaServer.bin.x86_64"), nil, 0600))
	must(os.WriteFile(filepath.Join(dir, "Linux/changelog.txt"), []byte("Version 1.4.6.2 Changes\r\n"), 0600))
	must(os.WriteFile(filepath.Join(dir, "My world.wld"), []byte("test"), 0600))
	profile, _ := Lookup(Terraria)
	must(profile.Prepare(dir))
	if TerrariaVersion(dir) != "1.4.6.2" {
		t.Fatal("missing Linux release")
	}
	props, err := ReadSettings(dir, profile)
	must(err)
	if props["world"] != "My world.wld" || props["autocreate"] != "" {
		t.Fatalf("import ignored existing world %v", props)
	}
	must(WriteTerrariaSettings(dir, map[string]string{"ip": "127.0.0.1", "port": "4567", "password": "secret", "language": "ko-KR"}))
	launch, err := profile.Launch(dir, "", "", "", "")
	must(err)
	if len(launch.Endpoints) != 1 || launch.Endpoints[0] != (Endpoint{Protocol: "tcp", Address: "127.0.0.1", Port: 4567}) {
		t.Fatalf("endpoints %+v", launch.Endpoints)
	}
	args := strings.Join(launch.Args, " ")
	if !strings.Contains(args, "-ip 127.0.0.1") || !strings.Contains(args, "-port 4567") || strings.Contains(args, "secret") || !strings.Contains(launch.TerrariaConfig, "upnp=0\n") || !strings.Contains(launch.TerrariaConfig, "language=ko-KR\n") || !strings.Contains(launch.TerrariaConfig, "priority=1\n") {
		t.Fatalf("bad args %s", args)
	}
	before, err := os.ReadFile(filepath.Join(dir, "serverconfig.txt"))
	must(err)
	must(os.Symlink(t.TempDir(), filepath.Join(dir, "Outside")))
	for key, bad := range map[string][]string{
		"world": {"../a.wld", "Outside/hidden.wld", "/tmp/a.wld", "a.txt", "missing.wld"},
		"ip":    {"host", "::1"}, "port": {"65536", "0", "bad"}, "difficulty": {"4"}, "maxplayers": {"256"}, "worldname": {"../test"}, "motd": {"x\nworld=/tmp/a.wld"}, "banlist": {"custom"}, "journeypermission_godmode": {"3"},
	} {
		for _, value := range bad {
			if WriteTerrariaSettings(dir, map[string]string{key: value}) == nil {
				t.Errorf("accepted %s=%q", key, value)
			}
		}
	}
	after, err := os.ReadFile(filepath.Join(dir, "serverconfig.txt"))
	must(err)
	if string(after) != string(before) {
		t.Fatal("invalid change mutated configuration")
	}
}

func TestTerrariaLogEvents(t *testing.T) {
	p, _ := Lookup(Terraria)
	if !p.Ready(": Server started") || p.Ready("Listening on port 7777") || p.Ready("<Bob> Server started") {
		t.Fatal("incorrect readiness")
	}
	if !p.SupportsNotification("player_joined") || !p.SupportsNotification("player_left") {
		t.Fatal("missing player events")
	}
	for line, want := range map[string]string{"Mira has joined.": "Mira", ": One Two has left.": "One Two", "127.0.0.1:30103 is connecting...": "", "127.0.0.1:30103 lost connection...": "", "<Mira> Ben has joined.": "", "[Server] Ash has left.": "", " has joined.": ""} {
		got, joined := TerrariaPlayerEvent(line)
		if got != want || got != "" && joined != strings.HasSuffix(line, "joined.") {
			t.Errorf("%q = %q, %v", line, got, joined)
		}
	}
	if strings.Contains(p.RedactConsoleLine(": Password: secret"), "secret") {
		t.Fatal("password leak")
	}
}

func TestComposeTerrariaSeedEvil(t *testing.T) {
	if got := ComposeTerrariaSeed("2", "1", "2", 0, "abc"); got != "2.2.2.0.abc" {
		t.Fatalf("composed seed = %q", got)
	}
	if got := ComposeTerrariaSeed("3", "3", "1", 0, ""); TerrariaSeedEvil(got) != "1" || got[:6] != "3.4.1." {
		t.Fatalf("journey corruption seed = %q", got)
	}
	if got := ComposeTerrariaSeed("1", "0", "0", 0, "plain"); got != "plain" {
		t.Fatalf("random evil changed seed: %q", got)
	}
	// Special seeds fold into the bitmask alongside the evil choice,
	// including Skyblock (256), which has no seed_* config key.
	if got := ComposeTerrariaSeed("1", "0", "2", 256|8, "abc"); got != "1.1.2.264.abc" {
		t.Fatalf("special seed bitmask = %q", got)
	}
	if got := ComposeTerrariaSeed("1", "0", "0", 256, "abc"); got != "1.1.0.256.abc" || TerrariaSeedSpecial(got) != 256 {
		t.Fatalf("skyblock random evil seed = %q", got)
	}
	// A pasted formatted seed keeps its size/difficulty; explicit evil and
	// special choices adjust only their own parts.
	if got := ComposeTerrariaSeed("1", "0", "1", 128, "3.4.0.0.xyz"); got != "3.4.1.128.xyz" {
		t.Fatalf("pasted seed adjusted = %q", got)
	}
	if got := ComposeTerrariaSeed("1", "0", "0", 0, "3.4.2.128.xyz"); got != "xyz" {
		t.Fatalf("cleared seed = %q", got)
	}
}

func TestWriteTerrariaSettingsFoldsSpecialSeeds(t *testing.T) {
	dir := t.TempDir()
	// Legacy config: seed_* key plus a composed evil seed. Toggling a
	// special seed must migrate both into the bitmask and drop seed_* keys
	// so they cannot override the evil choice.
	config := "world=Worlds/world.wld\nworldname=Terraria\nautocreate=2\ndifficulty=1\nseed=2.2.2.0.abc\nseed_celebration=1\nport=7777\nmaxplayers=8\n"
	if err := os.WriteFile(filepath.Join(dir, "serverconfig.txt"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteTerrariaSettings(dir, map[string]string{"seed_skyblock": "1"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "serverconfig.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "seed=2.2.2.264.abc\n") || strings.Contains(string(data), "seed_") {
		t.Fatalf("special seeds not folded:\n%s", data)
	}
	// Unchecking everything with random evil returns the plain identifier.
	if err := WriteTerrariaSettings(dir, map[string]string{
		"worldevil": "0", "seed_celebration": "0", "seed_skyblock": "0",
	}); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(filepath.Join(dir, "serverconfig.txt"))
	if !strings.Contains(string(data), "seed=abc\n") {
		t.Fatalf("cleared special seeds:\n%s", data)
	}
	// Language and priority validate against the shipped example values.
	if err := WriteTerrariaSettings(dir, map[string]string{"language": "ja-JP", "priority": "1"}); err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"language": "xx-XX", "priority": "6"} {
		if err := WriteTerrariaSettings(dir, map[string]string{key: value}); err == nil {
			t.Errorf("accepted %s=%q", key, value)
		}
	}
}

func TestWriteTerrariaSettingsLocksCreationOptions(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "Worlds"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Worlds", "world.wld"), []byte("world"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteTerrariaSettings(dir, map[string]string{"difficulty": "2"}); err == nil {
		t.Fatal("difficulty change accepted for existing world")
	}
	if err := WriteTerrariaSettings(dir, map[string]string{"motd": "hello"}); err != nil {
		t.Fatalf("motd change rejected: %v", err)
	}
	// Special seeds are creation settings too: changing one after the
	// world exists must be refused, an unchanged resubmit stays allowed.
	if err := WriteTerrariaSettings(dir, map[string]string{"seed_zenith": "1"}); err == nil {
		t.Fatal("special seed change accepted for existing world")
	}
	if err := WriteTerrariaSettings(dir, map[string]string{"seed_zenith": "0"}); err != nil {
		t.Fatalf("unchanged special seed resubmit rejected: %v", err)
	}
}

func TestWriteTerrariaJourneyPermissionsNeedJourneyMode(t *testing.T) {
	dir := t.TempDir()
	// Classic (default difficulty 0): Journey permission changes are rejected.
	if err := WriteTerrariaSettings(dir, map[string]string{"journeypermission_godmode": "1"}); err == nil {
		t.Fatal("journey permission accepted for Classic world")
	}
	// Switching to Journey in the same submission allows them.
	if err := WriteTerrariaSettings(dir, map[string]string{"difficulty": "3", "journeypermission_godmode": "1"}); err != nil {
		t.Fatalf("journey permission rejected for Journey world: %v", err)
	}
	// Unchanged resubmit and clearing stay allowed after leaving Journey mode
	// is impossible once a world exists, but before creation it must not trap
	// the user: equal values pass, changed values are rejected.
	if err := WriteTerrariaSettings(dir, map[string]string{"difficulty": "0", "journeypermission_godmode": "1"}); err != nil {
		t.Fatalf("unchanged journey permission resubmit rejected: %v", err)
	}
	if err := WriteTerrariaSettings(dir, map[string]string{"journeypermission_godmode": "0"}); err == nil {
		t.Fatal("journey permission change accepted after leaving Journey mode")
	}
	if err := WriteTerrariaSettings(dir, map[string]string{"journeypermission_godmode": ""}); err != nil {
		t.Fatalf("clearing journey permission rejected: %v", err)
	}
}

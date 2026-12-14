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
	must(WriteTerrariaSettings(dir, map[string]string{"ip": "127.0.0.1", "port": "4567", "difficulty": "3", "journeypermission_godmode": "1", "password": "secret"}))
	launch, err := profile.Launch(dir, "", "", "", "")
	must(err)
	if len(launch.Endpoints) != 1 || launch.Endpoints[0] != (Endpoint{Protocol: "tcp", Address: "127.0.0.1", Port: 4567}) {
		t.Fatalf("endpoints %+v", launch.Endpoints)
	}
	args := strings.Join(launch.Args, " ")
	if !strings.Contains(args, "-ip 127.0.0.1") || !strings.Contains(args, "-port 4567") || strings.Contains(args, "secret") || !strings.Contains(launch.TerrariaConfig, "upnp=0\n") {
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

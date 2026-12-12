package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testHytaleID = "abcdef01-2345-6789-abcd-abcdef012345"

func TestHytalePlayerCommands(t *testing.T) {
	for action, want := range map[string]string{
		"kick":             "kick " + testHytaleID,
		"ban":              "ban " + testHytaleID + " Rule violation",
		"pardon":           "unban " + testHytaleID,
		"op":               "op add " + testHytaleID,
		"deop":             "op remove " + testHytaleID,
		"whitelist_add":    "whitelist add " + testHytaleID,
		"whitelist_remove": "whitelist remove " + testHytaleID,
	} {
		got, err := HytalePlayerCommand(action, testHytaleID, "Rule violation")
		if err != nil || got != want {
			t.Fatalf("%s = %q, %v", action, got, err)
		}
	}
	for _, test := range [][3]string{{"ban", "T\nstop", ""}, {"op", "--all", ""}, {"ban", "Example", "text\nstop"}, {"ban_ip", "Example", ""}, {"send_message", "Example", "hello"}} {
		if _, err := HytalePlayerCommand(test[0], test[1], test[2]); err == nil {
			t.Errorf("accepted %v", test)
		}
	}
}

func TestHytaleAccessProtectsExistingStorage(t *testing.T) {
	root := t.TempDir()
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("config.json", `{"BanStorage":{"Type":"Disk","Path":"bans.json"}}`)
	write("bans.json", `{"Version":1,"Bans":[{"Target":"`+testHytaleID+`","ExpiresOn":"2020-01-01T00:00:00Z","Reason":"expired"}]}`)
	flags, err := HytaleAccessList(root)
	if err != nil || flags[testHytaleID].Banned {
		t.Fatalf("expired: %v %v", flags, err)
	}
	for _, action := range []string{"ban", "ban", "pardon"} {
		if err := SaveHytaleAccess(root, action, testHytaleID, "test"); err != nil {
			t.Fatal(err)
		}
		flags, err = HytaleAccessList(root)
		if err != nil || flags[testHytaleID].Banned != (action == "ban") {
			t.Fatal(action, flags, err)
		}
	}
	data, _ := os.ReadFile(filepath.Join(root, "bans.json"))
	if !strings.Contains(string(data), "expired") || strings.Contains(string(data), "test") {
		t.Fatalf("unexpected bans %s", data)
	}
	write("config.json", `{"BanStorage":{"Type":"Plugin"}}`)
	if SaveHytaleAccess(root, "ban", testHytaleID, "") == nil {
		t.Fatal("accepted custom ban storage")
	}
	for _, bad := range []string{"null", "{", `{"users":[]}`, `{"users":{"` + testHytaleID + `":{"groups":"invalid"}}}`} {
		write("permissions.json", bad)
		if SaveHytaleAccess(root, "op", testHytaleID, "") == nil {
			t.Fatalf("accepted %s", bad)
		}
		data, _ := os.ReadFile(filepath.Join(root, "permissions.json"))
		if string(data) != bad {
			t.Fatal("changed invalid file")
		}
	}
}

func TestHytaleHistoryDoesNotCrossRuns(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "logs")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	join := "[2026/12/10 20:30:48   INFO] [World|default] Player 'Example' joined world 'default' at location ( 6.0 1.0 3.0) (" + testHytaleID + ")"
	leave := "[2026/12/10 20:34:48   INFO] [Universe|P] Removing player 'Example' (" + testHytaleID + ")"
	for file, line := range map[string]string{"a_server.log": join, "b_server.log": leave, "c_server.log": "[Chat] " + join, "d_server.log.bak": join + "\n" + leave} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(line), 0600); err != nil {
			t.Fatal(err)
		}
	}
	h := ReadHytaleHistory(root)[testHytaleID]
	if h.Name != "Example" || h.Seconds != 0 || !h.Left.IsZero() {
		t.Fatalf("incorrect join %#v", h)
	}
}

func TestHytaleSavedPlayers(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "universe", "players")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{testHytaleID + ".json", testHytaleID + ".json.bak", "something.json"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if ids := HytaleSavedPlayers(root); len(ids) != 1 || ids[0] != testHytaleID {
		t.Fatal(ids)
	}
}

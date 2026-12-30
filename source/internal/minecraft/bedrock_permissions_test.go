package minecraft

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBedrockPermissionsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "permissions.json"),
		[]byte(`[{"permission":"member","xuid":"111","extra":"keep"}]`), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := SaveBedrockPermission(dir, "222", "operator"); err != nil {
		t.Fatal(err)
	}
	if err := SaveBedrockPermission(dir, "111", "visitor"); err != nil {
		t.Fatal(err)
	}
	perms := ReadBedrockPermissions(dir)
	if len(perms) != 2 {
		t.Fatalf("permissions = %+v", perms)
	}
	byXUID := map[string]string{}
	for _, p := range perms {
		byXUID[p.XUID] = p.Permission
	}
	if byXUID["111"] != "visitor" || byXUID["222"] != "operator" {
		t.Fatalf("permissions = %+v", perms)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "permissions.json"))
	if !strings.Contains(string(data), `"extra":"keep"`) && !strings.Contains(string(data), `"extra": "keep"`) {
		t.Errorf("unrelated permission fields dropped: %s", data)
	}
	// 222 is the last operator: removal needs lockout confirmation.
	if err := SaveBedrockPermission(dir, "222", ""); err == nil {
		t.Error("last operator removal without confirmation accepted")
	}
	if err := SaveBedrockPermissionConfirmed(dir, "222", "", true); err != nil {
		t.Fatal(err)
	}
	if perms = ReadBedrockPermissions(dir); len(perms) != 1 || perms[0].XUID != "111" {
		t.Fatalf("after remove: %+v", perms)
	}
	for _, bad := range [][2]string{{"", "operator"}, {"abc", "operator"}, {"333", "admin"}, {"33 3", "member"}} {
		if err := SaveBedrockPermission(dir, bad[0], bad[1]); err == nil {
			t.Errorf("invalid permission %q/%q accepted", bad[0], bad[1])
		}
	}
	// Malformed file is refused, never replaced.
	if err := os.WriteFile(filepath.Join(dir, "permissions.json"), []byte("nope"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := SaveBedrockPermission(dir, "444", "member"); err == nil {
		t.Error("malformed permissions.json replaced")
	}
}

func TestBedrockAllowlistEntriesAndIgnoresLimit(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte("allow-list=true\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := SaveBedrockAllowlist(dir, "whitelist_add", "Steve Jobs"); err != nil {
		t.Fatal(err)
	}
	if err := SetBedrockAllowlistIgnoresLimit(dir, "Steve Jobs", true); err != nil {
		t.Fatal(err)
	}
	state := ReadBedrockAllowlist(dir)
	if len(state.Entries) != 1 || state.Entries[0].Name != "Steve Jobs" || !state.Entries[0].IgnoresPlayerLimit {
		t.Fatalf("allowlist state = %+v", state)
	}
	if err := SetBedrockAllowlistIgnoresLimit(dir, "Nobody", true); err == nil {
		t.Error("ignores-limit for absent player accepted")
	}
	cmd, err := BedrockAllowlistIgnoresCommand("Steve Jobs", true)
	if err != nil || cmd != `allowlist add "Steve Jobs" true` {
		t.Errorf("command = %q, %v", cmd, err)
	}
}

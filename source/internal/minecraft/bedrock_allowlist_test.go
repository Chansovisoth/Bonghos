package minecraft

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBedrockAllowlistCommand(t *testing.T) {
	cmd, err := BedrockAllowlistCommand("whitelist_add", "Alex Smith")
	if err != nil || cmd != `allowlist add "Alex Smith"` {
		t.Fatalf("add: %q %v", cmd, err)
	}
	cmd, err = BedrockAllowlistCommand("whitelist_remove", "Alex Smith")
	if err != nil || cmd != `allowlist remove "Alex Smith"` {
		t.Fatalf("remove: %q %v", cmd, err)
	}
	for _, bad := range []string{"", `a"b`, "a/b", "a\nb", "/op x", strings.Repeat("a", 65)} {
		if _, err := BedrockAllowlistCommand("whitelist_add", bad); err == nil {
			t.Errorf("accepted bad gamertag %q", bad)
		}
	}
	if _, err := BedrockAllowlistCommand("op", "Alex"); err == nil {
		t.Error("accepted non-allowlist action")
	}
}

func TestBedrockAllowlistOfflineSaveAndState(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte("allow-list=true\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	state := ReadBedrockAllowlist(dir)
	if !state.Enabled || state.Count != 0 || !state.EmptyWarning {
		t.Fatalf("empty imported allowlist must warn: %+v", state)
	}
	if err := SaveBedrockAllowlist(dir, "whitelist_add", "Alex Smith"); err != nil {
		t.Fatal(err)
	}
	if err := SaveBedrockAllowlist(dir, "whitelist_add", "alex smith"); err != nil {
		t.Fatal(err)
	}
	state = ReadBedrockAllowlist(dir)
	if state.Count != 1 || state.EmptyWarning || len(state.Names) != 1 {
		t.Fatalf("after add: %+v", state)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "allowlist.json"))
	if !strings.Contains(string(data), `"name": "Alex Smith"`) || !strings.Contains(string(data), `"ignoresPlayerLimit": false`) {
		t.Fatalf("allowlist.json: %s", data)
	}
	// Last entry of an enabled allowlist: removal needs confirmation.
	if err := SaveBedrockAllowlist(dir, "whitelist_remove", "ALEX SMITH"); err == nil {
		t.Error("last allowlist removal without confirmation accepted")
	}
	if err := SaveBedrockAllowlistConfirmed(dir, "whitelist_remove", "ALEX SMITH", true); err != nil {
		t.Fatal(err)
	}
	if state = ReadBedrockAllowlist(dir); state.Count != 0 || !state.EmptyWarning {
		t.Fatalf("after remove: %+v", state)
	}
	// Malformed file is refused, never silently replaced.
	if err := os.WriteFile(filepath.Join(dir, "allowlist.json"), []byte("{nope"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := SaveBedrockAllowlist(dir, "whitelist_add", "Alex"); err == nil {
		t.Error("malformed allowlist.json replaced")
	}
	// Disabled allowlist with no entries does not warn about lockout.
	if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte("allow-list=false\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "allowlist.json")); err != nil {
		t.Fatal(err)
	}
	if state = ReadBedrockAllowlist(dir); state.Enabled || state.EmptyWarning {
		t.Fatalf("disabled: %+v", state)
	}
}

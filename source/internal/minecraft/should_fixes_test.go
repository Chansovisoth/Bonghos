package minecraft

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEncodeJavaValueLiteralUnicodeEscape(t *testing.T) {
	for _, value := range []string{`\u41`, `\u1x`, `\u0041`, "a\x01b", " \u00e9"} {
		f := ParseProperties([]byte("motd=old\n"), EditionJava)
		if err := f.Set("motd", value); err != nil {
			t.Fatal(err)
		}
		got, _ := ParseProperties(f.Bytes(), EditionJava).Get("motd")
		if got != value {
			t.Errorf("round trip %q via %q = %q", value, f.Bytes(), got)
		}
	}
}

func TestWorldScopeIgnoresBukkitGeneratorKey(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"world", "custom_dim", "generator"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		"server.properties": "level-name=world\n",
		"bukkit.yml":        "worlds:\n  custom_dim:\n    generator: Void\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range WorldScope(root) {
		if name == "generator" {
			t.Fatalf("generator setting treated as world: %v", WorldScope(root))
		}
	}
}

func TestBedrockAllowlistDuplicateLockoutEdges(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte("allow-list=true\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "allowlist.json"),
		[]byte(`[{"name":" Alex "},{"name":"alex"}]`), 0o640); err != nil {
		t.Fatal(err)
	}
	if state := ReadBedrockAllowlist(dir); state.Count != 1 {
		t.Fatalf("duplicate/whitespace entries count=%d state=%+v", state.Count, state)
	}
	if err := SaveBedrockAllowlist(dir, "whitelist_remove", "Alex"); err == nil {
		t.Fatal("removing duplicate last player bypassed lockout guard")
	}
}

func TestBedrockPermissionDuplicateOperatorLockout(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.properties"),
		[]byte("default-player-permission-level=member\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "permissions.json"),
		[]byte(`[{"xuid":"123","permission":"operator"},{"xuid":" 123 ","permission":"operator"}]`), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := SaveBedrockPermission(dir, "123", "member"); err == nil {
		t.Fatal("demoting duplicate sole operator bypassed lockout guard")
	}
}

func TestBedrockAllowlistDialectAndDeleteProperty(t *testing.T) {
	dir := t.TempDir()
	// Java-style colon separator is not Bedrock syntax.
	if err := os.WriteFile(filepath.Join(dir, "server.properties"),
		[]byte("allow-list: true\ntransport=nethernet\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if state := ReadBedrockAllowlist(dir); state.Enabled {
		t.Fatalf("java dialect leaked into bedrock allowlist: %+v", state)
	}
	if err := DeletePropertyEdition(dir, EditionBedrock, "transport"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if string(data) != "allow-list: true\n" {
		t.Fatalf("after delete: %q", data)
	}
}

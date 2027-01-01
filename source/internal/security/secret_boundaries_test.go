package security

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// B2: classification must see the same canonical path the file manager
// opens: surrounding whitespace, dot segments and parent traversal that
// stays inside the root all resolve to the secret file.
func TestIsSecretPathCanonicalSpellings(t *testing.T) {
	for _, path := range []string{
		" server.properties", "server.properties ", "./server.properties",
		"world/../server.properties", "/server.properties", "config/../.env",
		"logs/bonghos-console.log", "Server/logs/bonghos-console.log",
	} {
		if !IsSecretPath(path) {
			t.Errorf("%q should classify secret-bearing", path)
		}
	}
	for _, path := range []string{"world/level.dat", "notes.txt", "logs/latest.log"} {
		if IsSecretPath(path) {
			t.Errorf("%q should not classify secret-bearing", path)
		}
	}
}

// B2: an in-root symlink alias resolves to its target for classification,
// including a not-yet-existing child of a symlinked secret directory.
func TestResolvedSecretPathSymlinkAlias(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "server.properties"), []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("server.properties", filepath.Join(root, "notes.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink("config", filepath.Join(root, "cfg-link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for _, path := range []string{"notes.txt", "cfg-link/plugin.yml", "cfg-link/planted"} {
		if !ResolvedSecretPath(root, path) {
			t.Errorf("ResolvedSecretPath(%q) = false, want true", path)
		}
	}
	if ResolvedSecretPath(root, "world/level.dat") {
		t.Error("plain world path classified secret")
	}
}

// B9: redaction vocabulary must match IsSecretKey, including license-key,
// client-key and a bare key, without touching public-key or toggles.
func TestRedactTextSecretKeyVocabulary(t *testing.T) {
	for _, line := range []string{
		"license-key=fixture-license-value",
		"client-key: fixture-client-value",
		"key=fixture-bare-value",
		`"license_key": "fixture-json-value"`,
		"encryption-key=fixture-enc-value",
		"signingKey=fixture-signing-value",
	} {
		out := RedactText(line)
		if strings.Contains(out, "fixture-") {
			t.Errorf("redaction leaked in %q -> %q", line, out)
		}
	}
	for _, line := range []string{
		"author=someone", "public-key=abc123", "secret_configured=true",
		"monkey=banana", "keyboard=us", "token-expiry=3600",
	} {
		if out := RedactText(line); out != line {
			t.Errorf("redaction touched non-secret %q -> %q", line, out)
		}
	}
}

// Codex round: the guard must authorize the exact path the manager
// opens. A symlink under a directory whose name ends in a space
// resolves to the secret during the read; trimming the component in
// the guard would check a different, innocuous path.
func TestResolvedSecretPathSpacedDirectorySymlink(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "x "), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "server.properties"), []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "server.properties"),
		filepath.Join(root, "x ", "notes.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if !ResolvedSecretPath(root, "x /notes.txt") {
		t.Error("spaced-directory symlink alias not classified secret")
	}
	for _, path := range []string{
		".bonghos-upload-abc123", "world/.bonghos-copy-abc123",
		".bonghos-props-123", "auth.enc", "Server/auth.key",
		".hytale-downloader-credentials.json", "hytale_discoverymodule",
		"discoverymodule.json.bak",
	} {
		if !IsSecretPath(path) {
			t.Errorf("%q should classify secret-bearing", path)
		}
	}
}

func TestRedactTextEscapedAndBlockScalar(t *testing.T) {
	for _, line := range []string{
		`"api-key": "fixture\"tail-secret"`,
		"api/key=fixture-slash-secret",
		"api key: fixture-space-secret",
		"api-key: |\n  fixture-block-secret\n  second-line\nother: visible",
		"api-key: >-\n  fixture-folded-secret\nnext: visible",
	} {
		out := RedactText(line)
		if strings.Contains(out, "fixture-") || strings.Contains(out, "tail-secret") ||
			strings.Contains(out, "second-line") {
			t.Errorf("redaction leaked in %q -> %q", line, out)
		}
		if strings.Contains(line, "visible") && !strings.Contains(out, "visible") {
			t.Errorf("redaction swallowed following key in %q -> %q", line, out)
		}
	}
}

func TestSecretPathProtectedAncestorsSurviveCleaning(t *testing.T) {
	for _, path := range []string{
		`config/..\notes.txt`, ".bonghos-copy-abc/config/plugin.yml",
		"mods/Hytale_DiscoveryModule/anything.txt",
		"Server/.bonghos-upload-abc/nested.txt",
	} {
		if !IsSecretPath(path) {
			t.Errorf("%q should classify secret-bearing", path)
		}
	}
	for _, line := range []string{
		"api-key: | # comment\n  fixture-comment-secret\nother: visible",
		"api-key: |2-\n  fixture-indicator-secret\nother: visible",
		"api-key: >+2\n  fixture-order-secret\nother: visible",
	} {
		out := RedactText(line)
		if strings.Contains(out, "fixture-") || !strings.Contains(out, "visible") {
			t.Errorf("block scalar redaction failed in %q -> %q", line, out)
		}
	}
}

func TestRedactTextProsePrefixAndSequenceBlock(t *testing.T) {
	if out := RedactText("has password=fixture-prose-secret, retrying"); strings.Contains(out, "fixture-") {
		t.Errorf("prose-prefixed password leaked: %q", out)
	}
	in := "- api-key: |\n    fixture-seq-secret\n  other: visible\n- name: next"
	out := RedactText(in)
	if strings.Contains(out, "fixture-") || !strings.Contains(out, "other: visible") ||
		!strings.Contains(out, "- name: next") {
		t.Errorf("sequence block redaction wrong: %q", out)
	}
}

func TestRedactTextHeaderBlockAndCRLF(t *testing.T) {
	for _, in := range []string{
		"x-api-key: |\n  fixture-header-block\nother: visible",
		"api-key: |\r\n  fixture-crlf-one\r\n\r\n  fixture-crlf-two\r\nother: visible",
	} {
		out := RedactText(in)
		if strings.Contains(out, "fixture-") || !strings.Contains(out, "visible") {
			t.Errorf("block redaction leaked in %q -> %q", in, out)
		}
	}
}

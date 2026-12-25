package app

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
)

// The Files image viewer requests /files/preview; that route must exist and
// serve images inline for every game, not just Minecraft server icons.
func TestFilePreviewServesImageInline(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	c := env.newClient()
	c.mustLogin("owner", "correct horse battery", secret)
	inst := createScopedFixture(t, env.app, "terraria-world")
	if err := env.app.Instances.SetActive(inst.ID); err != nil {
		t.Fatal(err)
	}
	png := []byte("\x89PNG\r\n\x1a\nfake-png-body")
	dir := inst.AbsoluteDir(env.app.Home)
	if err := os.WriteFile(filepath.Join(dir, "screenshot.png"), png, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{
		"/api/files/preview?path=screenshot.png",
		fmt.Sprintf("/api/servers/%d/files/preview?path=screenshot.png", inst.ID),
	} {
		status, body := c.do(http.MethodGet, url, nil, nil)
		if status != http.StatusOK || body != string(png) {
			t.Fatalf("%s: %d %q", url, status, body)
		}
	}
	// Every viewable media format serves inline with its declared type:
	// images, browser-playable audio, and browser-playable video.
	media := map[string]string{
		"photo.jpg": "image/jpeg", "photo.jpeg": "image/jpeg",
		"icon.ico": "image/x-icon", "art.webp": "image/webp",
		"anim.gif": "image/gif", "logo.svg": "image/svg+xml",
		"song.mp3": "audio/mpeg", "song.ogg": "audio/ogg",
		"song.wav": "audio/wav", "song.flac": "audio/flac",
		"song.m4a": "audio/mp4", "song.aac": "audio/aac",
		"voice.opus": "audio/opus",
		"clip.mp4":   "video/mp4", "clip.mov": "video/quicktime",
		"clip.webm": "video/webm", "clip.m4v": "video/mp4",
		"clip.ogv": "video/ogg",
	}
	for name, wantType := range media {
		body := []byte("media-" + name)
		if name == "logo.svg" {
			body = []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
		}
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
			t.Fatal(err)
		}
		resp, err := c.http.Get(env.server.URL + "/api/files/preview?path=" + name)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || string(raw) != string(body) {
			t.Fatalf("%s: %d %q", name, resp.StatusCode, raw)
		}
		if got := resp.Header.Get("Content-Type"); got != wantType {
			t.Fatalf("%s content type: %q, want %q", name, got, wantType)
		}
		if name == "logo.svg" {
			// SVG must be inert when navigated to directly: sandboxed CSP,
			// no script source, nosniff keeps the declared type.
			csp := resp.Header.Get("Content-Security-Policy")
			if !strings.Contains(csp, "sandbox") || !strings.Contains(csp, "default-src 'none'") {
				t.Fatalf("svg CSP: %q", csp)
			}
			if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
				t.Fatalf("svg nosniff: %q", got)
			}
		}
	}
	// Formats browsers cannot reliably play stay download-only.
	if err := os.WriteFile(filepath.Join(dir, "clip.mkv"), []byte("mkv"), 0o600); err != nil {
		t.Fatal(err)
	}
	if status, _ := c.do(http.MethodGet, "/api/files/preview?path=clip.mkv", nil, nil); status != http.StatusBadRequest {
		t.Fatalf("mkv preview: %d", status)
	}
	// Non-media files are not previewable inline.
	if status, _ := c.do(http.MethodGet, "/api/files/preview?path=same.txt", nil, nil); status != http.StatusBadRequest {
		t.Fatalf("text preview: %d", status)
	}
}

// Binary files (.dll and friends) open as a bounded hex dump with metadata,
// never as text; non-binary extensions are rejected.
func TestFileBinaryServesHexMetadata(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	c := env.newClient()
	c.mustLogin("owner", "correct horse battery", secret)
	inst := createScopedFixture(t, env.app, "terraria-world")
	if err := env.app.Instances.SetActive(inst.ID); err != nil {
		t.Fatal(err)
	}
	dir := inst.AbsoluteDir(env.app.Home)
	dll := append([]byte("MZ"), make([]byte, maxBinaryPreviewBytes+512)...)
	if err := os.WriteFile(filepath.Join(dir, "plugin.dll"), dll, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{
		"/api/files/binary?path=plugin.dll",
		fmt.Sprintf("/api/servers/%d/files/binary?path=plugin.dll", inst.ID),
	} {
		status, body := c.do(http.MethodGet, url, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("%s: %d %q", url, status, body)
		}
		for _, want := range []string{
			`"format":"Windows PE executable/library"`,
			fmt.Sprintf(`"size":%d`, len(dll)),
			fmt.Sprintf(`"shown":%d`, maxBinaryPreviewBytes),
			`"truncated":true`,
			`"data":"TVo`, // base64 prefix of "MZ"
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s: body missing %q", url, want)
			}
		}
	}
	// Format detection by magic bytes, not just extension.
	for name, head := range map[string][]byte{
		"lib.so":       {0x7f, 'E', 'L', 'F', 2},
		"mod.jar":      {'P', 'K', 0x03, 0x04},
		"Main.class":   {0xca, 0xfe, 0xba, 0xbe},
		"world.sqlite": []byte("SQLite format 3\x00"),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), head, 0o600); err != nil {
			t.Fatal(err)
		}
		status, body := c.do(http.MethodGet, "/api/files/binary?path="+name, nil, nil)
		if status != http.StatusOK || !strings.Contains(body, `"truncated":false`) {
			t.Fatalf("%s: %d %q", name, status, body)
		}
	}
	// Text and media files are not hex-viewable.
	for _, name := range []string{"same.txt", "screenshot.png", "song.mp3"} {
		if status, _ := c.do(http.MethodGet, "/api/files/binary?path="+name, nil, nil); status != http.StatusBadRequest {
			t.Fatalf("%s binary: %d", name, status)
		}
	}
	// Path escapes stay jailed.
	if status, _ := c.do(http.MethodGet, "/api/files/binary?path=../plugin.dll", nil, nil); status == http.StatusOK {
		t.Fatalf("escape binary: %d", status)
	}
}

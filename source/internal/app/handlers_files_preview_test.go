package app

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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
	// Non-images are not previewable inline.
	if status, _ := c.do(http.MethodGet, "/api/files/preview?path=same.txt", nil, nil); status != http.StatusBadRequest {
		t.Fatalf("text preview: %d", status)
	}
}

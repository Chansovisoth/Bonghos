package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSPAHandlerVersionsAssetsByContentHash(t *testing.T) {
	webFS := fstest.MapFS{
		"index.html":    {Data: []byte(`<script src="/theme-init.js"></script><link href="/style.css"><script src="/app.js"></script>`)},
		"theme-init.js": {Data: []byte("init")},
		"style.css":     {Data: []byte("css-v2")},
		"app.js":        {Data: []byte("js-v2")},
	}
	a := &App{WebFS: webFS}
	for _, path := range []string{"/", "/servers", "/index.html"} {
		rec := httptest.NewRecorder()
		a.spaHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		body := rec.Body.String()
		for _, asset := range []string{"theme-init.js", "style.css", "app.js"} {
			if !strings.Contains(body, `"/`+asset+`?v=`) {
				t.Fatalf("%s: %s not versioned in %q", path, asset, body)
			}
		}
		if rec.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: Cache-Control = %q", path, rec.Header().Get("Cache-Control"))
		}
	}
	// Versioned asset URL still serves the file.
	rec := httptest.NewRecorder()
	a.spaHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/style.css?v=whatever", nil))
	if rec.Body.String() != "css-v2" {
		t.Fatalf("versioned style.css body = %q", rec.Body.String())
	}
	// Hash changes with content, so a new binary busts CDN/browser caches.
	webFS["style.css"] = &fstest.MapFile{Data: []byte("css-v3")}
	if string(versionedIndex(webFS)) == string(versionedIndex(fstest.MapFS{
		"index.html": {Data: []byte(`<link href="/style.css">`)},
		"style.css":  {Data: []byte("css-v2")},
	})) {
		t.Fatal("index version did not change with asset content")
	}
}

func TestSPAHandlerUnknownAPIReturnsJSON404(t *testing.T) {
	a := &App{WebFS: fstest.MapFS{"index.html": {Data: []byte("<html>app</html>")}}}
	for _, path := range []string{"/api/nope", "/api/backups/storage/extra", "/api"} {
		rec := httptest.NewRecorder()
		a.spaHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Errorf("%s content type = %q", path, ct)
		}
		if strings.Contains(rec.Body.String(), "<html>") {
			t.Errorf("%s returned SPA HTML: %q", path, rec.Body.String())
		}
	}
}

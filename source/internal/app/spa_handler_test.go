package app

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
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
	sum := sha256.Sum256([]byte("css-v2"))
	rec := httptest.NewRecorder()
	a.spaHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/style.css?v="+hex.EncodeToString(sum[:6]), nil))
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

func TestSPAHandlerGzipAndImmutableVersionedAssets(t *testing.T) {
	big := strings.Repeat("body{color:red}", 200)
	a := &App{WebFS: fstest.MapFS{
		"index.html": {Data: []byte(`<link href="/style.css">`)},
		"style.css":  {Data: []byte(big)},
	}}
	sum := sha256.Sum256([]byte(big))
	req := httptest.NewRequest(http.MethodGet, "/style.css?v="+hex.EncodeToString(sum[:6]), nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	a.spaHandler().ServeHTTP(rec, req)
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("encoding = %q", rec.Header().Get("Content-Encoding"))
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("versioned cache = %q", cc)
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := io.ReadAll(zr)
	if string(plain) != big {
		t.Fatal("gzip body does not round-trip")
	}
	if rec.Body.Len() >= len(big) {
		t.Fatal("gzip body not smaller")
	}
	// Unversioned asset and index stay no-cache.
	for _, path := range []string{"/style.css", "/"} {
		rec := httptest.NewRecorder()
		a.spaHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s cache = %q", path, rec.Header().Get("Cache-Control"))
		}
	}
}

// An old page requesting its old versioned URL after an update must
// not cache the new content immutably under the old hash.
func TestSPAHandlerOldHashIsNotImmutable(t *testing.T) {
	old := []byte("css-v2")
	sum := sha256.Sum256(old)
	oldVersion := hex.EncodeToString(sum[:6])
	a := &App{WebFS: fstest.MapFS{
		"index.html": {Data: []byte(`<link href="/style.css">`)},
		"style.css":  {Data: []byte("css-v3")},
		"icon.png":   {Data: []byte("png-v3")},
	}}
	for _, path := range []string{"/style.css?v=" + oldVersion, "/style.css?v=whatever", "/icon.png?v=" + oldVersion} {
		rec := httptest.NewRecorder()
		a.spaHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if cc := rec.Header().Get("Cache-Control"); strings.Contains(cc, "immutable") {
			t.Errorf("%s cache = %q, want not immutable", path, cc)
		}
	}
	// The current hash still earns the immutable policy.
	sum = sha256.Sum256([]byte("css-v3"))
	rec := httptest.NewRecorder()
	a.spaHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/style.css?v="+hex.EncodeToString(sum[:6]), nil))
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("current hash cache = %q, want immutable", cc)
	}
}

func TestSPAHandlerGzipQZeroIsNotAcceptance(t *testing.T) {
	big := strings.Repeat("body{color:red}", 200)
	a := &App{WebFS: fstest.MapFS{
		"index.html": {Data: []byte(`<link href="/style.css">`)},
		"style.css":  {Data: []byte(big)},
	}}
	for _, tc := range []struct {
		accept string
		gzip   bool
	}{
		{"gzip", true},
		{"gzip;q=0", false},
		{"gzip;q=0.0", false},
		{"br, gzip;q=0", false},
		{"gzip;q=0.5", true},
		{"*", true},
		{"*;q=0", false},
		{"gzip;q=0, *;q=1", false},
		{"xgzip", false},
	} {
		req := httptest.NewRequest(http.MethodGet, "/style.css", nil)
		req.Header.Set("Accept-Encoding", tc.accept)
		rec := httptest.NewRecorder()
		a.spaHandler().ServeHTTP(rec, req)
		got := rec.Header().Get("Content-Encoding") == "gzip"
		if got != tc.gzip {
			t.Errorf("Accept-Encoding %q: gzip=%v, want %v", tc.accept, got, tc.gzip)
		}
		if !tc.gzip && rec.Body.String() != big {
			t.Errorf("Accept-Encoding %q: body not served plain", tc.accept)
		}
	}
}

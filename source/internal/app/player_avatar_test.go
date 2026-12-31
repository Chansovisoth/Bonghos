package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestHytaleAvatarProxy(t *testing.T) {
	var rendered bytes.Buffer
	if err := png.Encode(&rendered, image.NewRGBA(image.Rect(0, 0, 256, 256))); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.RequestURI() {
		case "/render/Example?size=256&rotate=45":
			w.Write(rendered.Bytes())
		case "/render/Missing?size=256&rotate=45":
			http.Error(w, "missing", 404)
		case "/render/Invalid?size=256&rotate=45":
			w.Write([]byte("not a PNG"))
		case "/render/Small?size=256&rotate=45":
			png.Encode(w, image.NewRGBA(image.Rect(0, 0, 64, 64)))
		case "/helm/Example/64.png":
			png.Encode(w, image.NewRGBA(image.Rect(0, 0, 64, 64)))
		default:
			t.Errorf("unexpected avatar request %q", r.URL.RequestURI())
			w.WriteHeader(400)
		}
	}))
	defer upstream.Close()
	oldHytale, oldJava := hytaleAvatarBaseURL, playerAvatarBaseURL
	defer func() { hytaleAvatarBaseURL, playerAvatarBaseURL = oldHytale, oldJava }()
	hytaleAvatarBaseURL = upstream.URL + "/render"
	playerAvatarBaseURL = upstream.URL + "/helm"
	a := new(App)
	request := func(query string, want int) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		a.handlePlayerAvatar(rec, httptest.NewRequest("GET", "/api/players/avatar?"+query, nil))
		if rec.Code != want {
			t.Fatalf("%s: got %d, want %d", query, rec.Code, want)
		}
		return rec
	}
	const hytale = "game=hytale&username="
	for _, invalid := range []string{"", "../example", "01234567-abcd-0123-4567-0123456789ab"} {
		request(hytale+invalid, 400)
	}
	for range 2 {
		rec := request(hytale+"Example&rotate=0&size=32", 200)
		if rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("Cache-Control") != "private, max-age=3600" || !bytes.Equal(rec.Body.Bytes(), rendered.Bytes()) {
			t.Fatal("incorrect response or caching headers")
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("expected one upstream request, got %d", hits.Load())
	}
	a.avatars.entries["hytale/Example"] = avatarEntry{expires: time.Now().Add(-time.Minute)}
	request(hytale+"Example", 200)
	request("username=Example", 200)
	if hits.Load() != 3 {
		t.Fatal("cache should expire and stay separate from Minecraft")
	}
	for _, bad := range []string{"Small", "Invalid", "Missing"} {
		request(hytale+bad, 502)
	}
	// Java renders and failures are cached on the server too.
	before := hits.Load()
	request("username=Example", 200)
	request(hytale+"Missing", 502)
	if hits.Load() != before {
		t.Fatalf("cached avatar/failure hit upstream again: %d -> %d", before, hits.Load())
	}
}

// A cancelled or timed-out avatar fetch is the caller's fault, not
// the avatar service's: caching it would 502 every other user for
// five minutes.
func TestAvatarCacheDoesNotCacheContextErrors(t *testing.T) {
	for _, ctxErr := range []error{context.Canceled, context.DeadlineExceeded} {
		var cache avatarCache
		calls := 0
		fetch := func(ctx context.Context) ([]byte, error) {
			calls++
			if calls == 1 {
				return nil, fmt.Errorf("fetch avatar: %w", ctxErr)
			}
			return []byte("png"), nil
		}
		if _, err := cache.get(context.Background(), "java/Example/64", fetch); !errors.Is(err, ctxErr) {
			t.Fatalf("first get err = %v, want %v", err, ctxErr)
		}
		data, err := cache.get(context.Background(), "java/Example/64", fetch)
		if err != nil || string(data) != "png" || calls != 2 {
			t.Fatalf("second get data=%q err=%v calls=%d, want retry success", data, err, calls)
		}
	}
	// Ordinary failures still cache briefly.
	var cache avatarCache
	calls := 0
	fetch := func(ctx context.Context) ([]byte, error) {
		calls++
		return nil, errors.New("avatar service returned 404")
	}
	for range 2 {
		if _, err := cache.get(context.Background(), "java/Missing/64", fetch); err == nil {
			t.Fatal("expected failure")
		}
	}
	if calls != 1 {
		t.Fatalf("ordinary failure fetched %d times, want cached once", calls)
	}
}

package updatecheck

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const feed = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
<entry><link rel="alternate" type="text/html" href="https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.1-rc.1"/>
<content type="html">&lt;p&gt;RC &amp;amp; notes&lt;/p&gt;&lt;ul&gt;&lt;li&gt;one&lt;/li&gt;&lt;/ul&gt;</content></entry>
<entry><link rel="alternate" type="text/html" href="https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.0"/>
<content type="html">&lt;p&gt;Stable&lt;/p&gt;</content></entry>
</feed>`

func TestParseAtomAndSelect(t *testing.T) {
	list, err := ParseAtom([]byte(feed))
	if err != nil || len(list) != 2 {
		t.Fatalf("parse = %+v %v", list, err)
	}
	if !list[0].Prerelease || !strings.Contains(list[0].Body, "RC & notes") || strings.Contains(list[0].Body, "<") {
		t.Fatalf("rc entry = %+v", list[0])
	}
	if _, ok := Select(list, "v0.3.0", "stable"); ok {
		t.Fatal("stable selected a prerelease")
	}
	best, ok := Select(list, "v0.3.0", "prerelease")
	if !ok || best.Tag != "v0.3.1-rc.1" {
		t.Fatalf("prerelease select = %+v %v", best, ok)
	}
}

func TestFetchCachesAndHasAsset(t *testing.T) {
	hits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if strings.Contains(r.URL.Path, "expanded_assets") {
			fmt.Fprint(w, `<a href="/Chansovisoth/Bonghos/releases/download/v0.3.1-rc.1/Bonghos-v0.3.1-rc.1-windows-amd64.zip">zip</a>`)
			return
		}
		w.Header().Set("ETag", `"abc"`)
		fmt.Fprint(w, feed)
	}))
	defer server.Close()
	oldFeed, oldAssets := FeedURL, AssetsURL
	defer func() { FeedURL, AssetsURL = oldFeed, oldAssets }()
	FeedURL = server.URL + "/releases.atom"
	AssetsURL = func(tag string) string { return server.URL + "/releases/expanded_assets/" + tag }
	cache.releases, cache.etag = nil, ""

	first, err := Fetch(context.Background(), "0.3.0")
	if err != nil {
		t.Fatal(err)
	}
	// Callers filter results in place; that must not corrupt the cache
	// shared by later checks in the same process.
	filtered := first[:0]
	for _, r := range first {
		if r.Tag != "v0.3.1-rc.1" {
			filtered = append(filtered, r)
		}
	}
	second, err := Fetch(context.Background(), "0.3.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 2 || second[0].Tag != "v0.3.1-rc.1" {
		t.Fatalf("cached releases corrupted by caller mutation: %+v", second)
	}
	if hits != 1 {
		t.Fatalf("feed hits = %d, want 1 (cached)", hits)
	}
	ok, err := HasAsset(context.Background(), "0.3.0", "v0.3.1-rc.1", "Bonghos-v0.3.1-rc.1-windows-amd64.zip")
	if err != nil || !ok {
		t.Fatalf("HasAsset = %v %v", ok, err)
	}
}

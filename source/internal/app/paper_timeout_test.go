package app

import (
	"context"
	"reflect"
	"testing"
	"time"
)

// Gate A rc.8: the 52 MB Paper jar died at the metadata client's 30 s
// total timeout on a ~0.6 MB/s link. Artifact downloads must keep a
// generous bound while Fill JSON stays short.
func TestPaperArtifactTimeout(t *testing.T) {
	if paperHTTP.Timeout != 30*time.Second {
		t.Fatalf("metadata timeout = %v, want 30s", paperHTTP.Timeout)
	}
	if paperArtifactHTTP.Timeout < 5*time.Minute {
		t.Fatalf("artifact timeout = %v, want at least 5m", paperArtifactHTTP.Timeout)
	}
	if _, err := fetchPaperArtifact(context.Background(), "https://example.com/paper.jar"); err == nil {
		t.Fatal("artifact fetch accepted a non-PaperMC host")
	}
	fetch, provider := officialFetch("https://fill-data.papermc.io/v1/objects/abc/paper.jar")
	if provider != "Paper" || reflect.ValueOf(fetch).Pointer() != reflect.ValueOf(fetchPaperArtifact).Pointer() {
		t.Fatalf("paper artifact fetch = %s, want fetchPaperArtifact", provider)
	}
}

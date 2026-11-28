package download

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func TestResumedArchiveOpensAndContainsOriginalFiles(t *testing.T) {
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	const original = "#!/bin/sh\njava -jar server.jar\n"
	entry, err := writer.Create("run.sh")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(entry, original); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	data := archive.Bytes()
	cut := len(data) / 2
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", "\"archive\"")
		if r.Header.Get("Range") == "" {
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			w.Write(data[:cut])
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", cut, len(data)-1, len(data)))
		w.WriteHeader(http.StatusPartialContent)
		w.Write(data[cut:])
	}))
	defer s.Close()
	opts := DefaultOptions()
	opts.AllowInsecureHTTP, opts.FreeSpaceReserve = true, 0
	res, err := fetch(t.Context(), s.URL, t.TempDir(), opts, nil, s.Client(), 0)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := zip.OpenReader(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	content, err := reader.Open("run.sh")
	if err != nil {
		t.Fatal(err)
	}
	defer content.Close()
	got, err := io.ReadAll(content)
	if err != nil || string(got) != original {
		t.Fatalf("archive member failed verification: %q, %v", got, err)
	}
}

func TestDownloadPolicyOnRetriesAndRedirects(t *testing.T) {
	opts := DefaultOptions()
	opts.AllowInsecureHTTP = true
	opts.TrustedHosts = []string{"127.0.0.1"}
	if _, err := Fetch(t.Context(), "http://127.0.0.1:8080/a.zip?sig=private", t.TempDir(), opts, nil); !errors.Is(err, ErrBlockedAddr) {
		t.Fatalf("private endpoint was not blocked: %v", err)
	}
	opts.TrustedHosts = []string{"downloads.example.com"}
	c := client(opts)
	prior := httptest.NewRequest(http.MethodGet, "https://downloads.example.com/signed", nil)
	next := httptest.NewRequest(http.MethodGet, "https://downloads.example.com/new", nil)
	next.Header.Set("Range", "bytes=5-")
	next.Header.Set("If-Range", "\"private-tag\"")
	next.Header.Set("Referer", "https://downloads.example.com/signed?sig=private")
	if err := c.CheckRedirect(next, []*http.Request{prior}); err != nil || len(next.Header) != 0 {
		t.Fatalf("redirect retained resource-specific headers: %v %v", next.Header, err)
	}
	next = httptest.NewRequest(http.MethodGet, "https://other.example.com/new", nil)
	if err := c.CheckRedirect(next, []*http.Request{prior}); !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("redirect ignored the trusted-host policy: %v", err)
	}
}

func TestInterruptedDownload(t *testing.T) {
	for _, mode := range []string{"resume", "weak-validator", "ignored-range", "changed-validator", "bad-range", "unsatisfiable"} {
		t.Run(mode, func(t *testing.T) {
			const prefix = "hello"
			const body = "hello world"
			const replacement = "other bytes"
			const tag = "\"archive-v1\""
			var requests atomic.Int32
			var sent atomic.Int32
			source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempt := requests.Add(1)
				if r.Header.Get("Accept-Encoding") != "identity" {
					t.Errorf("expected identity encoding")
				}
				if attempt == 2 && mode != "weak-validator" {
					if r.Header.Get("Range") != "bytes=5-" || r.Header.Get("If-Range") != tag {
						t.Errorf("missing or incorrect range headers at attempt 2: %v", r.Header)
					}
				} else if r.Header.Get("Range") != "" || r.Header.Get("If-Range") != "" {
					t.Errorf("unexpected range headers on attempt %d", attempt)
				}
				if attempt == 1 {
					if mode == "weak-validator" {
						w.Header().Set("ETag", "W/"+tag)
					} else {
						w.Header().Set("ETag", tag)
					}
					w.Header().Set("Content-Length", fmt.Sprint(len(body)))
					n, _ := fmt.Fprint(w, prefix)
					sent.Add(int32(n))
					return // Closing early with Content-Length forces a truncated read.
				}
				if attempt == 2 {
					switch mode {
					case "resume", "changed-validator", "bad-range":
						w.Header().Set("ETag", tag)
						w.Header().Set("Content-Range", "bytes 5-10/11")
						if mode == "changed-validator" {
							w.Header().Set("ETag", "\"archive-v2\"")
						}
						if mode == "bad-range" {
							w.Header().Set("Content-Range", "bytes 4-10/11")
						}
						w.WriteHeader(http.StatusPartialContent)
						n, _ := fmt.Fprint(w, body[len(prefix):])
						sent.Add(int32(n))
						return
					case "unsatisfiable":
						w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
						return
					}
				}
				fmt.Fprint(w, replacement)
			}))
			defer source.Close()

			o := DefaultOptions()
			o.AllowInsecureHTTP = true
			o.FreeSpaceReserve = 0
			retries := 0
			o.OnRetry = func() { retries++ }
			dir := t.TempDir()
			var progress []int64
			result, err := fetch(t.Context(), source.URL, dir, o, func(done, _ int64) {
				progress = append(progress, done)
			}, source.Client(), 0)
			if err != nil {
				t.Fatal(err)
			}
			want, count := replacement, int32(2)
			switch mode {
			case "resume":
				want = body
				if sent.Load() != int32(len(body)) || !slices.Equal(progress, []int64{0, 5, 5, 11}) {
					t.Fatalf("resume retransferred bytes or lost progress: sent %d; progress %v", sent.Load(), progress)
				}
			case "changed-validator", "bad-range", "unsatisfiable":
				count = 3
			}
			data, err := os.ReadFile(result.Path)
			if err != nil || string(data) != want || result.Bytes != int64(len(want)) {
				t.Fatalf("wrong completed archive %q (%+v): %v", data, result, err)
			}
			if requests.Load() != count || retries != int(count)-1 {
				t.Fatalf("requests=%d retry callbacks=%d expected %d requests", requests.Load(), retries, count)
			}
			if _, err := os.Stat(filepath.Join(dir, "download.partial")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("partial file left behind: %v", err)
			}
		})
	}
}

func TestDownloadRetryLimitsAndCleanup(t *testing.T) {
	for _, mode := range []string{"retry-exhausted", "cancelled", "too-large", "idle"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var count atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempt := count.Add(1)
				switch mode {
				case "too-large":
					w.Header().Set("Content-Length", "5")
					fmt.Fprint(w, "12345")
				case "idle":
					w.Header().Set("ETag", "\"version\"")
					if attempt == 1 {
						w.Header().Set("Content-Length", "5")
						fmt.Fprint(w, "12")
						w.(http.Flusher).Flush()
						<-r.Context().Done()
					} else {
						if got := r.Header.Get("Range"); got != "bytes=2-" {
							t.Errorf("after idle timeout, Range = %q", got)
						}
						w.Header().Set("Content-Range", "bytes 2-4/5")
						w.WriteHeader(http.StatusPartialContent)
						fmt.Fprint(w, "345")
					}
				default:
					w.WriteHeader(http.StatusServiceUnavailable)
				}
			}))
			defer s.Close()
			o := DefaultOptions()
			o.AllowInsecureHTTP, o.FreeSpaceReserve = true, 0
			if mode == "too-large" {
				o.MaxBytes = 4
			}
			if mode == "idle" {
				o.IdleTimeout = 150 * time.Millisecond
			}
			if mode == "cancelled" {
				o.OnRetry = cancel
			}
			dir := t.TempDir()
			result, err := fetch(ctx, s.URL, dir, o, nil, s.Client(), 0)
			if mode == "idle" {
				if err != nil || result.Bytes != 5 || count.Load() != 2 {
					t.Fatalf("idle timeout failed to recover: %+v, %v, %d requests", result, err, count.Load())
				}
				return
			}
			if err == nil || result != nil {
				t.Fatalf("unexpected success: %+v", result)
			}
			switch mode {
			case "retry-exhausted":
				if count.Load() != 6 {
					t.Fatalf("tried %d times, want 6", count.Load())
				}
			case "cancelled":
				if !errors.Is(err, context.Canceled) || count.Load() != 1 {
					t.Fatalf("did not stop on cancel: %v, %d requests", err, count.Load())
				}
			case "too-large":
				if !errors.Is(err, ErrTooLarge) || count.Load() != 1 {
					t.Fatalf("wrong size-limit behavior: %v, %d requests", err, count.Load())
				}
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 0 {
				t.Fatalf("failed transfer left archive data: %v %v", entries, err)
			}
		})
	}
}

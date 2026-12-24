package main

import (
	"errors"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/app"
	"github.com/Chansovisoth/Bonghos/internal/auth"
)

func TestPortableWizard(t *testing.T) {
	home := filepath.Join(t.TempDir(), "Game data សាកល្បង")
	w := wizard{Home: home, address: "127.0.0.1:1234", token: "test", done: make(chan string, 1)}
	post := func(origin string, form url.Values) int {
		req := httptest.NewRequest("POST", "http://"+w.address+"/test", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		w.ServeHTTP(rec, req)
		return rec.Code
	}
	origin := "http://" + w.address
	input := url.Values{"home": {home}, "step": {"enrol"}, "name": {"owner"}, "password": {"portable wizard test"}, "repeat": {"portable wizard test"}}
	if post("https://example.org", input) != 403 || w.Secret != "" {
		t.Fatal("foreign origin accepted")
	}
	if post(origin, input) != 200 || w.Secret == "" {
		t.Fatal(w.Error)
	}
	code, err := auth.TOTPCode(w.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if post(origin, url.Values{"step": {"verify"}, "code": {code}}) != 200 || len(w.Codes) == 0 {
		t.Fatal(w.Error)
	}
	if post(origin, url.Values{"step": {"done"}}) != 200 || len(w.Codes) != 0 {
		t.Fatal("setup incomplete")
	}
	a, err := app.New(home, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if _, err := a.Auth.Login("owner", "portable wizard test", code, "127.0.0.1"); err == nil {
		t.Fatal("enrollment code replay")
	}
	if post(origin, input) != 410 {
		t.Fatal("completed wizard reopened")
	}
	if u, err := a.Auth.UserByName("owner"); err != nil || u.Role != "owner" {
		t.Fatal("missing owner", err)
	}
}

func TestWizardAssetScopeAndInvalidSteps(t *testing.T) {
	w := wizard{address: "127.0.0.1:1234", token: "fixture", Home: t.TempDir()}
	request := func(method, path, body string) *httptest.ResponseRecorder {
		origin := "http://" + w.address
		req := httptest.NewRequest(method, origin+path, strings.NewReader(body))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		out := httptest.NewRecorder()
		w.ServeHTTP(out, req)
		return out
	}
	page := request("GET", "/fixture", "")
	for _, word := range []string{"login-card", "brand-symbol", "/fixture/style.css", "activation-title", "Step 1 of 3"} {
		if !strings.Contains(page.Body.String(), word) {
			t.Fatal(word)
		}
	}
	if strings.Contains(page.Header().Get("Content-Security-Policy"), "unsafe-inline") || page.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(page.Header())
	}
	for _, path := range []string{"/fixture/setup.css", "/fixture/setup.js"} {
		if status := request("GET", path, "").Code; status != 200 {
			t.Fatal(path, status)
		}
	}
	for _, path := range []string{"/other", "/other/setup.js", "/fixture/app.js", "/fixture?step=verify"} {
		if status := request("GET", path, "").Code; status != 404 {
			t.Fatal(path, status)
		}
	}
	if request("PUT", "/fixture", "").Code != 405 || request("POST", "/fixture", "step=unknown").Code != 400 {
		t.Fatal("invalid request accepted")
	}
	if request("POST", "/fixture", "step=enrol&name="+strings.Repeat("a", 9000)).Code != 400 {
		t.Fatal("oversized form")
	}
}

func TestOpenBrowserFallback(t *testing.T) {
	var message string
	openBrowser(func(string) error { return errors.New("no application is associated") },
		"Panel", "http://127.0.0.1:8080", func(m string) { message = m })
	want := "Couldn't detect a browser on your device. Panel is running at http://127.0.0.1:8080 — open that address in any browser."
	if message != want {
		t.Fatalf("fallback message = %q, want %q", message, want)
	}
	message = ""
	openBrowser(func(string) error { return nil },
		"Panel", "http://127.0.0.1:8080", func(m string) { message = m })
	if message != "" {
		t.Fatalf("notified on success: %q", message)
	}
	// A nil notify must not panic on failure.
	openBrowser(func(string) error { return errors.New("no browser") }, "Setup", "http://127.0.0.1:1/token", nil)
}

package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/app"
	"github.com/Chansovisoth/Bonghos/internal/auth"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/qrcode"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

//go:embed setup.html
var wizardPage string

//go:embed setup.css setup.js
var wizardAssets embed.FS

var wizardTemplate = template.Must(template.New("setup").Parse(wizardPage))

type wizard struct {
	mu                        sync.Mutex
	Home, Name, Secret, Error string
	owner                     *auth.PendingOwner
	CodeStep, Finished        bool
	attempts                  int
	QR                        template.HTML
	Codes                     []string
	address, token            string
	done                      chan string
}

func (w *wizard) Token() string { return w.token }

func (w *wizard) enrol(r *http.Request) error {
	if w.QR != "" || len(w.Codes) > 0 {
		return errors.New("setup is already in progress")
	}
	w.Name = strings.TrimSpace(r.PostFormValue("name"))
	if err := auth.ValidateUsername(w.Name); err != nil {
		return err
	}
	password := r.PostFormValue("password")
	if err := auth.ValidatePassword(password); err != nil {
		return err
	}
	if password != r.PostFormValue("repeat") {
		return errors.New("passwords do not match")
	}
	home := filepath.Clean(strings.TrimSpace(r.PostFormValue("home")))
	if !filepath.IsAbs(home) || filepath.Dir(home) == home || strings.HasPrefix(home, `\\`) {
		return errors.New("choose an absolute path to a dedicated data folder")
	}
	w.Home = filepath.Clean(home)
	a, err := app.New(w.Home, nil)
	if err != nil {
		return err
	}
	defer a.Close()
	if err = emptyAccounts(a); err != nil {
		return err
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		return err
	}
	svg, err := qrcode.SVG(auth.TOTPProvisioningURI(w.Name, secret), 5)
	if err != nil {
		return err
	}
	w.owner, err = auth.PrepareOwner(w.Name, password)
	if err != nil {
		return err
	}
	w.QR = template.HTML(svg)
	w.attempts = 0
	w.Secret = secret
	return nil
}
func emptyAccounts(a *app.App) error {
	var count int
	if err := a.DB.QueryRow("SELECT COUNT(*) FROM users").Scan(&count); err != nil {
		return err
	}
	if count != 0 {
		return errors.New("this installation already has accounts. Open it with --home")
	}
	return nil
}
func (w *wizard) verify(code string) error {
	if w.owner == nil || w.Secret == "" {
		return errors.New("restart account setup")
	}
	w.CodeStep = true
	if !auth.VerifyTOTP(w.Secret, code, time.Now()) {
		w.attempts++
		if w.attempts >= 8 {
			w.clearEnrollment()
			return errors.New("Too many incorrect codes. Start again with a new QR code.")
		}
		return errors.New("check your authenticator code and try again")
	}
	release, err := operations.RuntimeLock(w.Home, 0, ".setup.lock")
	if err != nil {
		return err
	}
	defer release()
	a, err := app.New(w.Home, nil)
	if err != nil {
		return err
	}
	defer a.Close()
	if err = emptyAccounts(a); err != nil {
		return err
	}
	_, codes, err := a.Auth.CreateOwner(w.owner, w.Secret, code)
	if err != nil {
		return err
	}
	w.Codes = codes
	w.clearEnrollment()
	return nil
}
func (w *wizard) clearEnrollment() {
	w.owner = nil
	w.Secret = ""
	w.QR = ""
	w.CodeStep = false
}
func (w *wizard) ServeHTTP(out http.ResponseWriter, r *http.Request) {
	if r.Host != w.address || r.URL.RawQuery != "" {
		http.NotFound(out, r)
		return
	}
	out.Header().Set("Cache-Control", "no-store")
	out.Header().Set("Referrer-Policy", "same-origin")
	out.Header().Set("X-Content-Type-Options", "nosniff")
	out.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	out.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; script-src 'self'; font-src 'self'; img-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	path := "/" + w.token
	if r.Method == "GET" && strings.HasPrefix(r.URL.Path, path+"/") {
		name := strings.TrimPrefix(r.URL.Path, path+"/")
		switch name {
		case "style.css", "projekt-blackbird-v2.otf", "space-grotesk-variable.ttf", "bonghos-icon.png":
			http.ServeFileFS(out, r, webEmbed, "webdist/"+name)
		case "setup.css", "setup.js":
			http.ServeFileFS(out, r, wizardAssets, name)
		default:
			http.NotFound(out, r)
		}
		return
	}
	if r.URL.Path != path {
		http.NotFound(out, r)
		return
	}
	if r.Method != "GET" && r.Method != "POST" {
		out.Header().Set("Allow", "GET, POST")
		http.Error(out, "method not allowed", 405)
		return
	}
	if r.Method == "POST" {
		if r.Header.Get("Origin") != "http://"+w.address {
			http.Error(out, "invalid origin", 403)
			return
		}
		r.Body = http.MaxBytesReader(out, r.Body, 8192)
		if err := r.ParseForm(); err != nil {
			http.Error(out, "invalid form", 400)
			return
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.Finished {
		http.Error(out, "Setup complete", 410)
		return
	}
	w.Error = ""
	if r.Method == "POST" {
		var err error
		switch r.PostFormValue("step") {
		case "enrol":
			err = w.enrol(r)
		case "account":
			if w.owner != nil {
				w.clearEnrollment()
			}
		case "qr", "code":
			if w.owner != nil {
				w.CodeStep = r.PostFormValue("step") == "code"
			}
		case "verify":
			err = w.verify(r.PostFormValue("code"))
		case "done":
			if len(w.Codes) > 0 {
				w.Codes = nil
				w.Finished = true
				fmt.Fprint(out, "Setup complete. Opening Bonghos…")
				w.done <- w.Home
				return
			}
		default:
			http.Error(out, "unknown setup step", 400)
			return
		}
		if err != nil {
			w.Error = err.Error()
		}
	}
	out.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = wizardTemplate.Execute(out, w)
}

// browserFallbackMessage is shown when no browser can be opened (for
// example a stripped Windows install with no browser registered for
// http links). The server keeps running; the user opens the address
// manually in any browser they install or already have elsewhere.
func browserFallbackMessage(subject, url string) string {
	return "Couldn't detect a browser on your device. " + subject + " is running at " + url + " — open that address in any browser."
}

// openBrowser opens url in the default browser. Failure is non-fatal:
// it is logged and reported via notify with the address to open
// manually, so callers (tray, first-run setup) keep running.
func openBrowser(open func(string) error, subject, url string, notify func(string)) {
	if err := open(url); err != nil {
		// Do not log url: the setup address carries a secret token.
		log.Printf("could not open browser: %v", err)
		if notify != nil {
			notify(browserFallbackMessage(subject, url))
		}
	}
}

func setupBrowser(home string, open func(string) error, notify func(string)) (string, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer listener.Close()
	token, err := security.RandomToken(32)
	if err != nil {
		return "", err
	}
	w := &wizard{Home: home, address: listener.Addr().String(), token: token, done: make(chan string, 1)}
	server := http.Server{Handler: w, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second}
	failures := make(chan error, 1)
	go func() { failures <- server.Serve(listener) }()
	defer server.Close()
	// No browser is not fatal: show the setup address and keep waiting
	// for the user to open it manually.
	openBrowser(open, "Setup", "http://"+w.address+"/"+token, notify)
	select {
	case result := <-w.done:
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return result, server.Shutdown(ctx)
	case err := <-failures:
		return "", err
	case <-time.After(30 * time.Minute):
		return "", errors.New("setup expired. Open Bonghos again")
	}
}

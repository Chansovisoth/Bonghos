package app

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/download"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

const downloaderURL = "https://downloader.hytale.com/hytale-downloader.zip"

// Pin each platform executable, not the outer ZIP. A new release requires review.
const downloaderSHA = "52574d96cb67363c0eb4b5f1734348b00db4f39b7dcedfa8d56232eeced4705c"

// A panel crash skips the normal deferred cleanup. Only remove private
// downloader credentials belonging to interrupted Hytale installations.
func (a *App) cleanHytaleCredentials() {
	ops, err := a.Operations.List(true)
	if err != nil {
		a.Logf("Check interrupted Hytale downloads: %v", err)
		return
	}
	for _, op := range ops {
		if op.Kind != "install-hytale" || !filepath.IsLocal(op.ID) || filepath.Base(op.ID) != op.ID {
			continue
		}
		path := filepath.Join(a.Home, config.DirUploads, op.ID, "credentials.json")
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			a.Logf("Clear interrupted Hytale download credentials: %v", err)
		}
	}
}

func (a *App) handleHytaleDownload(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if isReadMethod(r) {
		op, err := a.Operations.Get(r.PathValue("id"))
		if err != nil || op.Kind != "install-hytale" || op.CreatedBy != u.ID {
			writeErr(w, 404, errors.New("installation not found"))
			return
		}
		// Device codes never enter persistent operation details, event streams or logs.
		value, _ := a.hytaleDownloadCodes.Load(op.ID)
		device, _ := value.(hytaleDevicePrompt)
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, map[string]any{"stage": op.Stage, "error": op.Error, "code": device.Code, "verification_url": device.URL})
		return
	}
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	if runtime.GOARCH != "amd64" {
		writeErr(w, 409, errors.New("the official Hytale Downloader requires x86-64. Import an archive instead"))
		return
	}
	var req struct {
		DisplayName string         `json:"display_name"`
		Settings    importSettings `json:"settings"`
	}
	if readJSON(r, &req, 1<<14) != nil || strings.TrimSpace(req.DisplayName) == "" || instance.ValidateSlug(instance.GenerateSlug(req.DisplayName)) != nil {
		writeErr(w, 400, errors.New("enter a valid server folder name"))
		return
	}
	if err := a.validateImportSettings(req.Settings, game.Hytale); err != nil {
		writeErr(w, 400, err)
		return
	}
	releaseGate, ok := a.gateOperationCreation(w)
	if !ok {
		return
	}
	defer releaseGate()
	op, err := a.Operations.Create("install-hytale", 0, u.ID, map[string]string{"display_name": req.DisplayName, "server_type": game.Hytale})
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	a.audit(u.ID, u.Username, "hytale_download_started", op.ID, "official release", remoteIP(r))
	a.startArchiveImport(op.ID, nil, func(ctx context.Context) {
		dir := filepath.Join(a.Home, config.DirUploads, op.ID)
		defer os.RemoveAll(dir)
		defer a.hytaleDownloadCodes.Delete(op.ID)
		archive, err := a.fetchHytale(ctx, op.ID, dir)
		if err != nil || ctx.Err() != nil {
			a.finishArchiveError(ctx, op.ID, errors.Join(err, ctx.Err()))
			return
		}
		inst, err := a.createProjectForImport(req.DisplayName, "", "official", "downloader.hytale.com", game.Hytale)
		if err != nil {
			a.finishArchiveError(ctx, op.ID, err)
			return
		}
		if _, err := a.DB.Exec("UPDATE operations SET instance_id=? WHERE id=?", inst.ID, op.ID); err != nil {
			_ = a.Instances.Delete(inst.ID)
			a.finishArchiveError(ctx, op.ID, err)
			return
		}
		a.installArchive(ctx, op.ID, inst, archive, req.Settings)
	})
	writeJSON(w, 202, map[string]string{"operation_id": op.ID})
}

func unpackDownloader(path, dir string) (string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer z.Close()
	name, sha := "hytale-downloader-linux-amd64", downloaderSHA
	if runtime.GOOS == "windows" {
		name = "hytale-downloader-windows-amd64.exe"
		sha = "4b8aa98917368be71705a0903d15d2fc7e64fa2d60c5f5917e3015778afb704b"
	}
	f, err := z.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	bin, err := io.ReadAll(io.LimitReader(f, 32<<20))
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(bin)) != sha {
		return "", errors.New("the Hytale Downloader has changed. Update Bonghos or import an official archive")
	}
	dest := filepath.Join(dir, "hytale-downloader")
	if runtime.GOOS == "windows" {
		dest += ".exe"
	}
	return dest, os.WriteFile(dest, bin, 0o700)
}

var downloaderCode = regexp.MustCompile(`Authorization code:\s*([a-zA-Z0-9-]{4,40})[\r\n]`)
var downloaderVerify = regexp.MustCompile(`(?i)(?:please )?visit(?: the following URL to authenticate)?:\s*(https://[^\s]+)`)

type hytaleDevicePrompt struct {
	Code string
	URL  string
}

func hytaleVerificationURL(raw, code string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return ""
	}
	if !(u.Host == "accounts.hytale.com" && u.EscapedPath() == "/device") &&
		!(u.Host == "oauth.accounts.hytale.com" && u.EscapedPath() == "/oauth2/device/verify") {
		return ""
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || (len(q) > 0 && (len(q) != 1 || len(q["user_code"]) != 1 || q.Get("user_code") != code)) {
		return ""
	}
	return u.String()
}

type hytalePrompt struct {
	pending string
	ready   func(hytaleDevicePrompt)
}

func (p *hytalePrompt) Write(b []byte) (int, error) {
	if p.ready != nil {
		p.pending += string(b)
		if match := downloaderCode.FindStringSubmatch(p.pending); match != nil {
			device := hytaleDevicePrompt{Code: match[1]}
			if link := downloaderVerify.FindStringSubmatch(p.pending); link != nil {
				device.URL = hytaleVerificationURL(link[1], device.Code)
			}
			p.ready(device)
			p.ready = nil
			p.pending = ""
		} else if len(p.pending) > 4096 {
			p.pending = p.pending[len(p.pending)-128:]
		}
	}
	return len(b), nil
}

func (a *App) fetchHytale(ctx context.Context, id, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	a.Operations.SetStage(id, "connecting", "Fetching the official Hytale Downloader")
	opts := a.archiveDownloadOptions()
	opts.MaxBytes = 32 << 20
	res, err := download.Fetch(ctx, downloaderURL, dir, opts, nil)
	if err != nil {
		return "", errors.New("could not fetch the official Hytale Downloader. Check host connectivity and allowed download hosts")
	}
	bin, err := unpackDownloader(res.Path, dir)
	if err != nil {
		return "", err
	}
	return a.runHytaleDownloader(ctx, id, dir, bin)
}

func (a *App) runHytaleDownloader(ctx context.Context, id, dir, bin string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Hour)
	defer cancel()
	dest := filepath.Join(dir, "game.zip")
	credentials := filepath.Join(dir, "credentials.json")
	defer os.Remove(credentials)
	cmd := exec.CommandContext(ctx, bin, "-skip-update-check", "-download-path", dest, "-credentials-path", credentials)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "LANG=C.UTF-8"}
	if runtime.GOOS == "windows" {
		cmd.Env = append(cmd.Env, "SystemRoot="+os.Getenv("SystemRoot"), "TEMP="+dir, "TMP="+dir, "USERPROFILE="+dir)
	}
	prompt := &hytalePrompt{ready: func(device hytaleDevicePrompt) {
		a.hytaleDownloadCodes.Store(id, device)
		a.Operations.SetStage(id, "awaiting_authorization", "Sign in to Hytale to download the release")
	}}
	cmd.Stdout, cmd.Stderr = prompt, prompt
	if err := cmd.Start(); err != nil {
		return "", errors.New("could not start the official Hytale Downloader")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	started := false
	for {
		select {
		case err := <-done:
			if err != nil {
				return "", errors.New("Hytale download failed. Check account access, disk space and connectivity, then try again")
			}
			info, err := os.Lstat(dest)
			if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > a.Cfg.MaxArchiveBytes {
				return "", errors.New("Hytale did not return a valid server archive within the size limit")
			}
			a.hytaleDownloadCodes.Delete(id)
			a.Operations.Progress(id, info.Size(), info.Size())
			return dest, nil
		case <-ticker.C:
			var size int64
			entries, err := os.ReadDir(dir)
			if err == nil {
				for _, e := range entries {
					if e.Name() == "download.complete" || e.Name() == "credentials.json" || e.Name() == "hytale-downloader" || e.Name() == "hytale-downloader.exe" {
						continue
					}
					if info, eErr := e.Info(); eErr == nil && info.Mode().IsRegular() {
						size += info.Size()
					}
				}
				err = files.CheckSpace(dir, 0, a.Cfg.FreeSpaceReserveMB<<20)
			}
			if err != nil || size > a.Cfg.MaxArchiveBytes {
				cancel()
				<-done
				return "", errors.New("download would exceed the archive limit or available disk space")
			}
			if size > 0 {
				if !started {
					started = true
					a.hytaleDownloadCodes.Delete(id)
					a.Operations.SetStage(id, operations.StageDownloading, "Downloading Hytale")
				}
				a.Operations.Progress(id, size, 0)
			}
		}
	}
}

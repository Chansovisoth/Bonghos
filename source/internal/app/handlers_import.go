package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/download"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/image"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

// importSettings contains optional game settings for a server import.
type importSettings struct {
	MOTD          string `json:"motd"`
	Port          string `json:"port"`
	MaxPlayers    string `json:"max_players"`
	JavaSelection string `json:"java_selection"`
	// AcceptEULA records explicit Minecraft EULA acceptance at import
	// time, like the official-create checkbox. It is the only way an
	// import writes eula.txt: pack overrides cannot plant one.
	AcceptEULA bool `json:"accept_eula"`
}

func (s importSettings) validate(serverType string) error {
	if s == (importSettings{}) {
		return nil
	}
	if serverType == game.Hytale {
		if s.AcceptEULA {
			return errors.New("the Minecraft EULA does not apply to Hytale imports")
		}
		if s.MOTD != "" || s.MaxPlayers != "" {
			return errors.New("these settings are not supported for Hytale imports")
		}
		if s.Port != "" {
			port, err := strconv.Atoi(s.Port)
			if err != nil || port < 1 || port > 65535 {
				return errors.New("enter a valid Hytale UDP port")
			}
		}
		return nil
	}
	if s.AcceptEULA {
		switch serverType {
		case "", game.ModdedJava, game.VanillaJava, game.PaperJava:
		default:
			return errors.New("the Minecraft EULA only applies to Minecraft Java imports")
		}
	}
	if s.JavaSelection != "" || ((s.MOTD != "" || s.Port != "" || s.MaxPlayers != "") &&
		serverType != "" && serverType != game.ModdedJava) {
		return errors.New("settings require a modded Java server")
	}
	if len(s.MOTD) > 160 || strings.ContainsAny(s.MOTD, "\r\n\x00") {
		return errors.New("enter a valid MOTD")
	}
	for _, value := range []struct {
		label, text string
		max         int
	}{
		{"game port", s.Port, 65535}, {"max players", s.MaxPlayers, 10000},
	} {
		if value.text == "" {
			continue
		}
		n, err := strconv.Atoi(value.text)
		if err != nil || n < 1 || n > value.max {
			return fmt.Errorf("enter a valid %s", value.label)
		}
	}
	return nil
}

func (a *App) validateImportSettings(settings importSettings, serverType string) error {
	if err := settings.validate(serverType); err != nil {
		return err
	}
	if settings.JavaSelection == "" || settings.JavaSelection == "auto" {
		return nil
	}
	for _, java := range a.hytaleJavaInstallations() {
		if java.Path == settings.JavaSelection {
			return nil
		}
	}
	return errors.New("choose an installed Java 25 or newer runtime for Hytale")
}

// apply writes import settings into dir. It reports whether it created
// eula.txt, so acceptance is audited only when the file was written.
func (s importSettings) apply(dir string) (bool, error) {
	wroteEULA := false
	if s.AcceptEULA {
		// Explicit acceptance only, and never overwrite an existing
		// eula.txt: an imported server keeps its own recorded choice.
		f, err := os.OpenFile(filepath.Join(dir, "eula.txt"),
			os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
		if err == nil {
			_, err = f.WriteString("eula=true\n")
			if closeErr := f.Close(); err == nil {
				err = closeErr
			}
			if err != nil {
				return false, err
			}
			wroteEULA = true
		} else if !errors.Is(err, os.ErrExist) {
			return false, err
		}
	}
	if s.MOTD == "" && s.Port == "" && s.MaxPlayers == "" {
		return wroteEULA, nil
	}
	name := filepath.Join(dir, "server.properties")
	if _, err := os.Lstat(name); errors.Is(err, os.ErrNotExist) {
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640) // secret-bearing file, never world-readable
		if err != nil {
			return wroteEULA, err
		}
		if err := f.Close(); err != nil {
			return wroteEULA, err
		}
	} else if err != nil {
		return wroteEULA, err
	}
	for _, property := range []struct{ key, value string }{
		{"motd", s.MOTD}, {"server-port", s.Port}, {"max-players", s.MaxPlayers},
	} {
		if property.value != "" {
			if err := minecraft.WriteProperty(dir, property.key, property.value); err != nil {
				return wroteEULA, err
			}
		}
	}
	return wroteEULA, nil
}

// createProjectForImport validates name+slug and creates the instance row.
func (a *App) createProjectForImport(displayName, slug, sourceType, sourceHost, serverType string) (*instance.Instance, error) {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return nil, errors.New("a project display name is required")
	}
	if slug == "" {
		slug = instance.GenerateSlug(displayName)
	}
	if err := instance.ValidateSlug(slug); err != nil {
		return nil, err
	}
	p, err := game.Lookup(serverType)
	if err != nil {
		return nil, err
	}
	inst := &instance.Instance{
		Slug: slug, DisplayName: displayName,
		ServerType: p.ID,
		SourceType: sourceType, SourceURLHost: sourceHost,
		ServerDirectory: instance.DirectoryFor(p.ID, slug),
	}
	if err := a.Instances.Create(inst); err != nil {
		return nil, err
	}
	return inst, nil
}

// handleImportUpload streams a multipart archive upload to temp storage and
// runs the import pipeline in the background.
func (a *App) handleImportUpload(w http.ResponseWriter, r *http.Request) {
	releaseGate, ok := a.gateOperationCreation(w)
	if !ok {
		return
	}
	defer releaseGate()
	u := currentUser(r)
	r.Body = http.MaxBytesReader(w, r.Body, a.Cfg.MaxUploadBytes)

	mr, err := r.MultipartReader()
	if err != nil {
		writeErr(w, 400, errors.New("multipart upload expected"))
		return
	}

	var displayName, slug, filename, serverType, uploadKey string
	var settings importSettings
	slot, err := a.workSlot(r.Context())
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer slot()

	var op *operations.Operation
	var uploadDir, archivePath string
	var written int64
	total := r.ContentLength
	// From operation creation until the background import takes over,
	// every rejection must finish the operation and remove the staged
	// archive. A settings part sent after the archive previously
	// returned 400 leaving the operation active forever (and its
	// upload on disk), which also blocked lifecycle admission.
	handedOff := false
	defer func() {
		if op == nil || handedOff {
			return
		}
		if current, err := a.Operations.Get(op.ID); err == nil && !operations.Terminal(current.Stage) {
			a.Operations.Finish(op.ID, "failed", "upload rejected")
		}
		if uploadDir != "" {
			_ = os.RemoveAll(uploadDir)
		}
	}()

	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			if op != nil {
				a.Operations.Finish(op.ID, "failed", "upload interrupted: "+err.Error())
				_ = os.RemoveAll(uploadDir)
			}
			writeErr(w, 400, errors.New("upload failed"))
			return
		}
		switch part.FormName() {
		case "display_name":
			b, _ := io.ReadAll(io.LimitReader(part, 1<<12))
			displayName = string(b)
		case "slug":
			b, _ := io.ReadAll(io.LimitReader(part, 1<<12))
			slug = string(b)
		case "server_type":
			b, _ := io.ReadAll(io.LimitReader(part, 1<<9))
			serverType = string(b)
		case "upload_key":
			b, _ := io.ReadAll(io.LimitReader(part, 33))
			if _, err := hex.DecodeString(string(b)); len(b) == 32 && err == nil {
				uploadKey = string(b)
			}
		case "settings":
			b, err := io.ReadAll(io.LimitReader(part, 4097))
			if err != nil || len(b) > 4096 || decodeJSONBytes(b, &settings) != nil {
				writeErr(w, 400, errors.New("invalid server settings"))
				return
			}
		case "archive":
			if err := a.validateImportSettings(settings, serverType); err != nil {
				writeErr(w, 400, err)
				return
			}
			if op != nil {
				a.Operations.Finish(op.ID, "failed", "multiple archive fields")
				_ = os.RemoveAll(uploadDir)
				writeErr(w, 400, errors.New("send exactly one archive"))
				return
			}
			filename = filepath.Base(part.FileName())
			if displayName == "" {
				writeErr(w, 400, errors.New("display_name must be sent before the archive"))
				return
			}
			op, err = a.Operations.Create("import-upload", 0, u.ID, map[string]string{
				"filename": filename, "display_name": displayName, "upload_key": uploadKey,
				"server_type": serverType,
			})
			if err != nil {
				writeErr(w, 500, err)
				return
			}
			uploadDir = filepath.Join(a.Home, config.DirUploads, op.ID)
			if err := os.MkdirAll(uploadDir, 0o700); err != nil {
				writeErr(w, 500, err)
				return
			}
			// Never trust original filename as a path.
			archivePath = filepath.Join(uploadDir, "upload.archive")
			a.Operations.SetStage(op.ID, "receiving_upload", "Receiving "+filename)

			dst, err := os.OpenFile(archivePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
			if err == nil {
				_ = dst.Chmod(0o600)
			}
			if err != nil {
				a.Operations.Finish(op.ID, "failed", err.Error())
				writeErr(w, 500, err)
				return
			}
			h := sha256.New()
			buf := make([]byte, 1<<20)
			lastProg := time.Now()
			for {
				n, rerr := part.Read(buf)
				if n > 0 {
					if err := files.CheckSpace(uploadDir, int64(n), a.Cfg.FreeSpaceReserveMB<<20); err != nil {
						_ = dst.Close()
						a.Operations.Finish(op.ID, "failed", err.Error())
						_ = os.RemoveAll(uploadDir)
						writeErr(w, http.StatusInsufficientStorage, err)
						return
					}
					if _, werr := dst.Write(buf[:n]); werr != nil {
						dst.Close()
						a.Operations.Finish(op.ID, "failed", werr.Error())
						_ = os.RemoveAll(uploadDir)
						writeErr(w, 500, werr)
						return
					}
					h.Write(buf[:n])
					written += int64(n)
					if time.Since(lastProg) > 500*time.Millisecond {
						a.Operations.Progress(op.ID, written, total)
						lastProg = time.Now()
					}
				}
				if rerr == io.EOF {
					break
				}
				if rerr != nil {
					dst.Close()
					a.Operations.Finish(op.ID, "failed", "upload interrupted")
					_ = os.RemoveAll(uploadDir)
					writeErr(w, 400, errors.New("upload interrupted"))
					return
				}
			}
			if err := errors.Join(dst.Sync(), dst.Close()); err != nil {
				a.Operations.Finish(op.ID, "failed", "could not save the uploaded archive")
				_ = os.RemoveAll(uploadDir)
				writeErr(w, 500, err)
				return
			}
			a.Operations.Progress(op.ID, written, written)
			a.Logf("upload complete %s (%d bytes, sha256 %s)", filename, written, hex.EncodeToString(h.Sum(nil)))
		}
	}

	if op == nil || archivePath == "" {
		writeErr(w, 400, errors.New("no archive received"))
		return
	}
	if err := a.validateImportSettings(settings, serverType); err != nil {
		a.Operations.Finish(op.ID, "failed", err.Error())
		_ = os.RemoveAll(uploadDir)
		writeErr(w, 400, err)
		return
	}

	inst, err := a.createProjectForImport(displayName, slug, "archive-upload", "", serverType)
	if err != nil {
		a.Operations.Finish(op.ID, "failed", err.Error())
		_ = os.RemoveAll(uploadDir)
		writeErr(w, 409, err)
		return
	}
	a.audit(u.ID, u.Username, "server_upload", inst.Slug, filename, remoteIP(r))

	_, _ = a.DB.Exec(`UPDATE operations SET instance_id=? WHERE id=?`, inst.ID, op.ID)
	handedOff = true
	a.startArchiveImport(op.ID, inst, func(ctx context.Context) {
		defer os.RemoveAll(uploadDir)
		a.installArchive(ctx, op.ID, inst, archivePath, settings)
	})
	writeJSON(w, 200, map[string]any{"operation_id": op.ID, "server": inst})
}

func (a *App) archiveDownloadOptions() download.Options {
	opts := download.DefaultOptions()
	opts.AllowInsecureHTTP = a.Cfg.AllowInsecureHTTPURL
	opts.TrustedHosts = a.Cfg.TrustedDownloadHosts
	opts.MaxBytes = a.Cfg.MaxArchiveBytes
	opts.FreeSpaceReserve = a.Cfg.FreeSpaceReserveMB << 20
	return opts
}

func (a *App) fetchServerArchive(ctx context.Context, id, rawURL, dest string) (*download.Result, error) {
	opts := a.archiveDownloadOptions()
	opts.WaitForTransfer = func(ctx context.Context) error {
		return a.Operations.WaitForDownload(ctx, id)
	}
	var endDownload func()
	var last time.Time
	result, err := download.Fetch(ctx, rawURL, dest, opts, func(done, total int64) {
		if endDownload == nil {
			endDownload = a.Operations.BeginDownload(id, "")
		}
		if time.Since(last) > 500*time.Millisecond || (total > 0 && done == total) {
			a.Operations.Progress(id, done, max(total, 0))
			last = time.Now()
		}
	})
	if endDownload != nil {
		endDownload()
	}
	if err != nil {
		// Transport errors can contain the complete signed URL.
		return nil, errors.New("Download failed. Check the URL and the host’s connection.")
	}
	a.Operations.SetStage(id, operations.StageVerifyingDownload, "Verifying archive")
	return result, nil
}

// handleImportURL starts a server-side download; the Linux host performs it.
func (a *App) handleImportURL(w http.ResponseWriter, r *http.Request) {
	releaseGate, ok := a.gateOperationCreation(w)
	if !ok {
		return
	}
	defer releaseGate()
	u := currentUser(r)
	var req struct {
		URL         string         `json:"url"`
		DisplayName string         `json:"display_name"`
		Slug        string         `json:"slug"`
		ServerType  string         `json:"server_type"`
		Settings    importSettings `json:"settings"`
	}
	if err := readJSON(r, &req, 1<<16); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if err := a.validateImportSettings(req.Settings, req.ServerType); err != nil {
		writeErr(w, 400, err)
		return
	}
	pu, err := download.ValidateURL(req.URL, a.archiveDownloadOptions())
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	host := pu.Hostname()
	inst, err := a.createProjectForImport(req.DisplayName, req.Slug, "direct-url", host, req.ServerType)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	op, err := a.Operations.Create("import-url", inst.ID, u.ID, map[string]string{
		"source_host": host, "display_name": inst.DisplayName,
	})
	if err != nil {
		_ = a.Instances.Delete(inst.ID)
		writeErr(w, 500, err)
		return
	}
	a.audit(u.ID, u.Username, "url_download_started", inst.Slug, host, remoteIP(r))

	// Background: continues after browser disconnect.
	a.startArchiveImport(op.ID, inst, func(ctx context.Context) {
		uploadDir := filepath.Join(a.Home, config.DirUploads, op.ID)
		defer os.RemoveAll(uploadDir)
		if err := os.MkdirAll(uploadDir, 0o700); err != nil {
			_ = a.Instances.Delete(inst.ID)
			a.Operations.Finish(op.ID, "failed", err.Error())
			return
		}
		a.Operations.SetStage(op.ID, "connecting", "Connecting to "+host)
		res, err := a.fetchServerArchive(ctx, op.ID, req.URL, uploadDir)
		if err != nil {
			_ = a.Instances.Delete(inst.ID)
			a.finishArchiveError(ctx, op.ID, err)
			return
		}
		a.installArchive(ctx, op.ID, inst, res.Path, req.Settings)
	})
	writeJSON(w, 200, map[string]any{"operation_id": op.ID, "server": inst})
}

// handleImportLocal imports an archive already on the Linux machine.
func (a *App) handleImportLocal(w http.ResponseWriter, r *http.Request) {
	releaseGate, ok := a.gateOperationCreation(w)
	if !ok {
		return
	}
	defer releaseGate()
	u := currentUser(r)
	var req struct {
		Path        string         `json:"path"`
		DisplayName string         `json:"display_name"`
		Slug        string         `json:"slug"`
		ServerType  string         `json:"server_type"`
		Settings    importSettings `json:"settings"`
	}
	if err := readJSON(r, &req, 1<<16); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if err := a.validateImportSettings(req.Settings, req.ServerType); err != nil {
		writeErr(w, 400, err)
		return
	}
	src, err := filepath.EvalSymlinks(filepath.Clean(req.Path))
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	if err := protectInternalStorage(a.Home, src); err != nil {
		writeErr(w, 400, err)
		return
	}
	st, err := os.Stat(src)
	if err != nil || !st.Mode().IsRegular() {
		writeErr(w, 400, errors.New("path is not a readable regular file"))
		return
	}
	if st.Size() > a.Cfg.MaxArchiveBytes {
		writeErr(w, 400, errors.New("archive exceeds the configured maximum size"))
		return
	}
	inst, err := a.createProjectForImport(req.DisplayName, req.Slug, "local-archive", "", req.ServerType)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	op, err := a.Operations.Create("import-local", inst.ID, u.ID, map[string]string{
		"display_name": inst.DisplayName,
	})
	if err != nil {
		_ = a.Instances.Delete(inst.ID)
		writeErr(w, 500, err)
		return
	}
	// Original path recorded only in protected operation logs.
	a.opLog(op.ID, "local archive source: %s", src)
	a.audit(u.ID, u.Username, "server_import_local", inst.Slug, "", remoteIP(r))

	a.startArchiveImport(op.ID, inst, func(ctx context.Context) {
		uploadDir := filepath.Join(a.Home, config.DirUploads, op.ID)
		defer os.RemoveAll(uploadDir)
		if err := os.MkdirAll(uploadDir, 0o700); err != nil {
			_ = a.Instances.Delete(inst.ID)
			a.Operations.Finish(op.ID, "failed", err.Error())
			return
		}
		a.Operations.SetStage(op.ID, "receiving_upload", "Copying archive")
		dst := filepath.Join(uploadDir, "upload.archive")
		if err := copyFileProgress(ctx, src, dst, a.Cfg.MaxArchiveBytes, a.Cfg.FreeSpaceReserveMB<<20, func(done, tot int64) {
			a.Operations.Progress(op.ID, done, tot)
		}); err != nil {
			_ = a.Instances.Delete(inst.ID)
			a.finishArchiveError(ctx, op.ID, err)
			return
		}
		a.installArchive(ctx, op.ID, inst, dst, req.Settings)
	})
	writeJSON(w, 200, map[string]any{"operation_id": op.ID, "server": inst})
}

// handleImportExisting imports (copy/move/link) an existing directory.
func (a *App) handleImportExisting(w http.ResponseWriter, r *http.Request) {
	releaseGate, ok := a.gateOperationCreation(w)
	if !ok {
		return
	}
	defer releaseGate()
	u := currentUser(r)
	var req struct {
		Path        string         `json:"path"`
		DisplayName string         `json:"display_name"`
		Slug        string         `json:"slug"`
		ServerType  string         `json:"server_type"`
		Settings    importSettings `json:"settings"`
		Mode        string         `json:"mode"`         // copy | move | link
		ConfirmLink bool           `json:"confirm_link"` // explicit confirmation for external link
	}
	if err := readJSON(r, &req, 1<<16); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if err := a.validateImportSettings(req.Settings, req.ServerType); err != nil {
		writeErr(w, 400, err)
		return
	}
	src, err := filepath.Abs(filepath.Clean(req.Path))
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	resolved, err := filepath.EvalSymlinks(src)
	if err != nil {
		writeErr(w, 400, errors.New("directory not found or unreadable"))
		return
	}
	st, err := os.Stat(resolved)
	if err != nil || !st.IsDir() {
		writeErr(w, 400, errors.New("path is not a directory"))
		return
	}
	mode := req.Mode
	if mode == "" {
		mode = "copy"
	}
	if mode == "link" && req.ServerType == game.Hytale && req.Settings.Port != "" {
		writeErr(w, 400, errors.New("linked Hytale servers use the port configured in their existing folder"))
		return
	}
	if mode == "link" && !req.ConfirmLink {
		writeErr(w, 400, errors.New("linking an external directory requires explicit confirmation"))
		return
	}
	if mode != "copy" && mode != "move" && mode != "link" {
		writeErr(w, 400, errors.New("unknown directory import mode"))
		return
	}
	if err := protectInternalStorage(a.Home, resolved); err != nil {
		writeErr(w, 400, err)
		return
	}
	if req.ServerType == game.Hytale {
		if err := game.ValidateHytaleInstall(resolved); err != nil {
			writeErr(w, 400, err)
			return
		}
	}
	// Reject a wrong-platform (or incomplete) package before creating a
	// project or copying anything, with the same explicit message a
	// linked import gives. Copy/move used to stage the whole folder and
	// then fail with a generic missing-files error.
	if profile, err := game.Lookup(req.ServerType); err == nil {
		if err := profile.CheckLinkedFiles(resolved); err != nil {
			writeErr(w, 400, err)
			return
		}
	}

	// Client-pack sniff (names only; nothing is executed): refuse
	// CurseForge client packs, client instances and Velocity proxies
	// with the actionable alternative instead of importing a server
	// that can never start.
	if req.ServerType != game.Hytale && req.ServerType != game.Terraria && req.ServerType != game.Bedrock {
		inspection := minecraft.InspectPackDir(resolved)
		if inspection.Refuse {
			writeErr(w, 400, errors.New(inspection.Reason))
			return
		}
		if inspection.Kind == minecraft.PackModrinth {
			writeErr(w, 400, errors.New("this folder is an unpacked Modrinth pack (modrinth.index.json), not an installed server; import the original .mrpack archive as Modded Java and Bonghos will install the server files"))
			return
		}
	}

	// A live server writing into this directory while it is copied, moved or
	// adopted would produce a corrupt world. Refuse rather than adopting or
	// killing a process Bonghos did not start.
	if procs := minecraft.FindRunningJavaIn(resolved); len(procs) > 0 {
		pids := make([]string, 0, len(procs))
		for _, p := range procs {
			pids = append(pids, strconv.Itoa(p.PID))
		}
		writeErr(w, 409, fmt.Errorf(
			"a Java process is already running in this directory (PID %s); stop that server before importing it",
			strings.Join(pids, ", ")))
		return
	}

	sourceType := "existing-directory"
	if mode == "link" {
		sourceType = "external-directory-link"
	}
	inst, err := a.createProjectForImport(req.DisplayName, req.Slug, sourceType, "", req.ServerType)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	op, err := a.Operations.Create("import-directory", inst.ID, u.ID, map[string]string{
		"mode": mode, "display_name": inst.DisplayName,
	})
	if err != nil {
		_ = a.Instances.Delete(inst.ID)
		writeErr(w, 500, err)
		return
	}
	a.opLog(op.ID, "existing directory source: %s (mode %s)", resolved, mode)
	a.audit(u.ID, u.Username, "server_import_directory", inst.Slug, mode, remoteIP(r))

	go func() {
		// published means the destination tree (or the link) is in place:
		// a later failure keeps a recoverable project. Before that, a
		// failure removes the reservation so the name can be retried and
		// no unusable project is left behind. Source folders are never
		// deleted here; a same-volume move that already transferred the
		// original is published, so its data stays reachable.
		published := false
		fail := func(err error) {
			if !published {
				_ = a.Instances.Delete(inst.ID)
			}
			a.Operations.Finish(op.ID, "failed", err.Error())
		}
		release, err := operations.WaitServerLock(context.Background(), a.Home, inst.ID)
		if err != nil {
			fail(err)
			return
		}
		defer release()
		unlockSource, err := a.lockImportSource(resolved, mode)
		if err != nil {
			fail(err)
			return
		}
		defer unlockSource()
		ctx := context.Background()

		dest := inst.AbsoluteDir(a.Home)
		switch mode {
		case "link":
			unlock, err := operations.WaitRuntimeLock(context.Background(), a.Home, 0, ".link.lock")
			if err != nil {
				fail(err)
				return
			}
			defer unlock()
			inst.ServerDirectory = resolved
			inst.ExternalDirectory = true
			if err := a.checkDirectoryOwnership(inst); err != nil {
				fail(err)
				return
			}
			if err := a.recordMount(inst); err != nil {
				fail(err)
				return
			}
			if err := a.Instances.SetDirectory(inst); err != nil {
				fail(err)
				return
			}
			published = true
		case "move":
			a.Operations.SetStage(op.ID, "moving_to_destination", "Moving directory")
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				fail(err)
				return
			}
			if err := os.Rename(resolved, dest); err != nil {
				// Cross-device: fall back to copy, then leave source intact
				// (never silently delete external data).
				if err := a.stageImport(ctx, resolved, dest); err != nil {
					fail(err)
					return
				}
				a.opLog(op.ID, "cross-filesystem move: copied; original left at %s", resolved)
			}
			published = true
		default: // copy
			a.Operations.SetStage(op.ID, "moving_to_destination", "Copying directory")
			if err := a.stageImport(ctx, resolved, dest); err != nil {
				fail(err)
				return
			}
			published = true
		}
		if err := a.finishInstall(op.ID, inst, req.Settings); err != nil {
			fail(err)
			return
		}
	}()
	writeJSON(w, 200, map[string]any{"operation_id": op.ID, "server": inst})
}

// startArchiveImport carries cancellation through download, unpacking and
// validation, and accounts for the whole operation against the host limit.
// startArchiveImport runs one archive setup job. inst is the unpublished
// reservation owned by the job, or nil when the project is only created
// later (Hytale download); a worker-slot failure removes it so a failed
// or cancelled setup never leaves an unusable project behind.
func (a *App) startArchiveImport(id string, inst *instance.Instance, run func(context.Context)) {
	ctx, cancel := context.WithCancel(context.Background())
	unregister := a.Operations.RegisterCancel(id, cancel)
	go func() {
		defer cancel()
		defer unregister()
		release, err := a.workSlot(ctx)
		if err != nil {
			if inst != nil {
				_ = a.Instances.Delete(inst.ID)
			}
			_ = os.RemoveAll(filepath.Join(a.Home, config.DirUploads, id))
			a.finishArchiveError(ctx, id, err)
			return
		}
		defer release()
		run(ctx)
	}()
}

func (a *App) finishArchiveError(ctx context.Context, id string, err error) {
	if ctx.Err() != nil {
		a.Operations.Finish(id, operations.StageCancelled, "")
		return
	}
	a.Operations.Finish(id, operations.StageFailed, err.Error())
}

// installArchive validates, extracts and installs an archive into the project.
func (a *App) installArchive(ctx context.Context, opID string, inst *instance.Instance, archivePath string, settings importSettings) {
	release, err := operations.WaitServerLock(ctx, a.Home, inst.ID)
	if err != nil {
		_ = a.Instances.Delete(inst.ID)
		a.finishArchiveError(ctx, opID, err)
		return
	}
	defer release()
	published := false
	fail := func(err error) {
		// An unpublished reservation is removed so the name can be
		// retried; a published tree keeps its project for recovery.
		// The operation row survives as a recent failed setup either way.
		if !published {
			_ = a.Instances.Delete(inst.ID)
		}
		a.finishArchiveError(ctx, opID, err)
		if ctx.Err() == nil {
			a.opLog(opID, "import failed: %v", err)
		}
	}
	markPublished := func() { published = true }

	a.Operations.SetStage(opID, "verifying_download", "Detecting archive type")
	format, err := files.DetectFormat(archivePath)
	if err != nil {
		fail(fmt.Errorf("unsupported or corrupted archive: %w", err))
		return
	}
	a.opLog(opID, "archive format: %s", format)
	_ = format

	staging := filepath.Join(a.Home, config.DirStaging, opID)
	if err := os.MkdirAll(staging, 0o700); err != nil {
		fail(err)
		return
	}
	defer files.RemoveTree(staging)

	// Client-pack sniff from the zip central directory only. Pack
	// scripts/installers are never run during inspection or import.
	inspection, isZip := minecraft.InspectZipPack(archivePath, a.Cfg.MaxArchiveFiles)
	if isZip && inst.ServerType != game.Hytale && inst.ServerType != game.Terraria && inst.ServerType != game.Bedrock {
		for _, warning := range inspection.Warnings {
			a.opLog(opID, "pack inspection: %s", warning)
		}
		if inspection.Refuse {
			fail(errors.New(inspection.Reason))
			return
		}
		if inspection.Kind == minecraft.PackModrinth {
			if inst.ServerType != game.ModdedJava {
				fail(errors.New("a Modrinth .mrpack installs as a Modded Java server; choose Minecraft Java Modded and import it again"))
				return
			}
			a.installMrpackArchive(ctx, opID, inst, archivePath, staging, inspection, settings, fail, markPublished)
			return
		}
	}

	a.Operations.SetStage(opID, "extracting", "Extracting archive")
	limits := files.Limits{
		MaxBytes:         a.Cfg.MaxArchiveBytes,
		MaxFiles:         a.Cfg.MaxArchiveFiles,
		FreeSpaceReserve: a.Cfg.FreeSpaceReserveMB << 20,
	}
	lastProg := time.Now()
	if err := files.ExtractContext(ctx, archivePath, staging, limits, func(n int64) {
		if time.Since(lastProg) > time.Second {
			a.Operations.Progress(opID, n, 0)
			lastProg = time.Now()
		}
	}); err != nil {
		fail(fmt.Errorf("extraction failed: %w", err))
		return
	}

	a.Operations.SetStage(opID, "detecting_server_root", "Locating server root")
	p, _ := game.Lookup(inst.ServerType)
	root := p.Root(staging)
	if p.ID != game.Hytale && p.ID != game.Terraria && p.ID != game.Bedrock {
		inspection := minecraft.InspectPackDir(root)
		for _, warning := range inspection.Warnings {
			a.opLog(opID, "pack inspection: %s", warning)
		}
		if inspection.Refuse {
			fail(errors.New(inspection.Reason))
			return
		}
		if inspection.Kind == minecraft.PackModrinth {
			fail(errors.New("this archive contains an unpacked Modrinth pack; import the original .mrpack file as Modded Java instead"))
			return
		}
	}
	if p.ID == game.Hytale {
		if err := game.ValidateHytaleInstall(root); err != nil {
			fail(err)
			return
		}
	}
	if p.ID == game.ModdedJava {
		if found, err := files.FindServerRoot(staging); err == nil {
			root = found
		}
		a.Operations.SetStage(opID, "detecting_startup_script", "Detecting startup script")
		candidates, _ := minecraft.DetectStartupScripts(root, 3)
		if len(candidates) > 0 {
			inst.StartupScript = candidates[0].Path
			inst.Modloader = candidates[0].Modloader
		}
		if inst.StartupScript != "" {
			if jvm, err := minecraft.DetectJVMConfig(root, inst.StartupScript); err == nil && jvm != nil {
				inst.JVMConfigurationSource = jvm.SourceFile
				inst.JVMXms = jvm.Xms
				inst.JVMXmx = jvm.Xmx
			}
		}
	}

	a.publishImportedRoot(ctx, opID, inst, root, settings, fail, markPublished)
}

// publishImportedRoot validates and moves a staged server root into
// its destination, then finishes the install.
func (a *App) publishImportedRoot(ctx context.Context, opID string, inst *instance.Instance,
	root string, settings importSettings, fail func(error), markPublished func()) {
	if err := files.ValidateTree(root); err != nil {
		fail(err)
		return
	}
	// Reject an archive missing its game files while it is still staged:
	// publishing first would retain an unusable project and directory.
	if profile, err := game.Lookup(inst.ServerType); err == nil {
		if err := profile.ValidateInstall(root); err != nil {
			fail(err)
			return
		}
	}
	a.Operations.SetStage(opID, "validating_installation", "Validating destination")
	dest := inst.AbsoluteDir(a.Home)
	if _, err := os.Stat(dest); err == nil {
		entries, _ := os.ReadDir(dest)
		if len(entries) > 0 {
			fail(errors.New("destination already contains files; refusing to overwrite"))
			return
		}
		_ = os.Remove(dest)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		fail(err)
		return
	}
	if err := ctx.Err(); err != nil {
		fail(err)
		return
	}
	a.Operations.SetStage(opID, "moving_to_destination", "Installing server files")
	if err := os.Rename(root, dest); err != nil {
		if err := a.stageImport(ctx, root, dest); err != nil {
			fail(err)
			return
		}
	}
	markPublished()
	if err := a.finishInstall(opID, inst, settings); err != nil {
		fail(err)
		return
	}
}

// installMrpackArchive installs a .mrpack as a Modded Java server:
// server files only (env.server), hash-verified, overrides then
// server-overrides, loader adapter, pack lock manifest.
func (a *App) installMrpackArchive(ctx context.Context, opID string, inst *instance.Instance,
	archivePath, staging string, inspection minecraft.PackInspection,
	settings importSettings, fail func(error), markPublished func()) {
	packDir := filepath.Join(staging, "pack")
	limits := files.Limits{
		MaxBytes: a.Cfg.MaxArchiveBytes, MaxFiles: a.Cfg.MaxArchiveFiles,
		FreeSpaceReserve: a.Cfg.FreeSpaceReserveMB << 20,
	}
	a.Operations.SetStage(opID, "extracting", "Reading Modrinth pack")
	if err := files.ExtractContext(ctx, archivePath, packDir, limits, nil); err != nil {
		fail(fmt.Errorf("extraction failed: %w", err))
		return
	}
	root := filepath.Join(staging, "server")
	lock, err := a.installMrpackInto(ctx, opID, packDir, root, inspection)
	if err != nil {
		fail(err)
		return
	}
	for _, warning := range lock.Warnings {
		a.opLog(opID, "mrpack: %s", warning)
	}
	inst.MinecraftVersion = lock.MinecraftVersion
	inst.Modloader, inst.ModloaderVersion = lock.Loader, lock.LoaderVersion
	inst.VersionConfidence = string(minecraft.ConfidenceConfirmed)
	inst.VersionSource = ".mrpack dependencies"
	if candidates, _ := minecraft.DetectStartupScripts(root, 3); len(candidates) > 0 {
		for _, candidate := range candidates {
			if candidate.Path == "run.sh" || candidate.Path == "run.bat" {
				inst.StartupScript = candidate.Path
				break
			}
		}
		if inst.StartupScript == "" {
			inst.StartupScript = candidates[0].Path
		}
	}
	if jvm, err := minecraft.DetectJVMConfig(root, inst.StartupScript); err == nil && jvm != nil {
		inst.JVMConfigurationSource, inst.JVMXms, inst.JVMXmx = jvm.SourceFile, jvm.Xms, jvm.Xmx
	}
	if major, known := minecraft.RequiredJavaForMinecraft(lock.MinecraftVersion); known {
		inst.JavaSelection = fmt.Sprintf("java-%d", major)
	}
	a.publishImportedRoot(ctx, opID, inst, root, settings, fail, markPublished)
}

// finishInstall finalizes a published server tree. It returns errors to
// the caller, which owns operation finishing and cleanup decisions: a
// published tree is retained for recovery, an unpublished reservation
// is removed by the caller.
func (a *App) finishInstall(opID string, inst *instance.Instance, overrides ...importSettings) error {
	dir := inst.AbsoluteDir(a.Home)
	p, _ := game.Lookup(inst.ServerType)
	var settings importSettings
	if len(overrides) > 0 {
		settings = overrides[0]
	}
	if inst.ExternalDirectory {
		// A linked source folder is used in place and is never written
		// to at import time, EULA acceptance and property overrides
		// included. The owner can change them later in Configuration.
		settings.AcceptEULA = false
		settings.MOTD, settings.Port, settings.MaxPlayers = "", "", ""
	}
	if p.MinecraftJava {
		wroteEULA, err := settings.apply(dir)
		if wroteEULA {
			if op, opErr := a.Operations.Get(opID); opErr == nil && op.CreatedBy != 0 {
				if user, userErr := a.Auth.UserByID(op.CreatedBy); userErr == nil {
					a.auditServer(inst.ID, user.ID, user.Username, "eula_accepted", inst.Slug, "import", "")
				}
			}
		}
		if err != nil {
			return fmt.Errorf("could not apply server settings: %w", err)
		}
	}
	if inst.ServerType == game.ModdedJava && inst.StartupScript == "" {
		if cands, _ := minecraft.DetectStartupScripts(dir, 3); len(cands) > 0 {
			inst.StartupScript = cands[0].Path
			inst.Modloader = cands[0].Modloader
		}
	}
	if inst.ServerType == game.ModdedJava {
		a.fillModpackVersions(inst)
	}
	if p.ID != game.ModdedJava {
		if err := p.Prepare(dir); err != nil {
			return err
		}
	}
	if p.ID == game.Hytale {
		if settings.Port != "" {
			if err := minecraft.WritePropertyFile(dir, "hytale-network.properties", "port", settings.Port); err != nil {
				return fmt.Errorf("could not save the Hytale UDP port: %w", err)
			}
		}
		if settings.JavaSelection != "" && settings.JavaSelection != "auto" {
			inst.JavaSelection = settings.JavaSelection
		} else if inst.JavaSelection == "auto" || inst.JavaSelection == "" {
			if _, err := minecraft.ResolveJavaAtLeast(25); err != nil {
				if java := a.hytaleJavaInstallations(); len(java) > 0 {
					inst.JavaSelection = java[0].Path
				}
			}
		}
	}
	if err := a.Instances.Update(inst); err != nil {
		return err
	}
	a.reportInstalled(opID, inst)
	return nil
}

func (a *App) fillModpackVersions(inst *instance.Instance) {
	if inst.ServerType != game.ModdedJava || (inst.MinecraftVersion != "" && inst.ModloaderVersion != "") {
		return
	}
	pack := minecraft.DetectModpackMetadata(inst.AbsoluteDir(a.Home), inst.StartupScript, inst.Modloader)
	if inst.MinecraftVersion == "" {
		inst.MinecraftVersion = pack.MinecraftVersion
		inst.VersionConfidence = string(pack.Confidence)
		inst.VersionSource = "modpack metadata"
	}
	if inst.ModloaderVersion == "" {
		inst.Modloader = pack.Modloader
		inst.ModloaderVersion = pack.ModloaderVersion
	}
}

func (a *App) reportInstalled(opID string, inst *instance.Instance) {
	// Select as active if nothing is active yet.
	_ = a.Instances.SetDefaultIfEmpty(inst.ID)
	a.Operations.SetStage(opID, "completed", "Ready")
	a.Operations.Finish(opID, "completed", "")
	a.Hub.Broadcast("servers", "installed", viewerInstance(inst))
}

// opLog appends to a protected per-operation log file.
func (a *App) opLog(opID, format string, args ...any) {
	p := filepath.Join(a.Home, config.DirOpLogs, opID+".log")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "[%s] ", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(f, format+"\n", args...)
}

func copyFileProgress(ctx context.Context, src, dst string, maxBytes, reserve int64, progress func(done, total int64)) error {
	in, err := security.OpenRegular(filepath.Dir(src), filepath.Base(src))
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	mode := os.FileMode(0o600)
	if info, err := os.Stat(dst); err == nil {
		mode &= info.Mode().Perm()
		_ = os.Chmod(dst, mode|0o200)
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer out.Close()
	_ = out.Chmod(mode)
	if progress != nil {
		progress(0, st.Size())
	}
	buf := make([]byte, 1<<20)
	var done int64
	last := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, rerr := in.Read(buf)
		if n > 0 {
			if maxBytes > 0 && int64(n) > maxBytes-done {
				return errors.New("archive exceeds the configured maximum size")
			}
			if err := files.CheckSpace(filepath.Dir(dst), int64(n), reserve); err != nil {
				return err
			}
			if _, werr := out.Write(buf[:n]); werr != nil {
				return werr
			}
			done += int64(n)
			if progress != nil && time.Since(last) > 500*time.Millisecond {
				progress(done, st.Size())
				last = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if err := out.Close(); err != nil {
		return err
	}
	if progress != nil {
		progress(done, st.Size())
	}
	return nil
}

// ---------------------------------------------------------------------------
// operations
// ---------------------------------------------------------------------------

func (a *App) handleOperationList(w http.ResponseWriter, r *http.Request) {
	activeOnly := r.URL.Query().Get("active") == "true"
	var id int64
	if r.PathValue("serverID") != "" {
		id = a.requestServerID(r)
	}
	u := currentUser(r)
	canManage := a.hasPermission(u.Role, authorization.PermImportManage)
	var ops []*operations.Operation
	var err error
	if r.URL.Query().Get("recent_failed") == "true" && id == 0 {
		ops, err = a.Operations.ListRecentFailedSetup(u.ID, canManage)
	} else {
		ops, err = a.Operations.ListForViewer(id, activeOnly, u.ID, canManage)
	}
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	out := make([]operations.Operation, 0, len(ops))
	for _, op := range ops {
		out = append(out, op.ForViewer(canManage))
	}
	writeJSON(w, 200, out)
}

func (a *App) handleOperationCancel(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	if r.PathValue("serverID") != "" {
		op, err := a.Operations.Get(id)
		if err != nil || op.InstanceID != a.requestServerID(r) {
			writeErr(w, 404, errors.New("operation not found for this server"))
			return
		}
	}
	if err := a.Operations.Cancel(id); err != nil {
		writeErr(w, 404, err)
		return
	}
	a.audit(u.ID, u.Username, "import_cancelled", id, "", remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleOperationDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	op, err := a.Operations.Get(id)
	if err != nil || (r.PathValue("serverID") != "" && op.InstanceID != a.requestServerID(r)) {
		writeErr(w, http.StatusNotFound, errors.New("operation not found"))
		return
	}
	var req struct {
		Paused *bool `json:"paused"`
	}
	if err := readJSON(r, &req, 1<<12); err != nil || req.Paused == nil {
		writeErr(w, http.StatusBadRequest, errors.New("specify whether the download should be paused"))
		return
	}
	if err := a.Operations.SetDownloadPaused(id, *req.Paused); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	op, err = a.Operations.Get(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("operation not found"))
		return
	}
	writeJSON(w, http.StatusOK, op.ForViewer(true))
}

// ---------------------------------------------------------------------------
// icons
// ---------------------------------------------------------------------------

func (a *App) handleIconGet(w http.ResponseWriter, r *http.Request) {
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	if err := a.checkStorage(inst); err != nil {
		writeErr(w, 404, errors.New("server icon not found"))
		return
	}
	file, err := security.OpenRegular(inst.AbsoluteDir(a.Home), "server-icon.png")
	if err != nil {
		writeErr(w, 404, errors.New("server icon not found"))
		return
	}
	defer file.Close()
	st, err := file.Stat()
	if err != nil || st.Size() > image.MaxUploadBytes {
		writeErr(w, 404, errors.New("server icon not found"))
		return
	}
	var magic [8]byte
	if _, err := io.ReadFull(file, magic[:]); err != nil || string(magic[:]) != "\x89PNG\r\n\x1a\n" {
		writeErr(w, 404, errors.New("server icon not found"))
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		writeErr(w, 404, errors.New("server icon not found"))
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("ETag", fmt.Sprintf(`"%d-%d-%d"`, st.Size(), st.ModTime().UnixNano(), inst.IconRevision))
	w.Header().Set("Cache-Control", "private, no-cache")
	http.ServeContent(w, r, "server-icon.png", st.ModTime(), file)
}

func (a *App) handleIconUpload(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	release, err := operations.WaitServerLock(r.Context(), a.Home, inst.ID)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer release()
	if err := a.checkStorage(inst); err != nil {
		writeErr(w, 409, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, image.MaxUploadBytes+1<<16)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeErr(w, 400, errors.New("multipart upload expected"))
		return
	}
	f, _, err := r.FormFile("icon")
	if err != nil {
		writeErr(w, 400, errors.New("icon file missing"))
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, image.MaxUploadBytes+1))
	if err != nil || int64(len(data)) > image.MaxUploadBytes {
		writeErr(w, 400, errors.New("icon too large"))
		return
	}
	var crop image.CropSpec
	if cs := r.FormValue("crop"); cs != "" {
		fmt.Sscanf(cs, "%d,%d,%d", &crop.X, &crop.Y, &crop.Size)
	}
	png, err := image.Process(data, crop)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	if err := image.InstallIcon(inst.AbsoluteDir(a.Home), png); err != nil {
		writeErr(w, 500, err)
		return
	}
	inst.IconRevision++
	_ = a.Instances.Update(inst)
	a.audit(u.ID, u.Username, "icon_changed", inst.Slug, "", remoteIP(r))
	writeJSON(w, 200, map[string]any{"icon_revision": inst.IconRevision})
}

func (a *App) handleIconDelete(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	release, err := operations.WaitServerLock(r.Context(), a.Home, inst.ID)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer release()
	if err := a.checkStorage(inst); err != nil {
		writeErr(w, 409, err)
		return
	}
	p := filepath.Join(inst.AbsoluteDir(a.Home), "server-icon.png")
	_ = os.Remove(p)
	inst.IconRevision++
	_ = a.Instances.Update(inst)
	a.audit(u.ID, u.Username, "icon_removed", inst.Slug, "", remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ImportDirectoryCLI copies an existing server directory into Bonghos from the
// command line. It reuses the same validation, locking and detection path as
// the Web UI import, but runs synchronously so the CLI can report the result.
func (a *App) ImportDirectoryCLI(ctx context.Context, displayName, slug, dir, serverType string) (*instance.Instance, error) {
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve %s: %w", dir, err)
	}
	st, err := os.Stat(resolved)
	if err != nil || !st.IsDir() {
		return nil, fmt.Errorf("not a directory: %s", dir)
	}
	unlockSource, err := a.lockImportSource(resolved, "copy")
	if err != nil {
		return nil, err
	}
	defer unlockSource()
	if serverType == game.Hytale {
		if err := game.ValidateHytaleInstall(resolved); err != nil {
			return nil, err
		}
	}
	if profile, err := game.Lookup(serverType); err == nil {
		if err := profile.CheckLinkedFiles(resolved); err != nil {
			return nil, err
		}
	}

	inst, err := a.createProjectForImport(displayName, slug, "existing-directory", "", serverType)
	if err != nil {
		return nil, err
	}
	op, err := a.Operations.Create("import-directory", inst.ID, 0, map[string]string{
		"mode": "copy", "display_name": inst.DisplayName,
	})
	if err != nil {
		_ = a.Instances.Delete(inst.ID)
		return nil, err
	}
	a.opLog(op.ID, "existing directory source: %s (mode copy, via CLI)", resolved)

	release, err := operations.WaitServerLock(ctx, a.Home, inst.ID)
	if err != nil {
		_ = a.Instances.Delete(inst.ID)
		a.Operations.Finish(op.ID, "failed", err.Error())
		return nil, err
	}
	defer release()

	dest := inst.AbsoluteDir(a.Home)
	if entries, _ := os.ReadDir(dest); len(entries) > 0 {
		_ = a.Instances.Delete(inst.ID)
		a.Operations.Finish(op.ID, "failed", "destination already contains files")
		return nil, errors.New("destination already contains files; refusing to overwrite")
	}
	a.Operations.SetStage(op.ID, "moving_to_destination", "Copying directory")
	if err := a.stageImport(ctx, resolved, dest); err != nil {
		_ = a.Instances.Delete(inst.ID)
		a.Operations.Finish(op.ID, "failed", err.Error())
		return nil, err
	}
	if err := a.finishInstall(op.ID, inst); err != nil {
		a.Operations.Finish(op.ID, "failed", err.Error())
		return nil, err
	}
	return a.Instances.ByID(inst.ID)
}

func (a *App) archiveLimits() files.Limits {
	return files.Limits{MaxFiles: a.Cfg.MaxArchiveFiles, MaxBytes: a.Cfg.MaxArchiveBytes, FreeSpaceReserve: a.Cfg.FreeSpaceReserveMB << 20}
}

// Stage on the destination volume so publishing the validated tree is atomic.
func (a *App) stageImport(ctx context.Context, src, dest string) error {
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".bonghos-import-")
	if err != nil {
		return err
	}
	defer files.RemoveTree(tmp)
	staged := filepath.Join(tmp, "project")
	if err := files.StageDirectory(ctx, src, staged, a.archiveLimits(), nil); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if info, err := os.Lstat(dest); err == nil {
		if !info.IsDir() {
			return errors.New("unexpected import destination")
		}
		// Only the empty shell created for this project may be replaced.
		if err := os.Remove(dest); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(staged, dest)
}

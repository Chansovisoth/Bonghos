package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/limits"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/monitoring"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/scheduler"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

// maxTextEditBytes caps in-browser text editing. Larger files are still
// listed and downloadable, they just cannot be opened in the editor.
const maxTextEditBytes = 2 << 20 // 2 MiB

// activeFiles returns a path-jailed file manager for the active project.
func (a *App) activeFiles(r *http.Request) (*files.Manager, *instance.Instance, error) {
	inst, err := a.requestInstance(r)
	if err != nil {
		return nil, nil, err
	}
	if err := a.checkStorage(inst); err != nil {
		return nil, nil, err
	}
	// MaxEditBytes keeps the text editor away from huge or binary files;
	// browsing, download and upload are unaffected.
	return &files.Manager{
		Root:             inst.AbsoluteDir(a.Home),
		MaxEditBytes:     maxTextEditBytes,
		MaxUploadFile:    min(a.Cfg.MaxUploadBytes, 4<<30),
		MaxCopyBytes:     a.Cfg.MaxArchiveBytes,
		FreeSpaceReserve: a.Cfg.FreeSpaceReserveMB << 20,
	}, inst, nil
}

// isOwnerRole reports whether the caller holds the Owner role. Secret
// values are owner-only on every surface, regardless of assignable
// permissions a non-owner role may hold.
func isOwnerRole(r *http.Request) bool {
	return currentUser(r).Role == authorization.RoleOwner
}

// guardSecretPath refuses non-owner access to secret-bearing files so the
// file manager cannot bypass configuration masking. Classification is
// resolved against root: the canonical spelling the manager will open
// and any in-root symlink target, never the raw supplied name alone.
func guardSecretPath(w http.ResponseWriter, r *http.Request, root string, paths ...string) bool {
	if isOwnerRole(r) {
		return true
	}
	for _, path := range paths {
		if security.ResolvedSecretPath(root, path) {
			writeErr(w, http.StatusForbidden, errors.New("this file contains secrets and is owner-only"))
			return false
		}
	}
	return true
}

// guardSecretSubtree refuses non-owner rename/copy/delete of a plain
// directory that contains secret-bearing entries nested inside it
// (data/.env, data/config/...): the parent name alone does not classify,
// but the operation would move, duplicate or destroy the secret. Entries
// classify by project-relative path and by symlink target.
func guardSecretSubtree(w http.ResponseWriter, r *http.Request, fm *files.Manager, paths ...string) bool {
	if isOwnerRole(r) {
		return true
	}
	for _, path := range paths {
		clean := filepath.Clean(strings.TrimPrefix(strings.TrimSpace(path), "/"))
		if clean == "." || !filepath.IsLocal(clean) {
			continue
		}
		if security.ResolvedSecretPath(fm.Root, filepath.ToSlash(clean)) {
			writeErr(w, http.StatusForbidden, errors.New("this folder contains secrets and is owner-only"))
			return false
		}
		found := false
		_ = filepath.Walk(filepath.Join(fm.Root, clean), func(p string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			rel, err := filepath.Rel(fm.Root, p)
			if err == nil && security.ResolvedSecretPath(fm.Root, filepath.ToSlash(rel)) {
				found = true
				return filepath.SkipAll
			}
			return nil
		})
		if found {
			writeErr(w, http.StatusForbidden, errors.New("this folder contains secrets and is owner-only"))
			return false
		}
	}
	return true
}

// secretOpenAllow returns an open-time classifier for non-owners:
// the resolved target, relative to root, must not classify secret.
// Binding classification to the opened target closes the swap race
// between guardSecretPath and the open. Owners pass nil (allow all).
func secretOpenAllow(r *http.Request, root string) func(string) bool {
	if isOwnerRole(r) {
		return nil
	}
	return func(resolved string) bool {
		rootAbs, err := filepath.EvalSymlinks(root)
		if err != nil {
			return false
		}
		rel, err := filepath.Rel(rootAbs, resolved)
		if err != nil || rel == ".." ||
			strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return false
		}
		return !security.IsSecretPath(filepath.ToSlash(rel))
	}
}

// ---------------------------------------------------------------------------
// files
// ---------------------------------------------------------------------------

func (a *App) handleFileList(w http.ResponseWriter, r *http.Request) {
	fm, inst, err := a.activeFiles(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	if q := r.URL.Query().Get("q"); q != "" {
		entries, err := fm.Search(q)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		if !isOwnerRole(r) {
			kept := entries[:0]
			for _, entry := range entries {
				if !security.ResolvedSecretPath(fm.Root, entry.Path) {
					kept = append(kept, entry)
				}
			}
			entries = kept
		}
		writeJSON(w, 200, entries)
		return
	}
	path := r.URL.Query().Get("path")
	if !guardSecretPath(w, r, fm.Root, path) {
		return
	}
	entries, err := fm.List(path)
	// Linked packs may not have a mods directory until first launch or upload.
	if errors.Is(err, os.ErrNotExist) && r.URL.Query().Get("view") == "mods" &&
		inst.ServerType == game.Hytale && (path == "mods" || path == "Server/mods") {
		writeJSON(w, 200, []files.Entry{})
		return
	}
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, entries)
}

// handleFilePath returns the actual filesystem path for a Files breadcrumb.
// It sits behind the same files permission as every other file operation, so
// host paths are never exposed to roles that cannot already browse files.
func (a *App) handleFilePath(w http.ResponseWriter, r *http.Request) {
	root := filepath.Join(a.Home, config.DirServers)
	if r.URL.Query().Get("root") != "servers" {
		fm, _, err := a.activeFiles(r)
		if err != nil {
			writeErr(w, 409, err)
			return
		}
		root = fm.Root
	}
	rel := filepath.Clean(strings.TrimPrefix(strings.TrimSpace(r.URL.Query().Get("path")), "/"))
	if !guardSecretPath(w, r, root, filepath.ToSlash(rel)) {
		return
	}
	if rel != "." && !filepath.IsLocal(rel) {
		writeErr(w, 400, security.ErrPathEscape)
		return
	}
	abs := root
	if rel != "." {
		abs = filepath.Join(root, rel)
	}
	if abs != root && !strings.HasPrefix(abs, root+string(filepath.Separator)) {
		writeErr(w, 400, security.ErrPathEscape)
		return
	}
	writeJSON(w, 200, map[string]string{"path": abs})
}

func (a *App) handleFileRead(w http.ResponseWriter, r *http.Request) {
	fm, _, err := a.activeFiles(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	if !guardSecretPath(w, r, fm.Root, r.URL.Query().Get("path")) {
		return
	}
	content, err := fm.ReadTextChecked(r.URL.Query().Get("path"), secretOpenAllow(r, fm.Root))
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]string{"content": content})
}

func (a *App) handleFileWrite(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	fm, inst, err := a.activeFiles(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := readJSON(r, &req, 16<<20); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if !guardSecretPath(w, r, fm.Root, req.Path) {
		return
	}
	a.filePublishMu.Lock()
	err = fm.WriteText(req.Path, req.Content)
	a.filePublishMu.Unlock()
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	a.audit(u.ID, u.Username, "file_edited", inst.Slug, req.Path, remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleFileMkdir(w http.ResponseWriter, r *http.Request) {
	fm, _, err := a.activeFiles(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if !guardSecretPath(w, r, fm.Root, req.Path) {
		return
	}
	a.filePublishMu.Lock()
	err = fm.Mkdir(req.Path)
	a.filePublishMu.Unlock()
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleFileRename(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	fm, inst, err := a.activeFiles(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	var req struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if !guardSecretPath(w, r, fm.Root, req.From, req.To) ||
		!guardSecretSubtree(w, r, fm, req.From) {
		return
	}
	a.filePublishMu.Lock()
	err = fm.Rename(req.From, req.To)
	a.filePublishMu.Unlock()
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "file_renamed", inst.Slug, req.From+" -> "+req.To, remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleFileCopy(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	fm, inst, err := a.activeFiles(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	var req struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if !guardSecretPath(w, r, fm.Root, req.From, req.To) ||
		!guardSecretSubtree(w, r, fm, req.From) {
		return
	}
	a.filePublishMu.Lock()
	err = fm.CopyChecked(req.From, req.To, secretOpenAllow(r, fm.Root))
	a.filePublishMu.Unlock()
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "file_copied", inst.Slug, req.From+" -> "+req.To, remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleFileDelete(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	fm, inst, err := a.activeFiles(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	var req struct {
		Path    string `json:"path"`
		Confirm bool   `json:"confirm"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil || !req.Confirm {
		writeErr(w, 400, errors.New("deletion requires confirmation"))
		return
	}
	if !guardSecretPath(w, r, fm.Root, req.Path) ||
		!guardSecretSubtree(w, r, fm, req.Path) {
		return
	}
	a.filePublishMu.Lock()
	err = fm.Delete(req.Path)
	a.filePublishMu.Unlock()
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "file_deleted", inst.Slug, req.Path, remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	fm, inst, err := a.activeFiles(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, a.Cfg.MaxUploadBytes)
	mr, err := r.MultipartReader()
	if err != nil {
		writeErr(w, 400, errors.New("multipart upload expected"))
		return
	}
	dir := r.URL.Query().Get("path")
	fm.UploadDirLock = func() func() {
		a.filePublishMu.Lock()
		return a.filePublishMu.Unlock
	}
	// Stage and validate the whole batch before publishing any of
	// it: a later part failing (secret destination, directory
	// destination, interrupted body) must not leave earlier files
	// live with a bare error and no record.
	type stagedFile struct {
		rel    string
		staged *files.StagedUpload
	}
	var batch []stagedFile
	defer func() {
		for _, f := range batch {
			f.staged.Discard()
		}
	}()
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeErr(w, 400, errors.New("file upload interrupted"))
			return
		}
		if part.FormName() != "file" || part.FileName() == "" {
			continue
		}
		if a.Cfg.MaxArchiveFiles > 0 && int64(len(batch)) >= a.Cfg.MaxArchiveFiles {
			writeErr(w, 400, files.ErrTooMany)
			return
		}
		name := filepath.Base(part.FileName())
		rel := filepath.ToSlash(filepath.Join(dir, name))
		if !isOwnerRole(r) && security.ResolvedSecretPath(fm.Root, rel) {
			writeErr(w, http.StatusForbidden, errors.New("this file contains secrets and is owner-only"))
			return
		}
		staged, err := fm.StageUpload(rel, part)
		if err != nil {
			writeErr(w, 400, fmt.Errorf("saving %s: %w", name, err))
			return
		}
		batch = append(batch, stagedFile{rel, staged})
	}
	if len(batch) == 0 {
		writeErr(w, 400, errors.New("no files received"))
		return
	}
	// Revalidate every destination under the file-mutation mutex
	// before the first rename, so a destination changed after
	// staging fails the whole batch instead of half of it. The
	// mutex is released before audit/response I/O so a stalled
	// client cannot block file mutations panel-wide.
	a.filePublishMu.Lock()
	var saved []string
	status := 200
	var payload map[string]any
	for _, f := range batch {
		if err := f.staged.Validate(); err != nil {
			status = 409
			payload = map[string]any{
				"error":   fmt.Sprintf("publishing %s: %v", f.rel, err),
				"saved":   []string{},
				"partial": false,
			}
			break
		}
	}
	if payload == nil {
		for _, f := range batch {
			if err := f.staged.Publish(); err != nil {
				// Publish itself failed partway (destination
				// changed under us): report and audit exactly
				// what committed.
				for _, rest := range batch[len(saved):] {
					rest.staged.Discard()
				}
				status = 409
				payload = map[string]any{
					"error":   fmt.Sprintf("publishing %s: %v", f.rel, err),
					"saved":   saved,
					"partial": len(saved) > 0,
				}
				break
			}
			saved = append(saved, f.rel)
		}
	}
	if payload == nil {
		payload = map[string]any{"saved": saved}
	}
	// Deferred Discard cleans any unpublished staged files;
	// published/discarded ones are no-ops.
	a.filePublishMu.Unlock()
	if len(saved) > 0 {
		a.audit(u.ID, u.Username, "files_uploaded", inst.Slug, strings.Join(saved, ", "), remoteIP(r))
	}
	writeJSON(w, status, payload)
}
func (a *App) handleFileDownload(w http.ResponseWriter, r *http.Request) {
	fm, _, err := a.activeFiles(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	if !guardSecretPath(w, r, fm.Root, r.URL.Query().Get("path")) {
		return
	}
	f, st, err := fm.OpenChecked(r.URL.Query().Get("path"), secretOpenAllow(r, fm.Root))
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Disposition",
		fmt.Sprintf("attachment; filename=%q", filepath.Base(st.Name())))
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}

// handleFilePreview serves viewable media inline for the Files viewer:
// images (including SVG), browser-playable audio, and browser-playable
// video. The frontend has always requested /files/preview, but only
// /files/download existed, so previews 404ed for every game (Minecraft
// server icons still showed via the separate /servers/{id}/icon route).
// Formats browsers cannot reliably play inline (mkv, avi, wmv, ...) stay
// download-only. ServeContent provides range requests, so audio/video can
// seek without downloading the whole file first.
func (a *App) handleFilePreview(w http.ResponseWriter, r *http.Request) {
	fm, _, err := a.activeFiles(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	path := r.URL.Query().Get("path")
	if !guardSecretPath(w, r, fm.Root, path) {
		return
	}
	contentTypes := map[string]string{
		".avif": "image/avif",
		".bmp":  "image/bmp",
		".gif":  "image/gif",
		".ico":  "image/x-icon",
		".jpeg": "image/jpeg",
		".jpg":  "image/jpeg",
		".png":  "image/png",
		".svg":  "image/svg+xml",
		".webp": "image/webp",
		".aac":  "audio/aac",
		".flac": "audio/flac",
		".m4a":  "audio/mp4",
		".mp3":  "audio/mpeg",
		".oga":  "audio/ogg",
		".ogg":  "audio/ogg",
		".opus": "audio/opus",
		".wav":  "audio/wav",
		".m4v":  "video/mp4",
		".mov":  "video/quicktime",
		".mp4":  "video/mp4",
		".ogv":  "video/ogg",
		".webm": "video/webm",
	}
	contentType, ok := contentTypes[strings.ToLower(filepath.Ext(path))]
	if !ok {
		writeErr(w, 400, errors.New("only image, audio, and video files can be previewed"))
		return
	}
	f, st, err := fm.OpenChecked(path, secretOpenAllow(r, fm.Root))
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition",
		fmt.Sprintf("inline; filename=%q", filepath.Base(st.Name())))
	w.Header().Set("Cache-Control", "private, no-cache")
	if contentType == "image/svg+xml" {
		// SVG is active content: rendered through an <img> it cannot run
		// script, but navigating straight to this URL would load it as a
		// same-origin document. A sandboxed CSP with no script source makes
		// that inert while inline styles and embedded data: images still
		// render. Global nosniff keeps the declared type authoritative.
		w.Header().Set("Content-Security-Policy",
			"default-src 'none'; style-src 'unsafe-inline'; img-src data:; sandbox")
	}
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}

// ---------------------------------------------------------------------------
// configuration
// ---------------------------------------------------------------------------

// Hytale owns this file. Only expose whether a local token is configured,
// never the credential or a claim that the public listing is approved.
func hytaleDiscoveryConfigured(root, configurationPath string) *bool {
	path := filepath.Join(filepath.Dir(configurationPath), "mods", "Hytale_DiscoveryModule", "DiscoveryModule.json")
	data, err := security.ReadRegular(root, path, 64<<10)
	configured := false
	if errors.Is(err, os.ErrNotExist) {
		return &configured
	}
	var cfg struct{ DiscoveryToken string }
	if err != nil || json.Unmarshal(data, &cfg) != nil {
		return nil
	}
	configured = strings.TrimSpace(cfg.DiscoveryToken) != ""
	return &configured
}

func (a *App) handleConfigGet(w http.ResponseWriter, r *http.Request) {
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	dir := inst.AbsoluteDir(a.Home)
	p, _ := game.Lookup(inst.ServerType)
	configurationPath := p.ConfigurationPath(dir)
	var discovery *bool
	if p.ID == game.Hytale {
		discovery = hytaleDiscoveryConfigured(dir, configurationPath)
	}
	// Recheck a command without rediscovering Java or reloading the editor.
	if r.URL.Query().Get("view") == "discovery" {
		if p.ID != game.Hytale {
			writeErr(w, 400, errors.New("server discovery requires Hytale"))
			return
		}
		state, _ := a.RunnerFor(inst.ID).State()
		writeJSON(w, 200, map[string]any{"discovery_configured": discovery, "state": state})
		return
	}
	props, settingsErr := game.ReadSettings(dir, p)
	var jvm *minecraft.JVMConfig
	var scripts []minecraft.StartupCandidate
	if p.ID == game.ModdedJava {
		if inst.StartupScript != "" {
			jvm, _ = minecraft.DetectJVMConfig(dir, inst.StartupScript)
		}
		scripts, _ = minecraft.DetectStartupScripts(dir, 3)
	}
	var java []minecraft.JavaInstall
	if p.ID == game.Hytale {
		java = a.hytaleJavaInstallations()
	} else if p.Java {
		java = minecraft.DiscoverJava()
	}
	var configurationFiles []string
	if p.ID == game.Terraria {
		configurationFiles = []string{configurationPath}
		if ban, err := game.TerrariaBanlist(dir, props); err == nil && ban != configurationPath {
			configurationFiles = append(configurationFiles, ban)
		}
	}
	if p.ID == game.Hytale {
		for _, name := range []string{"config.json", "whitelist.json", "permissions.json", "bans.json"} {
			path := filepath.Join(filepath.Dir(configurationPath), name)
			if stat, err := os.Lstat(filepath.Join(dir, path)); err == nil && stat.Mode().IsRegular() {
				configurationFiles = append(configurationFiles, filepath.ToSlash(path))
			}
		}
		if stat, err := os.Lstat(filepath.Join(dir, "hytale-network.properties")); err == nil && stat.Mode().IsRegular() {
			configurationFiles = append(configurationFiles, "hytale-network.properties")
		}
		configurationFiles = append(configurationFiles, hytaleWorldConfigFiles(dir, configurationPath)...)
	}
	// Secret values are masked for everyone by default; the owner
	// reveals them through the audited secrets endpoint.
	if p.MinecraftJava || p.ID == game.Bedrock {
		// Fill (and drift-check) the version before capabilities and
		// minecraft_version are read into the response below.
		a.fillServerVersions(inst)
	}
	maskedProps, secretKeys := security.MaskProperties(props)
	response := map[string]any{
		"instance": inst, "properties": maskedProps, "jvm": jvm, "scripts": scripts,
		"secret_keys": secretKeys, "minecraft_version": inst.MinecraftVersion,
		"capabilities": game.MinecraftCapabilities(inst.ServerType, inst.MinecraftVersion, props),
		"java":         java, "has_java": p.Java, "has_eula": p.MinecraftJava, "eula": a.eulaAccepted(inst),
		"game": p.Name, "configuration_path": configurationPath, "configuration_files": configurationFiles,
		"list_command": p.List, "save_command": p.Save,
		"limits": a.limitsViewFor(inst),
	}
	if p.MinecraftJava || p.ID == game.Bedrock {
		response["editor_fields"] = game.EditorFields(inst.ServerType, inst.MinecraftVersion, props)
		response["world_exists"] = game.WorldExists(dir, inst.ServerType, props)
		response["locked_keys"] = game.LockedEditorKeys(inst.ServerType)
		response["gamerules"] = a.gameRuleStates(inst)
		response["version_confidence"] = inst.VersionConfidence
		response["version_source"] = inst.VersionSource
		response["version_drift"] = inst.VersionDrift
	}
	if p.ID == game.Bedrock {
		response["bedrock_allowlist"] = minecraft.ReadBedrockAllowlist(dir)
		response["bedrock_permissions"] = minecraft.ReadBedrockPermissions(dir)
		response["bedrock_network"] = game.BedrockNetworkPolicy(inst.MinecraftVersion, props)
		response["bedrock_packs"] = minecraft.ReadBedrockPacks(dir)
		response["bedrock_scale_presets"] = minecraft.BedrockScalePresets()
		response["bedrock_scale_current"] = minecraft.CurrentBedrockScalePreset(dir)
	}
	if p.ID == game.PaperJava {
		if lock, ok := readPaperLock(dir); ok {
			response["paper"] = map[string]any{
				"build": lock.Build, "channel": lock.Channel, "sha256": lock.SHA256,
				"minecraft_version": lock.MinecraftVersion,
				"note":              "Pinned Paper build, SHA-256 verified. Edit Paper YAML in Files; plugins are jars in plugins/.",
			}
		} else {
			response["paper"] = map[string]any{
				"note": "No Bonghos Paper pin found (imported server). Plugins are jars in plugins/; Paper YAML is edited in Files. Official updates pin and SHA-256 verify the next stable build.",
			}
		}
	}
	if p.ID == game.ModdedJava || p.ID == game.PaperJava {
		if major, known := minecraft.RequiredJavaForMinecraft(inst.MinecraftVersion); known {
			response["java_requirement"] = map[string]any{
				"state": "supported", "major": major, "minecraft_version": inst.MinecraftVersion,
				"note": fmt.Sprintf("Automatic uses Java %d for Minecraft %s. An explicit selection below is preserved.", major, inst.MinecraftVersion),
			}
		} else {
			response["java_requirement"] = map[string]any{
				"state": "unknown", "minecraft_version": inst.MinecraftVersion,
				"note": "Minecraft version unknown: Automatic will not guess a Java version. Select a Java installation manually below.",
			}
		}
	}
	if p.ID == game.Hytale {
		response["discovery_configured"] = discovery
		response["mods_path"] = filepath.ToSlash(filepath.Join(filepath.Dir(configurationPath), "mods"))
	} else if p.ID == game.Terraria {
		worlds := game.TerrariaWorlds(dir)
		response["world_files"] = worlds
		if props != nil {
			props["worldevil"] = game.TerrariaSeedEvil(props["seed"])
			// Special seeds live in the seed bitmask; legacy seed_* keys
			// still count until the next seed-related save migrates them.
			special := game.TerrariaSeedSpecial(props["seed"])
			for key, bit := range game.TerrariaSpecialSeeds {
				if props[key] == "1" || special&bit != 0 {
					props[key] = "1"
				} else {
					props[key] = "0"
				}
			}
			if info, err := os.Stat(filepath.Join(dir, props["world"])); err == nil && info.Mode().IsRegular() {
				response["terraria_world_exists"] = true
			}
		}
		// Match first-start behavior for linked directories without a config.
		if errors.Is(settingsErr, os.ErrNotExist) {
			if len(worlds) > 0 {
				props["world"] = worlds[0]
			} else {
				props["autocreate"] = "1"
			}
		}
	}
	// Re-mask after game-specific synthetic keys were added above.
	maskedProps, secretKeys = security.MaskProperties(props)
	response["properties"] = maskedProps
	response["secret_keys"] = secretKeys
	writeJSON(w, 200, response)
}

// handleConfigSecrets reveals secret property values to the Owner only.
// Every reveal is audited; non-owner roles never receive the values.
func (a *App) handleConfigSecrets(w http.ResponseWriter, r *http.Request) {
	if !isOwnerRole(r) {
		writeErr(w, http.StatusForbidden, errors.New("secret values are owner-only"))
		return
	}
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	p, _ := game.Lookup(inst.ServerType)
	props, _ := game.ReadSettings(inst.AbsoluteDir(a.Home), p)
	secrets := map[string]string{}
	for key, value := range props {
		if security.IsSecretKey(key) {
			secrets[key] = value
		}
	}
	u := currentUser(r)
	a.auditServer(inst.ID, u.ID, u.Username, "secret_revealed", inst.Slug, "", remoteIP(r))
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, 200, map[string]any{"secrets": secrets})
}

// hytaleWorldConfigFiles lists per-world config.json files under
// universe/worlds/<world>/ in the active runtime directory, so common
// gameplay fields (PvP, fall damage, NPC spawning) can be edited in the
// Configuration form instead of only in the file editor.
func hytaleWorldConfigFiles(dir, configurationPath string) []string {
	runtimeDir := filepath.Dir(configurationPath)
	worldsDir := filepath.Join(dir, runtimeDir, "universe", "worlds")
	entries, err := os.ReadDir(worldsDir)
	if err != nil {
		return nil
	}
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() || len(files) >= 32 {
			continue
		}
		path := filepath.Join(runtimeDir, "universe", "worlds", entry.Name(), "config.json")
		if stat, err := os.Lstat(filepath.Join(dir, path)); err == nil && stat.Mode().IsRegular() {
			files = append(files, filepath.ToSlash(path))
		}
	}
	slices.Sort(files)
	return files
}

func (a *App) handleConfigJVM(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	var req struct {
		Xms string `json:"xms"`
		Xmx string `json:"xmx"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	memT, _ := monitoring.HostMemory()
	if err := minecraft.ValidateMemory(req.Xms, req.Xmx, memT); err != nil {
		writeErr(w, 400, err)
		return
	}
	p, _ := game.Lookup(inst.ServerType)
	if !p.Java {
		writeErr(w, 409, errors.New("this server does not use Java"))
		return
	}
	// Heap cross-validation, other direction: a RAM target/hard limit
	// must stay above -Xmx plus non-heap overhead.
	if lim := limits.Get(a.DB, inst.ID); lim.RAMMode != "unrestricted" {
		if xmx, err := minecraft.ParseMemoryBytes(req.Xmx); err == nil && xmx > 0 {
			if lim.RAMMB<<20 <= xmx+limits.HeapOverheadBytes(xmx) {
				writeErr(w, 400, fmt.Errorf("RAM %s limit %d MiB must exceed Java -Xmx (%d MiB) plus non-heap overhead; raise the limit in Resource limits or lower -Xmx", lim.RAMMode, lim.RAMMB, xmx>>20))
				return
			}
		}
	}
	if p.ID == game.ModdedJava {
		if err := a.applyJVMMemory(inst, req.Xms, req.Xmx); err != nil {
			writeErr(w, 400, err)
			return
		}
	}
	inst.JVMXms, inst.JVMXmx = req.Xms, req.Xmx
	if err := a.Instances.Update(inst); err != nil {
		writeErr(w, 500, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "jvm_updated", inst.Slug, fmt.Sprintf("Xms=%s Xmx=%s", req.Xms, req.Xmx), remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true, "restart_required": true})
}

func (a *App) handleConfigStartup(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	var req struct {
		Script string `json:"script"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	rel := filepath.ToSlash(filepath.Clean(req.Script))
	if strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		writeErr(w, 400, errors.New("startup script must be inside the project"))
		return
	}
	inst.StartupScript = rel
	if err := a.Instances.Update(inst); err != nil {
		writeErr(w, 500, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "startup_script_selected", inst.Slug, rel, remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleConfigProperty(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	var req struct {
		Key        string            `json:"key"`
		Value      string            `json:"value"`
		Properties map[string]string `json:"properties"`
	}
	if err := readJSON(r, &req, 1<<16); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if inst.ServerType == game.Terraria {
		if req.Key != "" {
			req.Properties = map[string]string{req.Key: req.Value}
		}
		if len(req.Properties) == 0 {
			writeErr(w, 400, errors.New("select a Terraria setting to change"))
			return
		}
		// serverRoute holds the per-server write lock for this submission.
		if err := game.WriteTerrariaSettings(inst.AbsoluteDir(a.Home), req.Properties); err != nil {
			writeErr(w, 400, err)
			return
		}
		req.Key = "serverconfig.txt"
	} else {
		profile, _ := game.Lookup(inst.ServerType)
		current, _ := game.ReadSettings(inst.AbsoluteDir(a.Home), profile)
		if current[req.Key] != req.Value && game.WorldExists(inst.AbsoluteDir(a.Home), inst.ServerType, current) {
			for _, locked := range game.LockedEditorKeys(inst.ServerType) {
				if locked == req.Key {
					writeErr(w, 409, errors.New(req.Key+" is locked: it was fixed when the world was created. Create a new world (or reset this one) to change it."))
					return
				}
			}
		}
		if err := game.ValidateEditorPropertyForVersion(inst.ServerType, req.Key, req.Value,
			u.Role == authorization.RoleOwner, inst.MinecraftVersion, current); err != nil {
			writeErr(w, 400, err)
			return
		}
		if inst.ServerType == game.Bedrock {
			// Owner-lockout guards: BDS refuses to start with an
			// allowlist but no online authentication, and enabling
			// an empty allowlist locks every player out.
			boolEq := func(v, want string) bool {
				return strings.EqualFold(strings.TrimSpace(v), want)
			}
			allowList := current["allow-list"]
			onlineMode := current["online-mode"]
			if req.Key == "allow-list" {
				allowList = req.Value
			}
			if req.Key == "online-mode" {
				onlineMode = req.Value
			}
			if boolEq(allowList, "true") && boolEq(onlineMode, "false") &&
				(req.Key == "allow-list" || req.Key == "online-mode") &&
				current[req.Key] != req.Value {
				writeErr(w, 409, errors.New("Bedrock Dedicated Server refuses to start with allow-list=true and online-mode=false. Turn the allowlist off first, or keep online-mode on"))
				return
			}
			if req.Key == "allow-list" && boolEq(req.Value, "true") && !boolEq(current["allow-list"], "true") &&
				minecraft.ReadBedrockAllowlist(inst.AbsoluteDir(a.Home)).Count == 0 {
				writeErr(w, 409, errors.New("the allowlist is empty: enabling it now would lock everyone out. Add the first player in Players first, then enable it"))
				return
			}
		}
		writeErr2 := error(nil)
		if inst.ServerType == game.Bedrock && req.Key == "transport" && req.Value == "" {
			// Unknown means not set: remove the key, never write an
			// empty value whose BDS semantics are unestablished.
			writeErr2 = minecraft.DeletePropertyEdition(inst.AbsoluteDir(a.Home), profile.Edition(), req.Key)
		} else {
			writeErr2 = minecraft.WritePropertyEdition(inst.AbsoluteDir(a.Home), profile.Edition(), req.Key, req.Value)
		}
		if err := writeErr2; err != nil {
			writeErr(w, 400, err)
			return
		}
		if inst.ServerType == game.Bedrock && (req.Key == "level-name" || req.Key == "level-seed") &&
			current[req.Key] != req.Value {
			a.auditServer(inst.ID, u.ID, u.Username, "property_updated", inst.Slug, req.Key, remoteIP(r))
			writeJSON(w, 200, map[string]any{"ok": true, "restart_required": true,
				"warning": "level-name and level-seed are creation settings: changing level-name points the server at a different world folder, and level-seed only affects newly generated worlds. Back up before changing them."})
			return
		}
		// Disabling the whitelist opens the server to anyone who can
		// reach it; say so in the response and the audit trail.
		if (req.Key == "white-list" || req.Key == "allow-list") &&
			strings.EqualFold(strings.TrimSpace(req.Value), "false") &&
			!strings.EqualFold(strings.TrimSpace(current[req.Key]), "false") {
			a.auditServer(inst.ID, u.ID, u.Username, "whitelist_disabled", inst.Slug, req.Key, remoteIP(r))
			writeJSON(w, 200, map[string]any{"ok": true, "restart_required": true,
				"warning": "Whitelist disabled: anyone who can reach this server can join."})
			return
		}
	}
	a.auditServer(inst.ID, u.ID, u.Username, "property_updated", inst.Slug, req.Key, remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true, "restart_required": true})
}

func (a *App) eulaAccepted(inst *instance.Instance) bool {
	p, _ := game.Lookup(inst.ServerType)
	if !p.MinecraftJava {
		return true
	}
	if err := a.checkStorage(inst); err != nil {
		return false
	}
	fm := &files.Manager{Root: inst.AbsoluteDir(a.Home), MaxEditBytes: maxTextEditBytes}
	content, err := fm.ReadText("eula.txt")
	return err == nil && containsEulaTrue(content)
}

func (a *App) handleConfigEULA(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	var req struct {
		Accept bool `json:"accept"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil || !req.Accept {
		writeErr(w, 400, errors.New("EULA acceptance must be explicit"))
		return
	}
	fm := &files.Manager{Root: inst.AbsoluteDir(a.Home)}
	content := "# Accepted via Bonghos by " + u.Username + " at " + time.Now().UTC().Format(time.RFC3339) + "\neula=true\n"
	if err := fm.WriteText("eula.txt", content); err != nil {
		writeErr(w, 500, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "eula_accepted", inst.Slug, "", remoteIP(r))
	a.broadcastStatus(inst.ID)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleJavaList(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("server_type") == game.Hytale {
		writeJSON(w, 200, a.hytaleJavaInstallations())
		return
	}
	writeJSON(w, 200, minecraft.DiscoverJava())
}

func (a *App) hytaleJavaInstallations() []minecraft.JavaInstall {
	installs := make([]minecraft.JavaInstall, 0)
	for _, java := range minecraft.DiscoverJava() {
		if major, err := strconv.Atoi(java.Version); err == nil && major >= 25 {
			installs = append(installs, java)
		}
	}
	return installs
}

// ---------------------------------------------------------------------------
// backups
// ---------------------------------------------------------------------------

func (a *App) handleBackupList(w http.ResponseWriter, r *http.Request) {
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	list, err := a.Backups.List(inst.ID)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	if r.URL.Query().Get("view") == "details" {
		types := []backup.Type{}
		if a.checkStorage(inst) == nil {
			types = a.Backups.AvailableTypes(inst)
		}
		writeJSON(w, 200, map[string]any{"backups": list, "available_types": types})
		return
	}
	writeJSON(w, 200, list)
}

type backupProgress struct {
	ID         string `json:"id"`
	InstanceID int64  `json:"instance_id"`
	Kind       string `json:"kind"`
	Stage      string `json:"stage"`
	Bytes      int64  `json:"bytes_processed"`
	Total      int64  `json:"total_bytes"`
}

// handleBackupsStorage reports where backup archives live. Backups are
// always inside the Bonghos home, so they count toward its size.
func (a *App) handleBackupsStorage(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{
		"path":                     filepath.Join(a.Home, config.DirBackups),
		"external":                 false,
		"included_in_bonghos_size": true,
	})
}

func (a *App) handleBackupProgress(w http.ResponseWriter, _ *http.Request) {
	current := []backupProgress{}
	a.backupProgress.Range(func(_, value any) bool {
		current = append(current, value.(backupProgress))
		return true
	})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, current)
}

func parseBackupType(value string) (backup.Type, error) {
	switch value {
	case "world", string(backup.TypeWorld):
		return backup.TypeWorld, nil
	case "full", string(backup.TypeFull):
		return backup.TypeFull, nil
	case "configuration", string(backup.TypeConfig):
		return backup.TypeConfig, nil
	default:
		return "", errors.New("type must be world, full or configuration")
	}
}

func (a *App) handleBackupPreview(w http.ResponseWriter, r *http.Request) {
	kind, err := parseBackupType(r.URL.Query().Get("type"))
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	inst, err := a.requestInstance(r)
	if err == nil {
		err = a.checkStorage(inst)
	}
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	preview, err := a.Backups.Preview(inst, kind)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	writeJSON(w, 200, preview)
}

// runBackup executes the online/offline backup workflow.
func (a *App) runBackup(ctx context.Context, inst *instance.Instance, t backup.Type, mode, trigger string, by int64) (*backup.Record, error) {
	release, err := operations.WaitServerLock(ctx, a.Home, inst.ID)
	if err != nil {
		return nil, err
	}
	defer release()
	return a.runBackupLocked(ctx, inst, t, trigger, by, false)
}

func (a *App) pauseJavaSaves(runner *Runner) (func(), error) {
	const saveOn = "save-on"
	marker := config.ServerRuntimePath(a.Home, runner.id, ".resume-save")
	if err := config.AtomicWrite(marker, []byte(saveOn), 0o600); err != nil {
		return nil, err
	}
	resume := func() {
		if err := runner.request("command", saveOn, "Automatic saving is now enabled", 47*time.Second); err == nil {
			_ = os.Remove(marker)
		}
	}
	if err := runner.request("command", "save-off", "Automatic saving is now disabled", 47*time.Second); err != nil {
		resume()
		return nil, err
	}
	if err := runner.request("command", "save-all flush", "Saved the game", 47*time.Second); err != nil {
		resume()
		return nil, err
	}
	return resume, nil
}

// runBackupLocked performs a backup assuming the caller already holds the
// operation lock. Restore uses this for its emergency pre-restore copy, which
// happens inside the restore lock and must not try to take a second one.
func (a *App) runBackupLocked(ctx context.Context, inst *instance.Instance, t backup.Type, trigger string, by int64, alreadyOffline bool) (*backup.Record, error) {
	return a.runBackupLockedWithProgress(ctx, inst, t, trigger, by, alreadyOffline, nil)
}

func (a *App) runBackupLockedWithProgress(ctx context.Context, inst *instance.Instance, t backup.Type, trigger string, by int64, alreadyOffline bool, progress func(string, int64, int64)) (*backup.Record, error) {
	updateProgress := func(stage string, done, total int64) {
		a.backupProgress.Store(inst.ID, backupProgress{
			ID: "backup-" + strconv.FormatInt(inst.ID, 10), InstanceID: inst.ID,
			Kind: "backup", Stage: stage, Bytes: done, Total: total,
		})
	}
	updateProgress("preparing_backup", 0, 0)
	defer a.backupProgress.Delete(inst.ID)
	if !alreadyOffline {
		// Online backups never take the offline lock, so register
		// explicitly: lifecycle admission must see them too. When
		// alreadyOffline, the caller's lockOffline registration
		// already covers this backup.
		workflow, err := a.registerWorkflow()
		if err != nil {
			return nil, err
		}
		defer workflow()
	}

	if err := a.checkStorage(inst); err != nil {
		return nil, err
	}
	slot, err := a.workSlot(ctx)
	if err != nil {
		return nil, err
	}
	defer slot()
	if a.Cfg.FreeSpaceReserveMB > 0 {
		if total, free := monitoring.DiskUsage(filepath.Join(a.Home, config.DirBackups)); total > 0 && free < (a.Cfg.FreeSpaceReserveMB<<20) {
			return nil, errors.New("backup would exceed the host's free disk space reserve")
		}
	}
	runner := a.RunnerFor(inst.ID)
	state, before := runner.State()
	online := runtimeOnline(state)
	if !online && !alreadyOffline {
		offline, err := a.lockOffline(inst.ID)
		if err != nil {
			return nil, err
		}
		defer offline()
	}
	if online && state != "running" {
		return nil, errors.New("wait for the server to finish its lifecycle operation before taking a backup")
	}
	manager := *a.Backups
	mode := "offline"
	if state == "running" {
		p, _ := runner.profile()
		if p.ID == game.Hytale {
			if t != backup.TypeConfig {
				if before == nil || !before.HytaleBackups {
					return nil, errHytaleBackupSupervisor
				}
				snapshot, cleanup, err := a.hytaleSnapshot(ctx, runner, inst)
				if err != nil {
					return nil, err
				}
				defer cleanup()
				manager.HytaleSnapshot = snapshot
			}
		} else if p.MinecraftJava {
			resume, err := a.pauseJavaSaves(runner)
			if err != nil {
				return nil, err
			}
			defer resume()
		} else if p.ID == game.Bedrock {
			// Save-hold hot backup: world/full snapshot the world
			// through save hold/query with truncated copies and
			// always resume; config scope has no world files and
			// can be read live.
			if t != backup.TypeConfig {
				updateProgress("save_hold", 0, 0)
				snapshot, cleanup, err := a.bedrockHotSnapshot(ctx, runner, inst)
				if err != nil {
					return nil, err
				}
				defer cleanup()
				manager.BedrockSnapshot = snapshot
			}
		} else {
			return nil, errors.New("stop this game server before making a consistent backup")
		}
		mode = "online"
	}
	rec, err := manager.CreateChecked(ctx, inst, t, mode, trigger, by, nil, nil,
		func(stage string, done, total int64) {
			if progress != nil {
				progress(stage, done, total)
			}
			updateProgress(stage, done, total)
		}, func() error {
			if err := a.checkStorage(inst); err != nil {
				return err
			}
			if mode == "online" {
				current, after := runner.State()
				if current != "running" || before == nil || after == nil || before.StartedAt != after.StartedAt {
					return errors.New("server stopped or restarted while the backup was being written")
				}
			}
			return nil
		})
	if err != nil {
		return nil, err
	}
	a.Hub.Broadcast("backups", "created", rec)
	if trigger != "emergency-pre-restore" && trigger != "emergency-pre-world-reset" && trigger != "pre-update" {
		a.pruneBackups(inst.ID)
	}
	return rec, nil
}

func (a *App) handleBackupCreate(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	var req struct {
		Type string `json:"type"` // world | full | configuration
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	t, err := parseBackupType(req.Type)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	mode := "offline"
	if state, ps := a.RunnerFor(inst.ID).State(); runtimeOnline(state) {
		if inst.ServerType == game.Hytale && t != backup.TypeConfig && (ps == nil || !ps.HytaleBackups) {
			writeErr(w, 409, errHytaleBackupSupervisor)
			return
		}
		if profile, err := game.Lookup(inst.ServerType); err != nil || (!profile.MinecraftJava && profile.ID != game.Hytale && profile.ID != game.Bedrock) {
			writeErr(w, 409, errors.New("stop this game server before making a consistent backup"))
			return
		}
		mode = "online"
	}
	// Register before spawning: lifecycle admission must see the
	// backup from the moment it is accepted, not whenever the
	// goroutine happens to start.
	workflow, err := a.registerWorkflow()
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	go func() {
		defer workflow()
		if _, err := a.runBackup(context.Background(), inst, t, mode, "manual", u.ID); err != nil {
			a.Logf("manual backup failed: %v", err)
			a.Hub.Broadcast("backups", "failed", map[string]string{"error": err.Error()})
		}
	}()
	a.auditServer(inst.ID, u.ID, u.Username, "backup_started", inst.Slug, string(t), remoteIP(r))
	writeJSON(w, 202, map[string]bool{"started": true})
}

func backupLockStatus(err error) int {
	if errors.Is(err, operations.ErrLockBusy) {
		return http.StatusConflict
	}
	return http.StatusNotFound
}

func (a *App) handleBackupVerify(w http.ResponseWriter, r *http.Request) {
	rec, release, err := a.lockBackupRecord(r)
	if err != nil {
		writeErr(w, backupLockStatus(err), err)
		return
	}
	defer release()
	slot, err := a.workSlot(r.Context())
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer slot()
	if err := a.Backups.Verify(rec.BackupID); err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleBackupRestore(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	if a.RunnerFor(inst.ID).Online() {
		writeErr(w, 409, errors.New("stop the server before restoring a backup"))
		return
	}
	var req struct {
		Scope string `json:"scope"` // full_server | world_only | configuration_only
		Mode  string `json:"mode"`  // replacement (default) | merge
		// SkipEmergencyBackup disables the automatic pre-restore safety copy.
		// It is deliberately awkward to set and is audited when used.
		SkipEmergencyBackup bool `json:"skip_emergency_backup"`
		Confirm             bool `json:"confirm"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil || !req.Confirm {
		writeErr(w, 400, errors.New("restore requires explicit confirmation"))
		return
	}
	mode, err := backup.NormalizeMode(req.Mode)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	rec, err := a.Backups.GetMetadata(r.PathValue("id"))
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	// Resolve against the archive type before any emergency backup:
	// an omitted scope derives from the archive, a broader explicit
	// scope is rejected here and again in RestoreMode.
	scope, err := backup.ResolveRestoreScope(rec.BackupType, req.Scope)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	release, err := operations.WaitServerLock(r.Context(), a.Home, inst.ID)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer release()
	if rec.InstanceID != inst.ID {
		writeErr(w, 409, errors.New("this backup belongs to a different server"))
		return
	}
	offline, err := a.lockOffline(inst.ID)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer offline()
	if err := a.checkStorage(inst); err != nil {
		writeErr(w, 409, err)
		return
	}

	// A restore overwrites live server files, so take an emergency safety copy
	// of the current state first. If that fails, refuse to restore: losing the
	// present world to recover an older one is not an acceptable trade.
	if req.SkipEmergencyBackup {
		a.auditServer(inst.ID, u.ID, u.Username, "backup_restore_without_safety_copy", inst.Slug, rec.BackupID, remoteIP(r))
		a.Logf("restore of %s proceeding WITHOUT an emergency pre-restore backup (requested by %s)",
			rec.BackupID, u.Username)
	} else {
		a.broadcastServer(inst.ID, "backups", "progress", map[string]any{
			"stage": "emergency_pre_restore_backup", "backup_id": rec.BackupID,
		})
		safety, err := a.runBackupLocked(context.Background(), inst, backup.TypeFull,
			"emergency-pre-restore", u.ID, true)
		if err == nil {
			err = a.Backups.Verify(safety.BackupID)
		}
		if err == nil {
			// The emergency copy is protected so retention cannot
			// prune the only way back from this restore.
			err = a.Backups.SetProtected(safety.BackupID, true)
		}
		if err != nil {
			writeErr(w, 500, fmt.Errorf("emergency pre-restore backup failed, refusing to restore: %w", err))
			return
		}
		a.auditServer(inst.ID, u.ID, u.Username, "backup_emergency_pre_restore", inst.Slug, safety.BackupID, remoteIP(r))
	}

	a.broadcastServer(inst.ID, "backups", "progress", map[string]any{
		"stage": "restoring", "backup_id": rec.BackupID,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	slot, err := a.workSlot(ctx)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer slot()
	res, err := a.Backups.RestoreMode(ctx, rec, inst, scope, mode)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	detail := rec.BackupID + " scope=" + scope + " mode=" + mode
	if res.LevelNameUpdated {
		detail += fmt.Sprintf(" level-name %s→%s", res.PreviousLevel, res.WorldName)
	}
	a.auditServer(inst.ID, u.ID, u.Username, "backup_restored", inst.Slug, detail, remoteIP(r))
	a.recordEvent(inst.ID, CatBackup, "restore_completed", SevWarning,
		"Restored backup "+rec.BackupID+" ("+strings.ReplaceAll(scope, "_", " ")+")",
		map[string]any{"backup_id": rec.BackupID, "scope": scope})
	a.broadcastServer(inst.ID, "backups", "restored", map[string]any{"backup_id": rec.BackupID, "scope": scope})
	writeJSON(w, 200, map[string]any{
		"ok": true, "scope": scope, "mode": res.Mode, "removed_entries": res.RemovedEntries,
		"world_name":         res.WorldName,
		"level_name_updated": res.LevelNameUpdated,
		"previous_level":     res.PreviousLevel,
	})
}

func (a *App) handleBackupProtect(w http.ResponseWriter, r *http.Request) {
	rec, release, err := a.lockBackupRecord(r)
	if err != nil {
		writeErr(w, backupLockStatus(err), err)
		return
	}
	defer release()
	var req struct {
		Protected bool `json:"protected"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if err := a.Backups.SetProtected(rec.BackupID, req.Protected); err != nil {
		writeErr(w, 404, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleBackupDelete(w http.ResponseWriter, r *http.Request) {
	rec, release, err := a.lockBackupRecord(r)
	if err != nil {
		writeErr(w, backupLockStatus(err), err)
		return
	}
	defer release()
	u := currentUser(r)
	id := rec.BackupID
	if err := a.Backups.Delete(id); err != nil {
		writeErr(w, 400, err)
		return
	}
	a.audit(u.ID, u.Username, "backup_deleted", id, "", remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------------------
// schedules
// ---------------------------------------------------------------------------

func (a *App) handleScheduleList(w http.ResponseWriter, r *http.Request) {
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	list, err := a.Sched.List(inst.ID)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, list)
}

func (a *App) decodeSchedule(r *http.Request, s *scheduler.Schedule) error {
	if err := readJSON(r, s, 1<<18); err != nil {
		return errors.New("invalid request")
	}
	if strings.TrimSpace(s.Name) == "" {
		return errors.New("a schedule name is required")
	}
	if _, err := time.LoadLocation(defString(s.Timezone, "UTC")); err != nil {
		return fmt.Errorf("unknown timezone %q", s.Timezone)
	}
	if _, err := scheduler.NextRun(s, time.Now()); err != nil {
		return err
	}
	return nil
}

func defString(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func (a *App) handleScheduleCreate(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	var s scheduler.Schedule
	if err := a.decodeSchedule(r, &s); err != nil {
		writeErr(w, 400, err)
		return
	}
	s.InstanceID = inst.ID
	s.CreatedBy = u.ID
	if err := a.Sched.Create(&s); err != nil {
		writeErr(w, 400, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "schedule_created", inst.Slug, s.Name, remoteIP(r))
	writeJSON(w, 200, s)
}

func (a *App) handleScheduleUpdate(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("serverID") != "" {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		s, err := a.Sched.Get(id)
		if err != nil || s.InstanceID != a.requestServerID(r) {
			writeErr(w, 404, errors.New("schedule not found for this server"))
			return
		}
	}
	u := currentUser(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	existing, err := a.Sched.Get(id)
	if err != nil {
		writeErr(w, 404, errors.New("schedule not found"))
		return
	}
	var s scheduler.Schedule
	if err := a.decodeSchedule(r, &s); err != nil {
		writeErr(w, 400, err)
		return
	}
	s.ID = existing.ID
	s.InstanceID = existing.InstanceID
	s.CreatedBy = existing.CreatedBy
	if errors.Is(a.authorizeSchedule(r.Context(), existing), scheduler.ErrScheduleUnauthorized) {
		s.CreatedBy = u.ID
	}
	if err := a.Sched.Update(&s); err != nil {
		writeErr(w, 400, err)
		return
	}
	a.auditServer(s.InstanceID, u.ID, u.Username, "schedule_updated", s.Name, "", remoteIP(r))
	writeJSON(w, 200, s)
}

func (a *App) handleScheduleDelete(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("serverID") != "" {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		s, err := a.Sched.Get(id)
		if err != nil || s.InstanceID != a.requestServerID(r) {
			writeErr(w, 404, errors.New("schedule not found for this server"))
			return
		}
	}
	u := currentUser(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := a.Sched.Delete(id); err != nil {
		writeErr(w, 404, err)
		return
	}
	a.audit(u.ID, u.Username, "schedule_deleted", fmt.Sprint(id), "", remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleScheduleRunNow(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("serverID") != "" {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		s, err := a.Sched.Get(id)
		if err != nil || s.InstanceID != a.requestServerID(r) {
			writeErr(w, 404, errors.New("schedule not found for this server"))
			return
		}
	}
	u := currentUser(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	s, err := a.Sched.Get(id)
	if err != nil {
		writeErr(w, 404, errors.New("schedule not found"))
		return
	}
	if err := a.Sched.RunNow(context.Background(), s); err != nil {
		if errors.Is(err, scheduler.ErrScheduleUnauthorized) {
			writeErr(w, 403, err)
			return
		}
		writeErr(w, 500, err)
		return
	}
	a.auditServer(s.InstanceID, u.ID, u.Username, "schedule_run_now", s.Name, "", remoteIP(r))
	writeJSON(w, 202, map[string]bool{"started": true})
}

func (a *App) handleScheduleHistory(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("serverID") != "" {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		s, err := a.Sched.Get(id)
		if err != nil || s.InstanceID != a.requestServerID(r) {
			writeErr(w, 404, errors.New("schedule not found for this server"))
			return
		}
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	hist, err := a.Sched.RunHistory(id, 50)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, hist)
}

// ---------------------------------------------------------------------------
// players
// ---------------------------------------------------------------------------

func (a *App) handlePlayerList(w http.ResponseWriter, r *http.Request) {
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	hytale := inst.ServerType == game.Hytale
	terraria := inst.ServerType == game.Terraria
	bedrock := inst.ServerType == game.Bedrock
	var bedrockAllowlist minecraft.BedrockAllowlistState
	var bedrockPermissions []minecraft.BedrockPermission
	bedrockNames := map[string]bool{}
	bedrockXUIDByName := map[string]string{}
	bedrockPermByXUID := map[string]string{}
	if bedrock {
		bedrockAllowlist = minecraft.ReadBedrockAllowlist(inst.AbsoluteDir(a.Home))
		for _, name := range bedrockAllowlist.Names {
			bedrockNames[strings.ToLower(name)] = true
		}
		for _, entry := range bedrockAllowlist.Entries {
			if entry.XUID != "" {
				bedrockXUIDByName[strings.ToLower(entry.Name)] = entry.XUID
			}
		}
		bedrockPermissions = minecraft.ReadBedrockPermissions(inst.AbsoluteDir(a.Home))
		for _, perm := range bedrockPermissions {
			bedrockPermByXUID[perm.XUID] = perm.Permission
		}
	}
	var access map[string]game.HytaleAccess
	var accessErr error
	var appearances map[string]storedTerrariaAppearance
	var appearanceErr error
	if terraria {
		// Merge the optional TShock plugin file; a broken file must not
		// hide the player list, so report it as a warning like Hytale
		// access errors.
		appearances, appearanceErr = a.syncTerrariaAppearances(inst)
	}
	if hytale {
		if err := a.checkStorage(inst); err != nil {
			writeErr(w, 409, err)
			return
		}
		root := inst.AbsoluteDir(a.Home)
		runner := a.RunnerFor(inst.ID)
		runner.loadHytaleHistory(root)
		access, accessErr = game.HytaleAccessList(root)
		for _, id := range runner.hytaleSavedIDs {
			if _, ok := access[id]; !ok {
				access[id] = game.HytaleAccess{}
			}
		}
	}
	rows, err := a.DB.Query(`SELECT username, uuid, is_online, first_seen_at, last_seen_at,
		last_joined_at, last_left_at, observed_playtime_seconds, current_session_started_at
		FROM players WHERE instance_id=? ORDER BY is_online DESC, last_seen_at DESC`, inst.ID)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	defer rows.Close()
	type player struct {
		game.HytaleAccess
		Hytale            bool                     `json:"hytale,omitempty"`
		Terraria          bool                     `json:"terraria,omitempty"`
		Username          string                   `json:"username"`
		UUID              string                   `json:"uuid,omitempty"`
		Online            bool                     `json:"online"`
		FirstSeenAt       string                   `json:"first_seen_at"`
		LastSeenAt        string                   `json:"last_seen_at"`
		LastJoinedAt      string                   `json:"last_joined_at,omitempty"`
		LastLeftAt        string                   `json:"last_left_at,omitempty"`
		ObservedPlaytime  int64                    `json:"observed_playtime_seconds"`
		SessionStart      string                   `json:"current_session_started_at,omitempty"`
		BedrockPermission string                   `json:"bedrock_permission,omitempty"`
		XUID              string                   `json:"xuid,omitempty"`
		Appearance        *game.TerrariaAppearance `json:"appearance,omitempty"`
		AppearanceAt      string                   `json:"appearance_updated_at,omitempty"`
	}
	out := []player{}
	for rows.Next() {
		var p player
		var uuid, joined, left, sess *string
		var online int
		if rows.Scan(&p.Username, &uuid, &online, &p.FirstSeenAt, &p.LastSeenAt,
			&joined, &left, &p.ObservedPlaytime, &sess) != nil {
			continue
		}
		p.Online = online != 0
		p.Terraria = inst.ServerType == game.Terraria
		if uuid != nil {
			p.UUID = *uuid
		}
		if joined != nil {
			p.LastJoinedAt = *joined
		}
		if left != nil {
			p.LastLeftAt = *left
		}
		if sess != nil {
			p.SessionStart = *sess
		}
		if hytale {
			p.Hytale = true
			p.HytaleAccess = access[p.UUID]
			delete(access, p.UUID)
		}
		if bedrock && bedrockNames[strings.ToLower(p.Username)] {
			p.Whitelisted = true
			delete(bedrockNames, strings.ToLower(p.Username))
		}
		if bedrock {
			p.XUID = bedrockXUIDByName[strings.ToLower(p.Username)]
			if p.XUID == "" && minecraft.ValidBedrockXUID(p.UUID) {
				p.XUID = p.UUID
			}
			p.BedrockPermission = bedrockPermByXUID[p.XUID]
		}
		if hytale || p.Terraria {
			if started, err := time.Parse(time.RFC3339, p.SessionStart); err == nil && p.Online {
				p.ObservedPlaytime += max(0, int64(time.Since(started).Seconds()))
			}
		}
		if stored, ok := appearances[strings.ToLower(p.Username)]; ok {
			appearance := stored.Appearance
			p.Appearance = &appearance
			p.AppearanceAt = stored.UpdatedAt
			delete(appearances, strings.ToLower(p.Username))
		}
		out = append(out, p)
	}
	// Allow revocation even for players granted access before their first join.
	var unseen []string
	for id := range access {
		unseen = append(unseen, id)
	}
	slices.Sort(unseen)
	for _, id := range unseen {
		out = append(out, player{Username: id, UUID: id, Hytale: true, HytaleAccess: access[id]})
	}
	// Bedrock allowlist entries added before the first join stay listed
	// so they can be removed from the panel.
	if bedrock {
		var unseenBedrock []string
		for _, name := range bedrockAllowlist.Names {
			if bedrockNames[strings.ToLower(name)] {
				unseenBedrock = append(unseenBedrock, name)
			}
		}
		slices.Sort(unseenBedrock)
		for _, name := range unseenBedrock {
			out = append(out, player{Username: name, HytaleAccess: game.HytaleAccess{Whitelisted: true}})
		}
	}
	// The plugin can report a player Bonghos never saw join (panel was down,
	// or the file came with an imported server). List them offline with
	// their last-seen appearance instead of dropping the record.
	var appearanceOnly []string
	for key := range appearances {
		appearanceOnly = append(appearanceOnly, key)
	}
	slices.Sort(appearanceOnly)
	for _, key := range appearanceOnly {
		stored := appearances[key]
		appearance := stored.Appearance
		out = append(out, player{
			Terraria:     true,
			Username:     stored.Username,
			Appearance:   &appearance,
			AppearanceAt: stored.UpdatedAt,
		})
	}
	result := map[string]any{
		"players": out,
		"note":    "Playtime reflects only sessions observed while Bonghos was running (observed playtime).",
	}
	if hytale {
		result["note"] = "Playtime includes observed sessions and completed sessions from recent Hytale logs."
	}
	if accessErr != nil {
		result["access_warning"] = accessErr.Error()
	}
	if bedrock {
		result["bedrock_allowlist"] = bedrockAllowlist
		result["bedrock_permissions"] = bedrockPermissions
		if bedrockAllowlist.EmptyWarning {
			result["access_warning"] = bedrockAllowlist.Warning
		}
	}
	if appearanceErr != nil {
		result["appearance_warning"] = appearanceErr.Error()
	}
	writeJSON(w, 200, result)
}

func (a *App) handlePlayerAction(w http.ResponseWriter, r *http.Request) {
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	runner := a.RunnerFor(inst.ID)
	u := currentUser(r)
	p, _ := runner.profile()
	if !p.MinecraftJava && p.ID != game.Hytale && p.ID != game.Terraria && p.ID != game.Bedrock {
		writeErr(w, 409, errors.New("use the game console for player actions on this server"))
		return
	}
	var req struct {
		// kick | ban | pardon | ban_ip | pardon_ip | op | deop |
		// whitelist_add | whitelist_remove | send_message
		Action string `json:"action"`
		// Username carries a player name, or an IP address for the *_ip
		// actions. "player" is accepted as an alias.
		Username string `json:"username"`
		Player   string `json:"player"`
		Reason   string `json:"reason"`
		Message  string `json:"message"`
		// Bedrock: permission level for permission_set, and the
		// ignoresPlayerLimit flag for whitelist_ignores.
		Permission         string `json:"permission"`
		IgnoresPlayerLimit *bool  `json:"ignores_player_limit"`
		// ConfirmLockout explicitly accepts removing the last
		// allowlist entry or demoting the last operator.
		ConfirmLockout bool `json:"confirm_lockout"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	target := strings.TrimSpace(req.Username)
	if target == "" {
		target = strings.TrimSpace(req.Player)
	}
	extra := req.Reason
	if req.Action == "send_message" {
		extra = req.Message
	}

	var cmd string
	state, _ := runner.State()
	bedrockFileAction := false
	savedOffline := !runtimeOnline(state) && (req.Action == "ban" || req.Action == "whitelist_add" || req.Action == "op" ||
		(p.ID == game.Bedrock && (req.Action == "whitelist_remove" || req.Action == "whitelist_ignores" ||
			req.Action == "permission_set" || req.Action == "permission_remove")))
	if p.ID == game.Terraria {
		if req.Action != "kick" && req.Action != "ban" || extra != "" {
			writeErr(w, 400, errors.New("Terraria supports kick and ban for connected players"))
			return
		}
		var online bool
		if state != "running" || a.DB.QueryRow("SELECT is_online FROM players WHERE instance_id=? AND username=?", inst.ID, target).Scan(&online) != nil || !online {
			writeErr(w, 409, errors.New("the Terraria player must be connected"))
			return
		}
		cmd = req.Action + " " + target
	} else if p.ID == game.Bedrock {
		// Bedrock access: allowlist add/remove/ignores-limit via the BDS
		// console while running and allowlist.json while stopped;
		// permissions edit permissions.json (plus "permission reload"
		// while running), keyed by XUID resolved from the gamertag.
		switch req.Action {
		case "whitelist_add", "whitelist_remove":
			if req.Action == "whitelist_remove" && !req.ConfirmLockout &&
				minecraft.BedrockAllowlistLockout(inst.AbsoluteDir(a.Home), target) {
				err = fmt.Errorf("%w: %s is the last player on the enabled allowlist; removing them locks everyone out. Add another player first, turn the allowlist off, or confirm the lockout", minecraft.ErrBedrockLockout, target)
				break
			}
			cmd, err = minecraft.BedrockAllowlistCommand(req.Action, target)
		case "whitelist_ignores":
			if req.IgnoresPlayerLimit == nil {
				err = errors.New("choose whether the player ignores the player limit")
			} else {
				cmd, err = minecraft.BedrockAllowlistIgnoresCommand(target, *req.IgnoresPlayerLimit)
			}
		case "permission_set", "permission_remove":
			if req.Action == "permission_set" && req.Permission != "visitor" &&
				req.Permission != "member" && req.Permission != "operator" {
				err = errors.New("permission must be visitor, member or operator")
				break
			}
			var xuid string
			xuid, err = a.resolveBedrockXUID(inst, target)
			if err == nil {
				target = xuid
				bedrockFileAction = true
				cmd = "permission reload"
			}
		default:
			err = errors.New("Bedrock supports allowlist and permission actions from the panel")
		}
	} else if p.ID == game.Hytale {
		if runtimeOnline(state) && state != "running" {
			writeErr(w, 409, errors.New("wait for the Hytale server to finish starting or stopping"))
			return
		}
		savedOffline = state != "running"
		if !game.HytaleUUID(target) && (savedOffline || req.Action == "op" || req.Action == "deop") {
			if err := a.checkStorage(inst); err != nil {
				writeErr(w, 409, err)
				return
			}
			runner.loadHytaleHistory(inst.AbsoluteDir(a.Home))
			var id string
			err := a.DB.QueryRow(`SELECT uuid FROM players WHERE instance_id=? AND username=? COLLATE NOCASE ORDER BY last_seen_at DESC LIMIT 1`, inst.ID, target).Scan(&id)
			if err != nil || !game.HytaleUUID(id) {
				writeErr(w, 400, errors.New("enter the Hytale player UUID for someone who hasn't joined this server"))
				return
			}
			target = id
		}
		cmd, err = game.HytalePlayerCommand(req.Action, target, extra)
	} else {
		cmd, err = minecraft.PlayerCommand(req.Action, target, extra)
	}
	if err != nil {
		status := 400
		if errors.Is(err, minecraft.ErrBedrockLockout) {
			status = http.StatusConflict
		}
		writeErr(w, status, err)
		return
	}
	if bedrockFileAction && !savedOffline {
		// Running: write permissions.json, then ask BDS to reload it.
		if err := a.saveBedrockPlayerFile(r.Context(), inst, req.Action, target, req.Permission, req.IgnoresPlayerLimit, req.ConfirmLockout); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		if err := runner.SendCommand(cmd); err != nil {
			writeErr(w, 409, errors.New("permission saved to permissions.json but the reload command failed; it applies on next start"))
			return
		}
	} else if savedOffline {
		if err := a.saveOfflinePlayerAction(r.Context(), inst, req.Action, target, extra, req.Permission, req.IgnoresPlayerLimit, req.ConfirmLockout); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
	} else if err := runner.SendCommand(cmd); err != nil {
		writeErr(w, 409, err)
		return
	}
	auditDetail := strings.TrimSpace(extra)
	if req.Action == "permission_set" {
		auditDetail = req.Permission
	}
	a.auditServer(inst.ID, u.ID, u.Username, "player_"+req.Action, target, auditDetail, remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true, "saved_for_next_start": savedOffline})
}

// resolveBedrockXUID maps a gamertag (or a raw XUID) to the XUID that
// permissions.json is keyed by, via allowlist.json or the player record.
func (a *App) resolveBedrockXUID(inst *instance.Instance, target string) (string, error) {
	if minecraft.ValidBedrockXUID(target) {
		return target, nil
	}
	for _, entry := range minecraft.ReadBedrockAllowlist(inst.AbsoluteDir(a.Home)).Entries {
		if strings.EqualFold(entry.Name, target) && entry.XUID != "" {
			return entry.XUID, nil
		}
	}
	var uuid string
	err := a.DB.QueryRow(`SELECT uuid FROM players WHERE instance_id=? AND username=? COLLATE NOCASE ORDER BY last_seen_at DESC LIMIT 1`,
		inst.ID, target).Scan(&uuid)
	if err == nil && minecraft.ValidBedrockXUID(uuid) {
		return uuid, nil
	}
	return "", errors.New("no XUID known for that gamertag yet: add them to the allowlist and let them join once, or enter their XUID directly")
}

// saveBedrockPlayerFile edits allowlist.json/permissions.json under the
// per-server lock.
func (a *App) saveBedrockPlayerFile(ctx context.Context, inst *instance.Instance, action, target, permission string, ignores *bool, confirmLockout bool) error {
	release, err := operations.WaitServerLock(ctx, a.Home, inst.ID)
	if err != nil {
		return err
	}
	defer release()
	if err := a.checkStorage(inst); err != nil {
		return err
	}
	dir := inst.AbsoluteDir(a.Home)
	switch action {
	case "permission_set":
		return minecraft.SaveBedrockPermissionConfirmed(dir, target, permission, confirmLockout)
	case "permission_remove":
		return minecraft.SaveBedrockPermissionConfirmed(dir, target, "", confirmLockout)
	case "whitelist_ignores":
		if ignores == nil {
			return errors.New("choose whether the player ignores the player limit")
		}
		return minecraft.SetBedrockAllowlistIgnoresLimit(dir, target, *ignores)
	default:
		return minecraft.SaveBedrockAllowlistConfirmed(dir, action, target, confirmLockout)
	}
}

func (a *App) saveOfflinePlayerAction(ctx context.Context, inst *instance.Instance, action, username, reason, permission string, ignores *bool, confirmLockout bool) error {
	release, err := operations.WaitServerLock(ctx, a.Home, inst.ID)
	if err != nil {
		return err
	}
	defer release()
	offline, err := a.lockOffline(inst.ID)
	if err != nil {
		return err
	}
	defer offline()
	if err := a.checkStorage(inst); err != nil {
		return err
	}
	if inst.ServerType == game.Hytale {
		return game.SaveHytaleAccess(inst.AbsoluteDir(a.Home), action, username, reason)
	}
	if inst.ServerType == game.Bedrock {
		dir := inst.AbsoluteDir(a.Home)
		switch action {
		case "permission_set":
			return minecraft.SaveBedrockPermissionConfirmed(dir, username, permission, confirmLockout)
		case "permission_remove":
			return minecraft.SaveBedrockPermissionConfirmed(dir, username, "", confirmLockout)
		case "whitelist_ignores":
			if ignores == nil {
				return errors.New("choose whether the player ignores the player limit")
			}
			return minecraft.SetBedrockAllowlistIgnoresLimit(dir, username, *ignores)
		default:
			return minecraft.SaveBedrockAllowlistConfirmed(dir, action, username, confirmLockout)
		}
	}
	return minecraft.SaveOfflinePlayerAction(ctx, inst.AbsoluteDir(a.Home), action, username, reason)
}

// applyJVMMemory rewrites the detected editable JVM source with new values.
func (a *App) applyJVMMemory(inst *instance.Instance, xms, xmx string) error {
	if err := minecraft.ValidateMemory(xms, xmx, 0); err != nil {
		return err
	}
	dir := inst.AbsoluteDir(a.Home)
	jvm, err := minecraft.DetectJVMConfig(dir, inst.StartupScript)
	if err != nil || jvm == nil {
		return errors.New("could not locate a JVM configuration source for this project")
	}
	if !jvm.Editable {
		return fmt.Errorf("JVM memory is defined in %s which Bonghos cannot safely edit; adjust it in the file browser", jvm.SourceFile)
	}
	fm := &files.Manager{Root: dir, MaxEditBytes: maxTextEditBytes, FreeSpaceReserve: a.Cfg.FreeSpaceReserveMB << 20}
	content, err := fm.ReadText(jvm.SourceFile)
	if err != nil {
		return err
	}
	updated := minecraft.UpdateJVMArgFile(content, xms, xmx)
	return fm.WriteText(jvm.SourceFile, updated)
}

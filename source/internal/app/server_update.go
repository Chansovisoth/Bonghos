package app

import (
	"archive/zip"
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

const (
	serverUpdateKind  = "update-server"
	updateReviewStage = "update_review"
)

type updateVersions struct {
	Installed string   `json:"installed_version,omitempty"`
	Releases  []string `json:"versions"`
}

type serverUpdateMetadata struct {
	GameVersion      string `json:"game_version,omitempty"`
	MinecraftVersion string `json:"minecraft_version,omitempty"`
	Modloader        string `json:"modloader,omitempty"`
	ModloaderVersion string `json:"modloader_version,omitempty"`
	StartupScript    string `json:"startup_script,omitempty"`
	JavaSelection    string `json:"java_selection,omitempty"`
	PaperBuild       int    `json:"paper_build,omitempty"`
	PaperSHA256      string `json:"paper_sha256,omitempty"`
	JVMSource        string `json:"jvm_configuration_source,omitempty"`
}

func updateMetadata(inst *instance.Instance) serverUpdateMetadata {
	return serverUpdateMetadata{
		GameVersion: inst.GameVersion, MinecraftVersion: inst.MinecraftVersion, Modloader: inst.Modloader, ModloaderVersion: inst.ModloaderVersion,
		StartupScript: inst.StartupScript, JavaSelection: inst.JavaSelection, JVMSource: inst.JVMConfigurationSource,
	}
}

func (m serverUpdateMetadata) apply(inst *instance.Instance) {
	inst.GameVersion = m.GameVersion
	inst.MinecraftVersion, inst.Modloader, inst.ModloaderVersion = m.MinecraftVersion, m.Modloader, m.ModloaderVersion
	inst.StartupScript, inst.JavaSelection, inst.JVMConfigurationSource = m.StartupScript, m.JavaSelection, m.JVMSource
}

type serverUpdateReview struct {
	OperationID string               `json:"operation_id"`
	Target      serverUpdateMetadata `json:"target"`
	JavaMajor   int                  `json:"java_major,omitempty"`
	Archive     string               `json:"archive,omitempty"`
	AddedMods   []string             `json:"added_mods,omitempty"`
	RemovedMods []string             `json:"removed_mods,omitempty"`
}

type preparedServerUpdate struct {
	Review     serverUpdateReview
	ServerType string
	Directory  string
	Before     serverUpdateMetadata
	PackRoot   string
}

type serverUpdateRollback struct {
	BackupID         string               `json:"backup_id"`
	CreatedAt        string               `json:"created_at"`
	Previous         serverUpdateMetadata `json:"previous"`
	InstalledVersion string               `json:"installed_version,omitempty"`
}

func (a *App) updateStage(id string) string {
	return filepath.Join(a.Home, config.DirStaging, "server-update-"+id)
}

func (a *App) checkUpdateStorage(inst *instance.Instance) error {
	if inst.ServerType != game.VanillaJava && inst.ServerType != game.PaperJava && inst.ServerType != game.ModdedJava && inst.ServerType != game.Terraria && inst.ServerType != game.Bedrock {
		return errors.New("this server type does not support package updates")
	}
	if err := a.checkStorage(inst); err != nil {
		return err
	}
	return a.checkDirectoryOwnership(inst)
}

// Linked packs can have empty version columns. Resolve them consistently on
// every fresh read, including the comparison with the reviewed update.
func (a *App) resolveUpdateServer(inst *instance.Instance) error {
	if err := a.checkUpdateStorage(inst); err != nil {
		return err
	}
	a.fillServerVersions(inst)
	return nil
}

func (a *App) updateRollback(id int64) (*serverUpdateRollback, error) {
	var record serverUpdateRollback
	var data []byte
	err := a.DB.QueryRow(`SELECT backup_id, created_at, metadata_json, installed_version
		FROM server_update_rollback WHERE instance_id=?`, id).
		Scan(&record.BackupID, &record.CreatedAt, &data, &record.InstalledVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &record, json.Unmarshal(data, &record.Previous)
}

func (a *App) loadPreparedUpdate(id string) (preparedServerUpdate, error) {
	var p preparedServerUpdate
	b, err := os.ReadFile(filepath.Join(a.updateStage(id), "review.json"))
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(b, &p)
	return p, err
}

func (a *App) pendingServerUpdate(id int64) (*operations.Operation, error) {
	var opID string
	err := a.DB.QueryRow(`SELECT id FROM operations WHERE instance_id=? AND kind=? AND stage=?
		ORDER BY rowid DESC LIMIT 1`, id, serverUpdateKind, updateReviewStage).Scan(&opID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return a.Operations.Get(opID)
}

func (a *App) handleServerUpdateOptions(w http.ResponseWriter, r *http.Request) {
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	if err := a.resolveUpdateServer(inst); err != nil {
		writeErr(w, 409, err)
		return
	}
	rollback, err := a.updateRollback(inst.ID)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	pending, err := a.pendingServerUpdate(inst.ID)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	response := struct {
		updateVersions
		CatalogError string                `json:"catalog_error,omitempty"`
		Review       *serverUpdateReview   `json:"review,omitempty"`
		Rollback     *serverUpdateRollback `json:"rollback,omitempty"`
	}{updateVersions: updateVersions{Installed: inst.MinecraftVersion, Releases: []string{}}, Rollback: rollback}
	if pending != nil {
		p, err := a.loadPreparedUpdate(pending.ID)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		response.Review = &p.Review
	}
	if inst.ServerType == game.Terraria {
		response.Installed = inst.GameVersion
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		catalog, err := loadOfficialCatalog(ctx, game.Terraria)
		if err != nil {
			response.CatalogError = "Could not load Terraria releases. " + err.Error()
		} else if inst.GameVersion == "" {
			response.CatalogError = "Could not identify the installed Terraria version. Check changelog.txt."
		} else if newerTerrariaVersion(inst.GameVersion, catalog.Latest) {
			response.Releases = []string{catalog.Latest}
		}
	} else if inst.ServerType == game.Bedrock {
		response.Installed = inst.MinecraftVersion
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		catalog, err := loadOfficialCatalog(ctx, game.Bedrock)
		if err != nil {
			response.CatalogError = "Could not load Bedrock releases. " + err.Error()
		} else if newerBedrockVersion(inst.MinecraftVersion, catalog.Latest) {
			response.Releases = []string{catalog.Latest}
		}
	} else if inst.ServerType == game.PaperJava {
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		options, err := a.paperUpdateReleases(ctx, inst.MinecraftVersion, inst.AbsoluteDir(a.Home))
		if err != nil {
			response.CatalogError = "Could not load Paper releases: " + err.Error()
		}
		response.updateVersions = options
	} else if inst.ServerType == game.VanillaJava {
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		_, options, err := vanillaUpdateReleases(ctx, inst, a.Home)
		if err != nil && response.Review == nil && rollback == nil {
			writeErr(w, 409, err)
			return
		}
		if err != nil {
			response.CatalogError = "Could not load release options: " + err.Error()
		}
		response.updateVersions = options
	}
	writeJSON(w, 200, response)
}

func vanillaUpdateReleases(ctx context.Context, inst *instance.Instance, home string) ([]officialVersion, updateVersions, error) {
	options := updateVersions{Installed: inst.MinecraftVersion, Releases: []string{}}
	if options.Installed == "" {
		options.Installed = vanillaJarVersion(filepath.Join(inst.AbsoluteDir(home), "server.jar"))
	}
	if options.Installed == "" {
		return nil, options, errors.New("Bonghos could not identify the installed Vanilla version")
	}
	catalog, err := loadOfficialCatalog(ctx, game.VanillaJava)
	if err != nil {
		return nil, options, err
	}
	current := slices.IndexFunc(catalog.Versions, func(v officialVersion) bool { return v.ID == options.Installed })
	if current < 0 {
		return nil, options, errors.New("the installed version is missing from Mojang's release catalog")
	}
	var newer []officialVersion
	for _, entry := range catalog.Versions[:current] {
		if entry.Channel == "release" {
			newer = append(newer, entry)
			options.Releases = append(options.Releases, entry.ID)
		}
	}
	return newer, options, nil
}

func vanillaJarVersion(path string) string {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	// Central-directory preflight before archive/zip allocates:
	// an uploaded archive reaches here when pack inspection
	// already refused its directory, and must not allocate first.
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	// AllowTrailing: a tampered jar still gets version detection so
	// Mojang hash verification rejects it with the right error,
	// while actual central records are counted before allocation.
	if err := files.CheckZIPDirectoryAllowTrailing(context.Background(), file, info.Size(), 100000); err != nil {
		return ""
	}
	jar, err := zip.NewReader(file, info.Size())
	if err != nil {
		return ""
	}
	if f, err := jar.Open("version.json"); err == nil {
		defer f.Close()
		var data struct{ ID string }
		if json.NewDecoder(io.LimitReader(f, 16<<10)).Decode(&data) == nil && data.ID != "" {
			return data.ID
		}
	}
	// Mojang's bundled server also lists its embedded version in a tab-separated manifest.
	f, err := jar.Open("META-INF/versions.list")
	if err != nil {
		return ""
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 4096))
	fields := strings.Split(strings.TrimSpace(string(data)), "\t")
	if err != nil || len(fields) != 3 {
		return ""
	}
	return fields[1]
}

func (a *App) handlePrepareServerUpdate(w http.ResponseWriter, r *http.Request) {
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	if err := a.resolveUpdateServer(inst); err != nil {
		writeErr(w, 409, err)
		return
	}
	release, err := operations.WaitRuntimeLock(r.Context(), a.Home, inst.ID, ".update-review.lock")
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer release()
	pending, err := a.pendingServerUpdate(inst.ID)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	if pending != nil {
		writeErr(w, 409, errors.New("review or discard the prepared update first"))
		return
	}
	source, err := readUpdateSource(r, inst.ServerType)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	slot, err := a.workSlot(r.Context())
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer slot()
	op, err := a.Operations.Create(serverUpdateKind, inst.ID, currentUser(r).ID, map[string]string{
		"display_name": inst.DisplayName,
	})
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	stage := a.updateStage(op.ID)
	p := preparedServerUpdate{ServerType: inst.ServerType, Directory: inst.ServerDirectory, Before: updateMetadata(inst),
		Review: serverUpdateReview{OperationID: op.ID, Target: updateMetadata(inst)}}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	unregister := a.Operations.RegisterCancel(op.ID, cancel)
	defer unregister()
	err = os.Mkdir(stage, 0o700)
	if err == nil {
		err = a.prepareUpdateSource(ctx, &p, inst, source, w, r)
	}
	if err == nil {
		data, marshalErr := json.Marshal(p)
		if marshalErr != nil {
			err = marshalErr
		} else {
			err = config.AtomicWrite(filepath.Join(stage, "review.json"), data, 0o600)
		}
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		_ = files.RemoveTree(stage)
		a.finishArchiveError(ctx, op.ID, err)
		writeErr(w, 400, err)
		return
	}
	a.Operations.Progress(op.ID, 0, 0)
	a.Operations.SetStage(op.ID, updateReviewStage, "Ready to review")
	writeJSON(w, 200, p.Review)
}

func (a *App) prepareVanillaUpdate(ctx context.Context, p *preparedServerUpdate, inst *instance.Instance, version, suppliedJar string) error {
	id := p.Review.OperationID
	if suppliedJar != "" {
		version = vanillaJarVersion(suppliedJar)
		if version == "" {
			return errors.New("choose an official Vanilla server JAR or a server pack containing server.jar")
		}
	}
	a.Operations.SetStage(id, operations.StageResolvingSource, "Checking the selected Minecraft release")
	newer, _, err := vanillaUpdateReleases(ctx, inst, a.Home)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(newer, func(v officialVersion) bool { return v.ID == version })
	if i < 0 {
		return errors.New("select a stable release newer than the installed version")
	}
	artifact, err := loadJavaArtifact(ctx, newer[i], a.Cfg.MaxArchiveBytes)
	if err != nil {
		return err
	}
	p.Review.JavaMajor = artifact.JavaMajor
	p.Review.Target.MinecraftVersion = artifact.Version
	p.Review.Target.JavaSelection = fmt.Sprintf("java-%d", artifact.JavaMajor)
	if _, err := minecraft.ResolveJava(p.Review.Target.JavaSelection); err != nil {
		return fmt.Errorf("install Java %d on the host before updating: %w", artifact.JavaMajor, err)
	}
	dest := filepath.Join(a.updateStage(id), "server.jar")
	if suppliedJar == "" {
		return a.downloadOfficial(ctx, id, artifact, dest)
	}
	a.Operations.SetStage(id, operations.StageVerifyingDownload, "Verifying the Vanilla server JAR")
	file, err := os.Open(suppliedJar)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha1.New() // Mojang publishes the SHA-1 digest for this exact release.
	size, err := io.Copy(hash, io.LimitReader(file, artifact.Size+1))
	if err != nil {
		return err
	}
	if size != artifact.Size || !strings.EqualFold(fmt.Sprintf("%x", hash.Sum(nil)), artifact.SHA1) {
		return errors.New("the server JAR does not match Mojang's official release")
	}
	return os.Rename(suppliedJar, dest)
}

func (a *App) receiveUpdateUpload(ctx context.Context, p *preparedServerUpdate, archive string, w http.ResponseWriter, r *http.Request) error {
	id := p.Review.OperationID
	stage := a.updateStage(id)
	r.Body = http.MaxBytesReader(w, r.Body, a.Cfg.MaxUploadBytes)
	mr, err := r.MultipartReader()
	if err != nil {
		return errors.New("choose a server archive")
	}
	part, err := mr.NextPart()
	if err != nil || part.FormName() != "archive" || part.FileName() == "" {
		return errors.New("send one server archive")
	}
	p.Review.Archive = filepath.Base(part.FileName())
	a.Operations.SetStage(id, operations.StageReceivingUpload, "Receiving server archive")
	total := max(r.ContentLength, 0)
	a.Operations.Progress(id, 0, total)
	out, err := os.OpenFile(archive, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	var written int64
	last := time.Now()
	buffer := make([]byte, 1<<20)
	for {
		if err = ctx.Err(); err != nil {
			break
		}
		n, readErr := part.Read(buffer)
		if n > 0 {
			if a.Cfg.MaxArchiveBytes > 0 && int64(n) > a.Cfg.MaxArchiveBytes-written {
				err = files.ErrTooLarge
				break
			}
			err = files.CheckSpace(stage, int64(n), a.Cfg.FreeSpaceReserveMB<<20)
			if err == nil {
				_, err = out.Write(buffer[:n])
			}
			if err != nil {
				break
			}
			written += int64(n)
			if time.Since(last) >= 500*time.Millisecond {
				a.Operations.Progress(id, written, total)
				last = time.Now()
			}
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) {
				err = readErr
			}
			break
		}
	}
	if err := errors.Join(err, out.Close()); err != nil {
		return err
	}
	if _, err := mr.NextPart(); !errors.Is(err, io.EOF) {
		return errors.New("send exactly one server archive")
	}
	a.Operations.Progress(id, written, written)
	return nil
}

// preparePaperUpdate pins the newest stable Paper build for the
// selected Minecraft version (or a newer build of the same version)
// and downloads it SHA-256 verified. Applying swaps only server.jar,
// so plugins, Paper config and world siblings are preserved; the
// existing transaction creates the protected pre-update backup.
func (a *App) preparePaperUpdate(ctx context.Context, p *preparedServerUpdate, inst *instance.Instance, version string) error {
	id := p.Review.OperationID
	root := inst.AbsoluteDir(a.Home)
	installed := inst.MinecraftVersion
	if installed == "" {
		if lock, ok := readPaperLock(root); ok {
			installed = lock.MinecraftVersion
		}
	}
	if installed == "" {
		installed = vanillaJarVersion(filepath.Join(root, "server.jar"))
	}
	if installed == "" {
		return errors.New("Bonghos could not identify the installed Paper version")
	}
	if minecraft.CompareVersions(version, installed) < 0 {
		return errors.New("select the installed Paper version (newer build) or a newer Minecraft version; downgrades are refused")
	}
	a.Operations.SetStage(id, operations.StageResolvingSource, "Checking Paper stable builds")
	artifact, err := resolvePaperArtifact(ctx, version, a.Cfg.MaxArchiveBytes)
	if err != nil {
		return err
	}
	if version == installed {
		if lock, ok := readPaperLock(root); ok && artifact.Build <= lock.Build {
			return fmt.Errorf("Paper build %d is already installed for Minecraft %s; no newer stable build is published", lock.Build, version)
		}
	}
	p.Review.JavaMajor = artifact.JavaMajor
	p.Review.Target.MinecraftVersion = artifact.Version
	p.Review.Target.Modloader = "paper"
	p.Review.Target.ModloaderVersion = paperBuildLabel(artifact.Build)
	p.Review.Target.PaperBuild = artifact.Build
	p.Review.Target.PaperSHA256 = artifact.SHA256
	p.Review.Target.JavaSelection = fmt.Sprintf("java-%d", artifact.JavaMajor)
	if _, err := minecraft.ResolveJava(p.Review.Target.JavaSelection); err != nil {
		return fmt.Errorf("install Java %d on the host before updating: %w", artifact.JavaMajor, err)
	}
	dest := filepath.Join(a.updateStage(id), "server.jar")
	return a.downloadOfficial(ctx, id, artifact, dest)
}

func (a *App) prepareModdedUpdate(ctx context.Context, p *preparedServerUpdate, inst *instance.Instance, root string) error {
	stage := a.updateStage(p.Review.OperationID)
	scripts, err := minecraft.DetectStartupScripts(root, 3)
	if err != nil {
		return err
	}
	var selected *minecraft.StartupCandidate
	for i := range scripts {
		candidate := &scripts[i]
		if !candidate.HasJava && !knownUpdateLoader(candidate.Modloader) {
			continue
		}
		if selected == nil || candidate.Path == inst.StartupScript {
			selected = candidate
		}
	}
	if selected == nil {
		return errors.New("the server pack must include a compatible startup script")
	}
	target := &p.Review.Target
	target.StartupScript = selected.Path
	pack := minecraft.DetectModpackMetadata(root, selected.Path, selected.Modloader)
	target.MinecraftVersion, target.Modloader, target.ModloaderVersion = pack.MinecraftVersion, pack.Modloader, pack.ModloaderVersion
	target.JVMSource = ""
	if source, err := minecraft.DetectJVMConfig(root, target.StartupScript); err == nil && source != nil {
		target.JVMSource = source.SourceFile
	}
	if knownUpdateLoader(inst.Modloader) && knownUpdateLoader(target.Modloader) && inst.Modloader != target.Modloader {
		return fmt.Errorf("the pack uses %s but this server uses %s", target.Modloader, inst.Modloader)
	}
	if !knownUpdateLoader(target.Modloader) {
		if info, err := os.Stat(filepath.Join(root, "mods")); err != nil || !info.IsDir() {
			return errors.New("the server pack must contain a mod loader or a mods folder")
		}
		target.Modloader = "unknown"
	}
	if target.MinecraftVersion != "" && inst.MinecraftVersion != "" && target.MinecraftVersion != inst.MinecraftVersion {
		catalog, err := loadOfficialCatalog(ctx, game.VanillaJava)
		if err != nil {
			return fmt.Errorf("could not check the pack's Minecraft version: %w", err)
		}
		previous := slices.IndexFunc(catalog.Versions, func(v officialVersion) bool { return v.ID == inst.MinecraftVersion })
		next := slices.IndexFunc(catalog.Versions, func(v officialVersion) bool { return v.ID == target.MinecraftVersion })
		if previous < 0 || next < 0 || next > previous {
			return errors.New("the server pack must use the same or a newer Minecraft version")
		}
		artifact, err := loadJavaArtifact(ctx, catalog.Versions[next], a.Cfg.MaxArchiveBytes)
		if err != nil {
			return err
		}
		p.Review.JavaMajor = artifact.JavaMajor
		target.JavaSelection = fmt.Sprintf("java-%d", artifact.JavaMajor)
	}
	profile, _ := game.Lookup(game.ModdedJava)
	if _, err := profile.Launch(root, target.StartupScript, target.JavaSelection, inst.JVMXms, inst.JVMXmx); err != nil {
		return err
	}
	p.PackRoot, err = filepath.Rel(stage, root)
	if err != nil {
		return err
	}
	oldMods, err := modUpdateNames(inst.AbsoluteDir(a.Home))
	if err != nil {
		return err
	}
	newMods, err := modUpdateNames(root)
	if err != nil {
		return err
	}
	p.Review.AddedMods = differenceModNames(newMods, oldMods)
	p.Review.RemovedMods = differenceModNames(oldMods, newMods)
	return nil
}

func knownUpdateLoader(loader string) bool {
	return loader != "" && loader != "unknown" && loader != "vanilla" && loader != "custom"
}

func modUpdateNames(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, "mods"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".jar") {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

func differenceModNames(names, other []string) []string {
	var result []string
	for _, name := range names {
		if _, found := slices.BinarySearch(other, name); !found {
			result = append(result, name)
		}
	}
	return result
}

func (a *App) handleDiscardServerUpdate(w http.ResponseWriter, r *http.Request) {
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	lock, err := operations.WaitRuntimeLock(r.Context(), a.Home, inst.ID, ".update-review.lock")
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer lock()
	op, err := a.Operations.Get(r.PathValue("updateID"))
	if err != nil || op.InstanceID != inst.ID || op.Kind != serverUpdateKind || op.Stage != updateReviewStage {
		writeErr(w, 404, errors.New("prepared update not found"))
		return
	}
	if err := os.RemoveAll(a.updateStage(op.ID)); err != nil {
		writeErr(w, 500, err)
		return
	}
	a.Operations.Finish(op.ID, operations.StageCancelled, "")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

type serverUpdateRequest struct {
	StartAfter bool `json:"start_after"`
	KeepConfig bool `json:"keep_config"`
	Confirm    bool `json:"confirm"`
}

func (a *App) handleApplyServerUpdate(w http.ResponseWriter, r *http.Request) {
	a.queueServerUpdate(w, r, false)
}

func (a *App) handleRollbackServerUpdate(w http.ResponseWriter, r *http.Request) {
	a.queueServerUpdate(w, r, true)
}

func (a *App) queueServerUpdate(w http.ResponseWriter, r *http.Request, rollback bool) {
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	var req serverUpdateRequest
	if err := readJSON(r, &req, 4096); err != nil || !req.Confirm {
		writeErr(w, 400, errors.New("confirm the server update or rollback"))
		return
	}
	role := currentUser(r).Role
	if rollback && !a.hasPermission(role, authorization.PermBackupsRestore) {
		writeErr(w, 403, errors.New("backup restore permission is required"))
		return
	}
	planLock, err := operations.WaitRuntimeLock(r.Context(), a.Home, inst.ID, ".update-review.lock")
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer planLock()
	unlock, err := operations.WaitServerLock(r.Context(), a.Home, inst.ID)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	background := false
	defer func() {
		if !background {
			unlock()
		}
	}()
	inst, err = a.Instances.ByID(inst.ID)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	if err := a.resolveUpdateServer(inst); err != nil {
		writeErr(w, 409, err)
		return
	}
	state, _ := a.RunnerFor(inst.ID).State()
	if runtimeOnline(state) && state != "running" {
		writeErr(w, 409, errors.New("wait for the current server lifecycle operation to finish"))
		return
	}
	if (state == "running" && !a.hasPermission(role, authorization.PermServerStop)) ||
		(req.StartAfter && !a.hasPermission(role, authorization.PermServerStart)) {
		writeErr(w, 403, errors.New("server lifecycle permission is required for this action"))
		return
	}
	var op *operations.Operation
	var p preparedServerUpdate
	var restore *serverUpdateRollback
	actor := currentUser(r)
	if rollback {
		restore, err = a.updateRollback(inst.ID)
		if err == nil && restore == nil {
			err = errors.New("no update backup is available for rollback")
		}
		if err == nil {
			op, err = a.Operations.Create("rollback-server-update", inst.ID, actor.ID, map[string]string{"display_name": inst.DisplayName})
		}
	} else {
		op, err = a.Operations.Get(r.PathValue("updateID"))
		if err == nil && (op.InstanceID != inst.ID || op.Kind != serverUpdateKind || op.Stage != updateReviewStage) {
			err = errors.New("prepared update not found")
		}
		if err == nil {
			p, err = a.loadPreparedUpdate(op.ID)
		}
		if err == nil && (p.Before != updateMetadata(inst) || p.ServerType != inst.ServerType || p.Directory != inst.ServerDirectory) {
			err = errors.New("server settings changed since preparation; discard this update and prepare it again")
		}
	}
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	a.Operations.SetStage(op.ID, "preparing_update", "Preparing to update the server")
	a.auditServer(inst.ID, actor.ID, actor.Username, "server_update_requested", inst.Slug, op.Kind, remoteIP(r))
	background = true
	go a.runServerUpdate(op.ID, inst, p, req, restore, actor.ID, unlock)
	writeJSON(w, 202, map[string]any{"operation_id": op.ID})
}

func (a *App) runServerUpdate(id string, inst *instance.Instance, p preparedServerUpdate, req serverUpdateRequest, restore *serverUpdateRollback, actor int64, unlock func()) {
	defer func() {
		if unlock != nil {
			unlock()
		}
	}()
	defer os.RemoveAll(a.updateStage(id))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	if err := a.preflightServerUpdate(inst, p, restore, req.KeepConfig); err != nil {
		a.Operations.Finish(id, operations.StageFailed, err.Error())
		return
	}
	runner := a.RunnerFor(inst.ID)
	if runner.Online() {
		a.Operations.SetStage(id, "stopping_for_update", "Stopping the server")
		if err := runner.stopLocked(ctx); err != nil {
			a.Operations.Finish(id, operations.StageFailed, err.Error())
			return
		}
	}
	rollbackRecord, err := a.applyServerUpdate(ctx, id, inst, p, req, restore, actor)
	if err != nil {
		a.Operations.Finish(id, operations.StageFailed, err.Error())
		return
	}
	version := inst.MinecraftVersion
	if inst.ServerType == game.Terraria || inst.ServerType == game.Bedrock {
		version = inst.GameVersion
	}
	a.audit(0, "system", "server_update_applied", inst.Slug, version, "")
	a.broadcastStatus(inst.ID)
	if req.StartAfter {
		a.Operations.SetStage(id, "starting_after_update", "Starting the updated server")
		if err := runner.startInstanceLocked(ctx, inst); err != nil {
			if restore == nil && rollbackRecord != nil {
				a.Operations.SetStage(id, "rolling_back_update", "Startup failed; restoring the pre-update backup")
				inst, _ = a.Instances.ByID(inst.ID)
				if _, rbErr := a.applyServerUpdate(ctx, id, inst, preparedServerUpdate{}, req, rollbackRecord, actor); rbErr == nil {
					a.Operations.Finish(id, operations.StageFailed, "Startup failed, so the update was rolled back to the protected pre-update backup: "+err.Error())
					return
				}
			}
			a.Operations.Finish(id, operations.StageFailed, "Files were applied, but startup failed: "+err.Error())
			return
		}
		// Keep Stop available during long mod loader startup.
		_, started := runner.State()
		unlock()
		unlock = nil
		if started == nil || !runner.waitForUpdateReady(ctx, started.StartedAt) {
			// Health check failed: roll the whole state back to the
			// protected pre-update snapshot instead of leaving a
			// broken candidate in place.
			if restore == nil && rollbackRecord != nil {
				a.Operations.SetStage(id, "rolling_back_update", "Startup failed; restoring the pre-update backup")
				_ = runner.stopLocked(ctx)
				inst, _ = a.Instances.ByID(inst.ID)
				if _, rbErr := a.applyServerUpdate(ctx, id, inst, preparedServerUpdate{}, req, rollbackRecord, actor); rbErr == nil {
					a.Operations.Finish(id, operations.StageFailed, "Startup could not be confirmed, so the update was rolled back to the protected pre-update backup. Check the server console.")
					return
				} else {
					a.Operations.Finish(id, operations.StageFailed, "Startup could not be confirmed and automatic rollback failed: "+rbErr.Error()+". Roll back manually from the protected backup.")
					return
				}
			}
			a.Operations.Finish(id, operations.StageFailed, "Files were applied, but startup could not be confirmed. Check the server console.")
			return
		}
	}
	// A client can request rollback as soon as completion is published.
	if unlock != nil {
		unlock()
		unlock = nil
	}
	a.Operations.Finish(id, operations.StageCompleted, "")
}

func (a *App) preflightServerUpdate(inst *instance.Instance, p preparedServerUpdate, restore *serverUpdateRollback, keepConfig bool) error {
	root := inst.AbsoluteDir(a.Home)
	if real, err := filepath.EvalSymlinks(root); err != nil || real != root {
		return errors.New("the server folder must use its real path before updating")
	}
	if err := checkMoveMounts(root); err != nil {
		return err
	}
	reserve := a.Cfg.FreeSpaceReserveMB << 20
	if err := files.CheckSpace(filepath.Join(a.Home, config.DirBackups), 0, reserve); err != nil {
		return err
	}
	if restore != nil {
		return a.Backups.Verify(restore.BackupID)
	}
	stage := a.updateStage(p.Review.OperationID)
	if inst.ServerType == game.Terraria || inst.ServerType == game.Bedrock {
		return files.CheckSpace(root, files.DirSize(root)+files.DirSize(filepath.Join(stage, p.PackRoot)), reserve)
	}
	if inst.ServerType == game.VanillaJava || inst.ServerType == game.PaperJava {
		if _, err := updateIdentity(filepath.Join(root, "server.jar")); err != nil {
			return err
		}
		jar, err := os.Stat(filepath.Join(stage, "server.jar"))
		if err != nil {
			return err
		}
		return files.CheckSpace(root, jar.Size(), reserve)
	}
	world, err := moddedUpdateWorld(root)
	if err != nil {
		return err
	}
	size := files.DirSize(filepath.Join(stage, p.PackRoot))
	for _, name := range []string{world, world + "_nether", world + "_the_end"} {
		size += files.DirSize(filepath.Join(root, name))
	}
	if keepConfig {
		size += files.DirSize(filepath.Join(root, "config"))
	}
	return files.CheckSpace(root, size, reserve)
}

var updateHealthTimeout = 10 * time.Minute

func (r *Runner) waitForUpdateReady(ctx context.Context, run string) bool {
	ctx, cancel := context.WithTimeout(ctx, updateHealthTimeout)
	defer cancel()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		state, ps := r.State()
		if ps == nil || ps.StartedAt != run || state != "starting" {
			return ps != nil && ps.StartedAt == run && state == "running"
		}
		select {
		case <-ctx.Done():
			return false
		case <-tick.C:
		}
	}
}

// Each copy has its own total. Avoid a database write and broadcast per file
// or chunk, but always report the first and last samples of short transfers.
func (a *App) updateByteProgress(id string, total int64) func(int64) {
	a.Operations.Progress(id, 0, total)
	last := time.Now()
	return func(done int64) {
		if (total > 0 && done == total) || time.Since(last) >= 500*time.Millisecond {
			a.Operations.Progress(id, done, total)
			last = time.Now()
		}
	}
}

func (a *App) applyServerUpdate(ctx context.Context, id string, inst *instance.Instance, p preparedServerUpdate, req serverUpdateRequest, restore *serverUpdateRollback, actor int64) (*serverUpdateRollback, error) {
	offline, err := a.lockOffline(inst.ID)
	if err != nil {
		return nil, err
	}
	defer offline()
	if err := a.checkUpdateStorage(inst); err != nil {
		return nil, err
	}
	root := inst.AbsoluteDir(a.Home)
	real, err := filepath.EvalSymlinks(root)
	if err != nil || root != real {
		return nil, errors.New("the server folder must use its real path before updating")
	}
	if len(minecraft.FindRunningJavaIn(root)) != 0 {
		return nil, errors.New("stop the Java process using this server folder before updating")
	}
	if err := checkMoveMounts(root); err != nil {
		return nil, fmt.Errorf("server update cannot replace files on a nested mount: %w", err)
	}
	if restore != nil {
		p.Review.Target = restore.Previous
	}
	previous := updateMetadata(inst)
	a.Operations.SetStage(id, "backing_up_update", "Creating a protected backup")
	rec, err := a.runBackupLockedWithProgress(ctx, inst, backup.TypeFull, "pre-update", actor, true,
		func(stage string, done, total int64) {
			if stage == "verifying" {
				a.Operations.SetStage(id, "verifying_update_backup", "Checking the protected backup")
			}
			a.Operations.Progress(id, done, total)
		})
	if err != nil {
		return nil, fmt.Errorf("backup failed: %w", err)
	}
	if err := a.Backups.SetProtected(rec.BackupID, true); err != nil {
		return nil, fmt.Errorf("could not protect the pre-update backup: %w", err)
	}
	if err := a.Backups.Verify(rec.BackupID); err != nil {
		return nil, fmt.Errorf("pre-update backup verification failed: %w", err)
	}
	target := root
	jarOnly := restore == nil && (inst.ServerType == game.VanillaJava || inst.ServerType == game.PaperJava)
	if jarOnly {
		target = filepath.Join(root, "server.jar")
	}
	record := &serverUpdateRollback{BackupID: rec.BackupID, CreatedAt: rec.CreatedAt,
		Previous: previous, InstalledVersion: p.Review.Target.MinecraftVersion}
	if inst.ServerType == game.Terraria || inst.ServerType == game.Bedrock {
		record.InstalledVersion = p.Review.Target.GameVersion
	}
	if restore != nil {
		record = nil
	}
	txn, err := a.beginServerUpdateSwap(id, inst, target, p.Review.Target, record)
	if err != nil {
		return nil, err
	}
	// Before publication this cleans a rejected candidate. After publication
	// recovery commits the corresponding metadata before lifting the lock.
	published := false
	defer func() {
		if published {
			return
		}
		if err := a.finishServerUpdateSwap(inst, txn); err != nil {
			a.Logf("server update %s recovery: %v", id, err)
		}
	}()
	candidate := txn.candidate()
	a.Operations.SetStage(id, "applying_update", "Preparing replacement files")
	switch {
	case restore != nil:
		if err := a.extractUpdateBackup(ctx, id, restore.BackupID, inst.ID, candidate); err != nil {
			return nil, err
		}
	case inst.ServerType == game.Terraria:
		if err := a.stageTerrariaUpdate(id, root, filepath.Join(a.updateStage(id), p.PackRoot), candidate, p.Review.Target.GameVersion); err != nil {
			return nil, err
		}
	case inst.ServerType == game.Bedrock:
		if err := a.stageBedrockUpdate(id, root, filepath.Join(a.updateStage(id), p.PackRoot), candidate); err != nil {
			return nil, err
		}
	case jarOnly:
		jar := filepath.Join(a.updateStage(id), "server.jar")
		if err := copyFileProgress(ctx, jar, candidate, a.Cfg.MaxArchiveBytes, a.Cfg.FreeSpaceReserveMB<<20, func(done, total int64) {
			a.Operations.Progress(id, done, total)
		}); err != nil {
			return nil, err
		}
	default:
		pack := filepath.Join(a.updateStage(id), p.PackRoot)
		if err := a.stageModdedUpdate(id, root, pack, candidate, req.KeepConfig); err != nil {
			return nil, err
		}
	}
	a.Operations.SetStage(id, "finalizing_update", "Checking and installing the replacement files")
	updated := *inst
	p.Review.Target.apply(&updated)
	profile, _ := game.Lookup(inst.ServerType)
	checkRoot := candidate
	if jarOnly {
		checkRoot = root
	}
	if restore == nil {
		if _, err := profile.LaunchForVersion(checkRoot, updated.StartupScript, updated.JavaSelection, updated.JVMXms, updated.JVMXmx, updated.MinecraftVersion); err != nil {
			return nil, err
		}
		if _, err := profile.Endpoints(checkRoot); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := a.publishServerUpdateSwap(inst, txn); err != nil {
		return nil, err
	}
	published = true
	p.Review.Target.apply(inst)
	if restore == nil && inst.ServerType == game.PaperJava && p.Review.Target.PaperBuild > 0 {
		if err := writePaperLock(root, paperLock{
			MinecraftVersion: p.Review.Target.MinecraftVersion, Build: p.Review.Target.PaperBuild,
			Channel: "STABLE", SHA256: p.Review.Target.PaperSHA256, DownloadHost: "fill-data.papermc.io",
		}); err != nil {
			a.Logf("paper lock update: %v", err)
		}
		inst.Modloader, inst.ModloaderVersion = "paper", paperBuildLabel(p.Review.Target.PaperBuild)
	}
	return record, nil
}

func (a *App) extractUpdateBackup(ctx context.Context, id, backupID string, serverID int64, dest string) error {
	rec, err := a.Backups.GetMetadata(backupID)
	if err != nil {
		return err
	}
	if rec.InstanceID != serverID || rec.BackupType != string(backup.TypeFull) {
		return errors.New("the backup does not belong to this server or is not a full backup")
	}
	if err := a.Backups.Verify(backupID); err != nil {
		return err
	}
	file, err := a.Backups.OpenArchive(rec)
	if err != nil {
		return err
	}
	defer file.Close()
	// Use the already validated open archive through extraction.
	return files.ExtractBackup(ctx, file, dest, a.archiveLimits(), a.updateByteProgress(id, rec.UncompressedSize))
}

func moddedUpdateWorld(root string) (string, error) {
	props, err := minecraft.ReadProperties(root)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	world := props["level-name"]
	if world == "" {
		world = "world"
	}
	if !filepath.IsLocal(world) || filepath.Base(world) != world || world == "." ||
		strings.HasPrefix(world, ".") || strings.Contains(world, "\\") || slices.Contains([]string{"mods", "config", "libraries", "versions", "scripts", "defaultconfigs", "kubejs"}, world) {
		return "", errors.New("the world must use a dedicated folder at the root of the server for an archive update")
	}
	return world, nil
}

func (a *App) stageModdedUpdate(id, root, pack, dest string, keepConfig bool) error {
	world, err := moddedUpdateWorld(root)
	if err != nil {
		return err
	}
	packSize := files.DirSize(pack)
	if err := files.CheckSpace(filepath.Dir(dest), packSize, a.Cfg.FreeSpaceReserveMB<<20); err != nil {
		return err
	}
	preserve := []string{world, world + "_nether", world + "_the_end", "server.properties", "eula.txt",
		"ops.json", "whitelist.json", "banned-players.json", "banned-ips.json", "usercache.json",
		"server-icon.png", "user_jvm_args.txt"}
	if keepConfig {
		preserve = append(preserve, "config")
	}
	// Count the pack and the data copied back on top of it, including worlds.
	total := packSize
	sizes := make(map[string]int64, len(preserve))
	for _, name := range preserve {
		sizes[name] = files.DirSize(filepath.Join(root, name))
		total += sizes[name]
	}
	report := a.updateByteProgress(id, total)
	var copied int64
	onWrite := func(n int64) {
		copied += n
		report(copied)
	}
	if err := files.CopyTreeWithProgress(pack, dest, onWrite); err != nil {
		return err
	}
	for _, name := range preserve {
		src, dst := filepath.Join(root, name), filepath.Join(dest, name)
		info, err := os.Lstat(src)
		if errors.Is(err, os.ErrNotExist) {
			// Never inherit bundled worlds, access grants or EULA acceptance.
			if name != "user_jvm_args.txt" && name != "config" && name != "server-icon.png" {
				if err := os.RemoveAll(dst); err != nil {
					return err
				}
			}
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("%s must be a regular file or directory to carry it forward", name)
		}
		size := info.Size()
		if info.IsDir() {
			if err := files.ValidateTree(src); err != nil {
				return err
			}
			size = sizes[name]
		}
		if err := os.RemoveAll(dst); err != nil {
			return err
		}
		if err := files.CheckSpace(filepath.Dir(dest), size, a.Cfg.FreeSpaceReserveMB<<20); err != nil {
			return err
		}
		if err := files.CopyTreeWithProgress(src, dst, onWrite); err != nil {
			return err
		}
	}
	return files.ValidateTree(dest)
}

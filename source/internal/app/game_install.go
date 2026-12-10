package app

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/download"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

const vanillaManifest = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"
const bedrockCatalog = "https://net-secondary.web.minecraft-services.net/api/v1.0/download/links"

var bedrockVersion = regexp.MustCompile(`^[0-9]{1,4}(\.[0-9]{1,4}){3}$`)

var mojangHTTP = &http.Client{
	Timeout: 5 * time.Minute,
	CheckRedirect: func(r *http.Request, previous []*http.Request) error {
		if len(previous) >= 4 || !mojangURL(r.URL) {
			return errors.New("invalid Mojang download redirect")
		}
		return nil
	},
}

func mojangURL(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	switch u.Hostname() {
	case "piston-meta.mojang.com", "piston-data.mojang.com", "launcher.mojang.com", "launchermeta.mojang.com":
		return true
	case "net-secondary.web.minecraft-services.net":
		return u.Path == "/api/v1.0/download/links"
	case "www.minecraft.net":
		_, _, ok := parseBedrockURL(u)
		return ok
	}
	return false
}

func fetchMojang(ctx context.Context, raw string) (*http.Response, error) {
	u, err := url.Parse(raw)
	if err != nil || !mojangURL(u) {
		return nil, errors.New("invalid Mojang download URL")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return nil, err
	}
	res, err := mojangHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("Mojang returned HTTP %d", res.StatusCode)
	}
	return res, nil
}

func readMojang(ctx context.Context, raw string, target any) error {
	response, err := fetchMojang(ctx, raw)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	return json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(target)
}

func (a *App) handleGameTypes(w http.ResponseWriter, r *http.Request) {
	type gameType struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	var out []gameType
	for _, p := range game.Profiles() {
		out = append(out, gameType{p.ID, p.Name})
	}
	writeJSON(w, 200, out)
}

type officialVersion struct {
	ID      string `json:"id"`
	Channel string `json:"channel"`
	url     string
}

type officialCatalog struct {
	Latest          string            `json:"latest"`
	Versions        []officialVersion `json:"versions"`
	Recommended     string            `json:"recommended,omitempty"`
	LatestJavaMajor int               `json:"latest_java_major,omitempty"`
}

func parseBedrockURL(u *url.URL) (id, channel string, ok bool) {
	dir, filename := path.Split(u.Path)
	switch dir {
	case "/bedrockdedicatedserver/bin-linux/":
		channel = "release"
	case "/bedrockdedicatedserver/bin-linux-preview/":
		channel = "preview"
	default:
		return "", "", false
	}
	if !strings.HasPrefix(filename, "bedrock-server-") || !strings.HasSuffix(filename, ".zip") {
		return "", "", false
	}
	id = strings.TrimSuffix(strings.TrimPrefix(filename, "bedrock-server-"), ".zip")
	return id, channel, bedrockVersion.MatchString(id) && u.RawQuery == ""
}

func loadOfficialCatalog(ctx context.Context, edition string) (officialCatalog, error) {
	if edition == game.VanillaJava {
		var manifest struct {
			Latest   struct{ Release string }
			Versions []struct{ ID, URL, Type string }
		}
		if err := readMojang(ctx, vanillaManifest, &manifest); err != nil {
			return officialCatalog{}, err
		}
		result := officialCatalog{Latest: manifest.Latest.Release}
		for _, version := range manifest.Versions {
			if version.Type == "release" || version.Type == "snapshot" {
				result.Versions = append(result.Versions, officialVersion{version.ID, version.Type, version.URL})
			}
		}
		return result, nil
	}
	if edition != game.Bedrock {
		return officialCatalog{}, errors.New("choose Minecraft Vanilla Java or Bedrock")
	}
	if runtime.GOARCH != "amd64" {
		return officialCatalog{}, errors.New("official Linux Bedrock requires an x86-64 host")
	}
	var published struct {
		Result struct {
			Links []struct{ DownloadType, DownloadURL string }
		}
	}
	if err := readMojang(ctx, bedrockCatalog, &published); err != nil {
		return officialCatalog{}, err
	}
	result := officialCatalog{}
	for _, link := range published.Result.Links {
		if link.DownloadType != "serverBedrockLinux" && link.DownloadType != "serverBedrockPreviewLinux" {
			continue
		}
		u, err := url.Parse(link.DownloadURL)
		if err != nil || u.Hostname() != "www.minecraft.net" || !mojangURL(u) {
			continue
		}
		id, channel, ok := parseBedrockURL(u)
		if ok {
			result.Versions = append(result.Versions, officialVersion{id, channel, link.DownloadURL})
			if channel == "release" {
				result.Latest = id
			}
		}
	}
	if result.Latest == "" {
		return officialCatalog{}, errors.New("Minecraft did not publish a Linux Bedrock release")
	}
	return result, nil
}

func (a *App) handleOfficialVersions(w http.ResponseWriter, r *http.Request) {
	edition := r.URL.Query().Get("server_type")
	if edition != game.VanillaJava && edition != game.Bedrock {
		writeErr(w, 400, errors.New("choose Minecraft Vanilla Java or Bedrock"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	catalog, err := loadOfficialCatalog(ctx, edition)
	if err != nil {
		writeErr(w, 502, err)
		return
	}
	if edition == game.VanillaJava {
		installed := make(map[int]bool)
		for _, java := range minecraft.DiscoverJava() {
			if major, err := strconv.Atoi(java.Version); err == nil {
				installed[major] = true
			}
		}
		recommendJavaRelease(ctx, &catalog, installed, a.Cfg.MaxArchiveBytes)
	}
	writeJSON(w, 200, catalog)
}

type officialSetup struct {
	DisplayName string `json:"display_name"`
	ServerPath  string `json:"server_path"`
	ServerType  string `json:"server_type"`
	Version     string `json:"version"`
	World       string `json:"world_name"`
	Message     string `json:"server_message"`
	Mode        string `json:"game_mode"`
	Difficulty  string `json:"difficulty"`
	Port        int    `json:"port"`
	IPv6Port    int    `json:"ipv6_port"`
	MaxPlayers  int    `json:"max_players"`
	AllowList   bool   `json:"allow_list"`
	AcceptEULA  bool   `json:"accept_eula"`
	ArchivePath string `json:"archive_path"`
}

func (setup *officialSetup) defaults() error {
	setup.DisplayName = strings.TrimSpace(setup.DisplayName)
	setup.ServerPath = strings.TrimSpace(setup.ServerPath)
	setup.World = strings.TrimSpace(setup.World)
	setup.Message = strings.TrimSpace(setup.Message)
	setup.Version = strings.TrimSpace(setup.Version)
	if setup.ServerType != game.VanillaJava && setup.ServerType != game.Bedrock {
		return errors.New("choose Minecraft Vanilla Java or Bedrock")
	}
	if len(setup.DisplayName) == 0 || len(setup.DisplayName) > 100 || len(setup.ServerPath) > 4096 || len(setup.Message) > 160 || len(setup.Version) > 42 ||
		strings.ContainsAny(setup.DisplayName+setup.ServerPath+setup.Message+setup.Version, "\r\n\x00") {
		return errors.New("enter a valid server name, message, and version")
	}
	if setup.World == "" {
		setup.World = "world"
	}
	if setup.World == "." || strings.Contains(setup.World, "..") || len(setup.World) > 64 || strings.ContainsAny(setup.World, "/\\\r\n\x00") {
		return errors.New("enter a world name without path separators, up to 64 characters")
	}
	if setup.Message == "" {
		setup.Message = setup.DisplayName
	}
	if setup.Mode == "" {
		setup.Mode = "survival"
	}
	if setup.Mode != "survival" && setup.Mode != "creative" && setup.Mode != "adventure" &&
		!(setup.ServerType == game.VanillaJava && setup.Mode == "spectator") {
		return errors.New("choose a game mode supported by this edition")
	}
	if setup.Difficulty == "" {
		setup.Difficulty = "easy"
	}
	switch setup.Difficulty {
	case "peaceful", "easy", "normal", "hard":
	default:
		return errors.New("choose a valid difficulty")
	}
	if setup.MaxPlayers == 0 {
		setup.MaxPlayers = 20
	}
	if setup.Port == 0 {
		setup.Port = 25565
		if setup.ServerType == game.Bedrock {
			setup.Port = 19132
		}
	}
	if setup.IPv6Port == 0 {
		setup.IPv6Port = 19133
	}
	if setup.Port < 1 || setup.Port > 65535 || setup.IPv6Port < 1 || setup.IPv6Port > 65535 ||
		setup.MaxPlayers < 1 || setup.MaxPlayers > 10000 {
		return errors.New("enter valid listener ports and a positive player limit")
	}
	return nil
}

type officialArtifact struct {
	URL, SHA1 string
	Size      int64
	JavaMajor int
	Version   string
}

func loadJavaArtifact(ctx context.Context, entry officialVersion, maximum int64) (officialArtifact, error) {
	var details struct {
		JavaVersion struct{ MajorVersion int }
		Downloads   struct{ Server officialArtifact }
	}
	if err := readMojang(ctx, entry.url, &details); err != nil {
		return officialArtifact{}, err
	}
	server := details.Downloads.Server
	if server.Size <= 0 || server.Size > maximum || len(server.SHA1) != 40 || server.URL == "" {
		return officialArtifact{}, errors.New("the selected version has no supported standalone Java server download")
	}
	server.Version, server.JavaMajor = entry.ID, details.JavaVersion.MajorVersion
	if server.JavaMajor == 0 {
		server.JavaMajor = 8
	}
	return server, nil
}

// Cap catalog lookups so a recommendation does not stall the version picker.
func recommendJavaRelease(ctx context.Context, catalog *officialCatalog, installed map[int]bool, maximum int64) {
	checked := 0
	for _, entry := range catalog.Versions {
		if entry.Channel != "release" {
			continue
		}
		if checked == 12 || ctx.Err() != nil {
			return
		}
		checked++
		artifact, err := loadJavaArtifact(ctx, entry, maximum)
		if err != nil {
			continue
		}
		if entry.ID == catalog.Latest {
			catalog.LatestJavaMajor = artifact.JavaMajor
		}
		if installed[artifact.JavaMajor] {
			catalog.Recommended = entry.ID
			return
		}
		if len(installed) == 0 {
			return
		}
	}
}

func resolveOfficialArtifact(ctx context.Context, setup officialSetup, legacy bool, maximum int64) (officialArtifact, error) {
	catalog, err := loadOfficialCatalog(ctx, setup.ServerType)
	if err != nil {
		return officialArtifact{}, err
	}
	version := setup.Version
	if version == "" {
		version = catalog.Latest
	}
	for _, entry := range catalog.Versions {
		if entry.ID != version {
			continue
		}
		if setup.ServerType == game.Bedrock {
			return officialArtifact{URL: entry.url, Version: version}, nil
		}
		server, err := loadJavaArtifact(ctx, entry, maximum)
		if err != nil {
			return officialArtifact{}, err
		}
		if !legacy {
			if _, err := minecraft.ResolveJava(fmt.Sprintf("java-%d", server.JavaMajor)); err != nil {
				return officialArtifact{}, fmt.Errorf("Minecraft Java %s requires Java %d on this host: %w", version, server.JavaMajor, err)
			}
		}
		return server, nil
	}
	if setup.ServerType == game.Bedrock && bedrockVersion.MatchString(version) {
		return officialArtifact{Version: version, URL: "https://www.minecraft.net/bedrockdedicatedserver/bin-linux/bedrock-server-" + version + ".zip"}, nil
	}
	return officialArtifact{}, fmt.Errorf("Minecraft has no published server matching %q", version)
}

func (a *App) handleInstallVanilla(w http.ResponseWriter, r *http.Request) {
	a.queueOfficialInstall(w, r, true)
}

func (a *App) handleCreateOfficial(w http.ResponseWriter, r *http.Request) {
	a.queueOfficialInstall(w, r, false)
}

func (a *App) queueOfficialInstall(w http.ResponseWriter, r *http.Request, legacy bool) {
	var setup officialSetup
	if err := readJSON(r, &setup, 1<<14); err != nil {
		writeErr(w, 400, err)
		return
	}
	if legacy {
		setup.ServerType = game.VanillaJava
	}
	if err := setup.defaults(); err != nil {
		writeErr(w, 400, err)
		return
	}
	if !legacy && !setup.AcceptEULA {
		writeErr(w, 400, errors.New("accept the Minecraft EULA before creating a server"))
		return
	}
	customDir, err := a.validateCustomServerDirectory(setup.ServerPath)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	var artifact officialArtifact
	sourceType, host, kind := "official-release", "piston-data.mojang.com", "install-vanilla-java"
	if setup.ServerType == game.Bedrock {
		host, kind = "www.minecraft.net", "install-bedrock"
	}
	if setup.ArchivePath != "" {
		artifact, err = a.localBedrockArtifact(&setup)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		sourceType, host = "local-archive", ""
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		artifact, err = resolveOfficialArtifact(ctx, setup, legacy, a.Cfg.MaxArchiveBytes)
		cancel()
		if err != nil {
			writeErr(w, 422, err)
			return
		}
	}
	var unlockPath func()
	if setup.ServerPath != "" {
		unlockPath, err = operations.RuntimeLock(a.Home, 0, ".custom-server-path.lock")
		if err != nil {
			writeErr(w, 409, errors.New("another server is being created in a custom folder"))
			return
		}
		customDir, err = a.validateCustomServerDirectory(setup.ServerPath)
		if err != nil {
			unlockPath()
			writeErr(w, 409, err)
			return
		}
	}
	inst, err := a.createProjectForImport(setup.DisplayName, "", sourceType, host, setup.ServerType)
	if err != nil {
		if unlockPath != nil {
			unlockPath()
		}
		writeErr(w, 409, err)
		return
	}
	if customDir != "" {
		inst.ServerDirectory = customDir
		inst.ExternalDirectory = true
		if err := a.Instances.SetDirectory(inst); err != nil {
			_ = a.Instances.Delete(inst.ID)
			unlockPath()
			writeErr(w, 500, err)
			return
		}
	}
	if unlockPath != nil {
		unlockPath()
	}
	unlock, err := operations.ServerLock(a.Home, inst.ID)
	if err != nil {
		_ = a.Instances.Delete(inst.ID)
		writeErr(w, 409, err)
		return
	}
	u := currentUser(r)
	op, err := a.Operations.Create(kind, inst.ID, u.ID, map[string]string{"display_name": inst.DisplayName})
	if err != nil {
		_ = a.Instances.Delete(inst.ID)
		unlock()
		writeErr(w, 500, err)
		return
	}
	queued := *inst
	queued.MinecraftVersion = artifact.Version
	runCtx, stop := context.WithTimeout(context.Background(), 10*time.Minute)
	unregister := a.Operations.RegisterCancel(op.ID, stop)
	go func() {
		defer stop()
		defer unregister()
		err := a.installOfficial(runCtx, op.ID, inst, setup, artifact)
		unlock()
		if err != nil {
			stage := operations.StageFailed
			if errors.Is(err, context.Canceled) {
				stage = operations.StageCancelled
			}
			a.Operations.Finish(op.ID, stage, err.Error())
			return
		}
		a.reportInstalled(op.ID, inst)
	}()
	writeJSON(w, 202, map[string]any{"operation_id": op.ID, "server": queued})
}

func (a *App) localBedrockArtifact(setup *officialSetup) (officialArtifact, error) {
	if setup.ServerType != game.Bedrock || runtime.GOARCH != "amd64" {
		return officialArtifact{}, errors.New("the official Bedrock ZIP requires an x86-64 Linux host")
	}
	name := strings.TrimSpace(setup.ArchivePath)
	if !filepath.IsAbs(name) || !strings.EqualFold(filepath.Ext(name), ".zip") {
		return officialArtifact{}, errors.New("enter the absolute path of a Linux Bedrock ZIP")
	}
	resolved, err := filepath.EvalSymlinks(name)
	if err != nil {
		return officialArtifact{}, errors.New("the Bedrock ZIP was not found")
	}
	if err := protectInternalStorage(a.Home, resolved); err != nil {
		return officialArtifact{}, err
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > a.Cfg.MaxArchiveBytes {
		return officialArtifact{}, errors.New("choose a readable ZIP within the configured size limit")
	}
	filename := filepath.Base(name)
	if strings.HasPrefix(filename, "bedrock-server-") {
		fromFilename := strings.TrimSuffix(strings.TrimPrefix(filename, "bedrock-server-"), filepath.Ext(filename))
		if bedrockVersion.MatchString(fromFilename) {
			if setup.Version != "" && setup.Version != fromFilename {
				return officialArtifact{}, errors.New("the selected version differs from the Bedrock ZIP filename")
			}
			setup.Version = fromFilename
		}
	}
	if !bedrockVersion.MatchString(setup.Version) {
		return officialArtifact{}, errors.New("enter the exact four-part Bedrock ZIP version")
	}
	setup.ArchivePath = resolved
	return officialArtifact{Version: setup.Version}, nil
}

func (a *App) installOfficial(ctx context.Context, opID string, inst *instance.Instance, setup officialSetup, artifact officialArtifact) error {
	defer func() {
		// An unpublished project can be recreated with the same name.
		if _, err := os.Lstat(inst.AbsoluteDir(a.Home)); errors.Is(err, os.ErrNotExist) {
			_ = a.Instances.Delete(inst.ID)
		}
	}()
	slot, err := a.workSlot(ctx)
	if err != nil {
		return err
	}
	defer slot()
	staging, err := os.MkdirTemp(filepath.Join(a.Home, config.DirStaging), "minecraft-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	root := filepath.Join(staging, "server")
	if err := os.Mkdir(root, 0o750); err != nil {
		return err
	}
	filename := filepath.Join(root, "server.jar")
	p, _ := game.Lookup(inst.ServerType)
	if p.ID == game.Bedrock {
		filename = filepath.Join(staging, "bedrock.zip")
	}
	if setup.ArchivePath != "" {
		a.Operations.SetStage(opID, "receiving_upload", "Copying the Bedrock ZIP")
		if err := copyFileProgress(ctx, setup.ArchivePath, filename, a.Cfg.MaxArchiveBytes, a.Cfg.FreeSpaceReserveMB<<20, func(done, total int64) {
			a.Operations.Progress(opID, done, total)
		}); err != nil {
			return err
		}
	} else if err := a.downloadOfficial(ctx, opID, artifact, filename); err != nil {
		return err
	}
	if p.ID == game.Bedrock {
		a.Operations.SetStage(opID, "extracting", "Extracting the Bedrock dedicated server")
		if err := files.ExtractContext(ctx, filename, root, files.Limits{
			MaxBytes: a.Cfg.MaxArchiveBytes, MaxFiles: a.Cfg.MaxArchiveFiles, FreeSpaceReserve: a.Cfg.FreeSpaceReserveMB << 20,
		}, nil); err != nil {
			return err
		}
	}
	if err := p.Prepare(root); err != nil {
		return err
	}
	if err := writeOfficialSettings(root, setup); err != nil {
		return err
	}
	if p.ID == game.VanillaJava {
		if _, err := os.Lstat(filepath.Join(root, setup.World)); !errors.Is(err, os.ErrNotExist) {
			return errors.New("the world name conflicts with an installed file")
		}
	}
	if _, err := p.Endpoints(root); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	dest := inst.AbsoluteDir(a.Home)
	if !inst.ExternalDirectory {
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
			return errors.New("server destination already exists")
		}
	}
	inst.MinecraftVersion = artifact.Version
	if artifact.JavaMajor > 0 {
		inst.JavaSelection = fmt.Sprintf("java-%d", artifact.JavaMajor)
		inst.JVMXms, inst.JVMXmx = "512M", "2G"
	}
	if err := a.Instances.Update(inst); err != nil {
		return err
	}
	if inst.ExternalDirectory {
		// Claim the custom destination atomically so a concurrent install or
		// pre-existing folder cannot be overwritten by the final rename.
		if err := os.Mkdir(dest, 0o750); err != nil {
			if errors.Is(err, os.ErrExist) {
				return errors.New("server destination already exists")
			}
			return err
		}
		if err := files.CopyTree(root, dest); err != nil {
			_ = os.RemoveAll(dest)
			return err
		}
		if err := a.recordMount(inst); err != nil {
			_ = os.RemoveAll(dest)
			return err
		}
	} else if err := os.Rename(root, dest); err != nil {
		return err
	}
	return nil
}

func (a *App) downloadOfficial(ctx context.Context, opID string, artifact officialArtifact, filename string) error {
	a.Operations.SetStage(opID, operations.StageConnecting, "Connecting to Minecraft")
	response, err := fetchMojang(ctx, artifact.URL)
	if err != nil {
		return fmt.Errorf("could not download Minecraft %s: %w", artifact.Version, err)
	}
	defer response.Body.Close()
	limit := a.Cfg.MaxArchiveBytes
	if artifact.Size > 0 {
		limit = artifact.Size
	}
	if response.ContentLength > limit {
		return errors.New("Minecraft download exceeds the configured size limit")
	}
	total := response.ContentLength
	if artifact.Size > 0 {
		total = artifact.Size
	}
	if total < 0 {
		total = 0
	}
	file, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	defer file.Close()
	endDownload := a.Operations.BeginDownload(opID, "Downloading Minecraft "+artifact.Version)
	defer endDownload()
	a.Operations.Progress(opID, 0, total)
	hash := sha1.New() // Minecraft supplies SHA-1 for the official Java archive.
	writer := io.MultiWriter(file, hash)
	reader := download.ControlledReader(ctx, io.LimitReader(response.Body, limit+1), func(ctx context.Context) error {
		return a.Operations.WaitForDownload(ctx, opID)
	})
	buffer := make([]byte, 1<<20)
	last := time.Now()
	var received int64
	for {
		n, readErr := reader.Read(buffer)
		if received+int64(n) > limit {
			return errors.New("Minecraft download exceeds the configured size limit")
		}
		if n > 0 {
			if err := files.CheckSpace(filepath.Dir(filename), int64(n), a.Cfg.FreeSpaceReserveMB<<20); err != nil {
				return err
			}
			if _, err := writer.Write(buffer[:n]); err != nil {
				return err
			}
			received += int64(n)
			if time.Since(last) > 500*time.Millisecond {
				a.Operations.Progress(opID, received, total)
				last = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if received == 0 || (artifact.Size > 0 && (received != artifact.Size || !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), artifact.SHA1))) {
		return errors.New("the official download failed its size or checksum check")
	}
	a.Operations.Progress(opID, received, total)
	return file.Close()
}

func writeOfficialSettings(root string, setup officialSetup) error {
	properties := map[string]string{
		"level-name": setup.World, "gamemode": setup.Mode, "difficulty": setup.Difficulty,
		"server-port": strconv.Itoa(setup.Port), "max-players": strconv.Itoa(setup.MaxPlayers), "online-mode": "true",
	}
	if setup.ServerType == game.Bedrock {
		properties["server-name"] = setup.Message
		properties["allow-list"] = strconv.FormatBool(setup.AllowList)
		properties["server-portv6"] = strconv.Itoa(setup.IPv6Port)
		properties["enable-lan-visibility"] = "false"
		p, _ := game.Lookup(setup.ServerType)
		defaults, err := game.ReadSettings(root, p)
		if err != nil {
			return err
		}
		if strings.EqualFold(defaults["transport"], "nethernet") {
			properties["server-udp-ports"] = strconv.Itoa(setup.Port)
		}
	} else {
		if err := os.WriteFile(filepath.Join(root, "server.properties"), nil, 0o640); err != nil {
			return err
		}
		properties["motd"] = strings.ReplaceAll(setup.Message, `\`, `\`)
		properties["white-list"] = strconv.FormatBool(setup.AllowList)
		properties["enforce-whitelist"] = strconv.FormatBool(setup.AllowList)
		if setup.AcceptEULA {
			if err := os.WriteFile(filepath.Join(root, "eula.txt"), []byte("eula=true\n"), 0o640); err != nil {
				return err
			}
		}
	}
	for key, value := range properties {
		if err := minecraft.WriteProperty(root, key, value); err != nil {
			return err
		}
	}
	return nil
}

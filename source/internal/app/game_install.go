package app

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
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
	Timeout:   10 * time.Minute,
	Transport: download.ProviderTransport(download.PublicProviderDialer()),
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
	// minecraft.net (Akamai) stalls or resets requests with Go's default
	// user agent; a browser user agent downloads normally.
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")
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

func bedrockBin() string {
	if runtime.GOOS == "windows" {
		return "/bedrockdedicatedserver/bin-win"
	}
	return "/bedrockdedicatedserver/bin-linux"
}
func parseBedrockURL(u *url.URL) (id, channel string, ok bool) {
	dir, filename := path.Split(u.Path)
	switch dir {
	case bedrockBin() + "/":
		channel = "release"
	case bedrockBin() + "-preview/":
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

const terrariaAPI = "https://terraria.org/api/"

var terrariaHTTP = download.ProviderClient(10*time.Minute, true)

var terrariaRelease = regexp.MustCompile(`^terraria-server-([0-9]{4,8})\.zip$`)

func fetchTerraria(ctx context.Context, raw string) (*http.Response, error) {
	if raw != terrariaAPI+"get/dedicated-servers-names" && !(strings.HasPrefix(raw, terrariaAPI+"download/pc-dedicated-server/") && terrariaRelease.MatchString(strings.TrimPrefix(raw, terrariaAPI+"download/pc-dedicated-server/"))) {
		return nil, errors.New("invalid Terraria download URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	res, err := terrariaHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("Terraria returned HTTP %d", res.StatusCode)
	}
	return res, nil
}

func terrariaCatalog(r io.Reader) (officialCatalog, error) {
	// The site's first filename is the PC release. The second is mobile.
	var names []string
	if json.NewDecoder(io.LimitReader(r, 4096)).Decode(&names) != nil || len(names) == 0 {
		return officialCatalog{}, errors.New("Terraria did not publish a PC release")
	}
	m := terrariaRelease.FindStringSubmatch(names[0])
	if m == nil {
		return officialCatalog{}, errors.New("unexpected Terraria PC release filename")
	}
	digits := m[1]
	version := strings.Join([]string{digits[:1], digits[1:2], digits[2:3], digits[3:]}, ".")
	return officialCatalog{Latest: version, Versions: []officialVersion{{ID: version, Channel: "release", url: terrariaAPI + "download/pc-dedicated-server/" + names[0]}}}, nil
}

func loadOfficialCatalog(ctx context.Context, edition string) (officialCatalog, error) {
	if edition == game.Terraria {
		if runtime.GOARCH != "amd64" {
			return officialCatalog{}, errors.New("official Terraria requires an x86-64 host")
		}
		res, err := fetchTerraria(ctx, terrariaAPI+"get/dedicated-servers-names")
		if err != nil {
			return officialCatalog{}, err
		}
		defer res.Body.Close()
		return terrariaCatalog(res.Body)
	}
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
	if edition == game.PaperJava {
		return loadPaperCatalog(ctx)
	}
	if edition == game.ModdedJava {
		// Loader creation picks a Minecraft release; the loader build
		// itself is resolved by its own adapter at install time.
		return loadOfficialCatalog(ctx, game.VanillaJava)
	}
	if edition != game.Bedrock {
		return officialCatalog{}, errors.New("choose Minecraft Vanilla Java, Paper, Modded Java, Bedrock or Terraria")
	}
	if runtime.GOARCH != "amd64" {
		return officialCatalog{}, errors.New("official Bedrock requires an x86-64 host")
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
		if link.DownloadType != "serverBedrock"+game.DistributionFolder() && link.DownloadType != "serverBedrockPreview"+game.DistributionFolder() {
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
		return officialCatalog{}, errors.New("Minecraft did not publish a Bedrock release")
	}
	return result, nil
}

func (a *App) handleOfficialVersions(w http.ResponseWriter, r *http.Request) {
	edition := r.URL.Query().Get("server_type")
	if edition != game.VanillaJava && edition != game.PaperJava && edition != game.ModdedJava && edition != game.Bedrock && edition != game.Terraria {
		writeErr(w, 400, errors.New("choose Minecraft Vanilla Java, Paper, Modded Java, Bedrock or Terraria"))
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
	WorldSize   string `json:"world_size"`
	Seed        string `json:"seed"`
	WorldEvil   string `json:"world_evil"`
	Password    string `json:"password"`
	Message     string `json:"server_message"`
	Mode        string `json:"game_mode"`
	Difficulty  string `json:"difficulty"`
	Port        int    `json:"port"`
	IPv6Port    int    `json:"ipv6_port"`
	MaxPlayers  int    `json:"max_players"`
	// AllowList is tri-state: nil means "not chosen". New Java and
	// Bedrock servers default to whitelist/allowlist-on (private); the
	// first Bedrock player is added from Players, so nobody is locked
	// out by the default.
	AllowList *bool `json:"allow_list"`
	// Phase 1 creation options. Seed is shared (Terraria/Java/Bedrock);
	// LevelType/GeneratorSettings/Hardcore are Java-only, AllowCheats
	// and DefaultPermission are Bedrock-only. Cross-edition options are
	// rejected instead of silently copied.
	LevelType         string `json:"level_type"`
	GeneratorSettings string `json:"generator_settings"`
	Hardcore          bool   `json:"hardcore"`
	AllowCheats       *bool  `json:"allow_cheats"`
	DefaultPermission string `json:"default_permission"`
	AcceptEULA        bool   `json:"accept_eula"`
	ArchivePath       string `json:"archive_path"`
	// Phase 2 modded creation: loader adapter + optional pinned build
	// (blank = latest stable for the Minecraft version).
	Loader        string `json:"loader"`
	LoaderVersion string `json:"loader_version"`
}

func (setup officialSetup) terrariaSettings() map[string]string {
	return map[string]string{"world": "Worlds/" + setup.World + ".wld", "worldname": setup.World, "autocreate": setup.WorldSize, "difficulty": setup.Difficulty, "seed": game.ComposeTerrariaSeed(setup.WorldSize, setup.Difficulty, setup.WorldEvil, game.TerrariaSeedSpecial(setup.Seed), setup.Seed), "motd": setup.Message, "maxplayers": strconv.Itoa(setup.MaxPlayers), "password": setup.Password, "port": strconv.Itoa(setup.Port)}
}

// allowList resolves the creation default: explicit choice wins, new
// Java and Bedrock servers are private by default.
func (setup officialSetup) allowList() bool {
	if setup.AllowList != nil {
		return *setup.AllowList
	}
	return setup.ServerType != game.Terraria
}

func (setup *officialSetup) defaults() error {
	setup.DisplayName = strings.TrimSpace(setup.DisplayName)
	setup.ServerPath = strings.TrimSpace(setup.ServerPath)
	setup.World = strings.TrimSpace(setup.World)
	setup.Message = strings.TrimSpace(setup.Message)
	setup.Version = strings.TrimSpace(setup.Version)
	if setup.ServerType != game.VanillaJava && setup.ServerType != game.PaperJava && setup.ServerType != game.ModdedJava && setup.ServerType != game.Bedrock && setup.ServerType != game.Terraria {
		return errors.New("choose Minecraft Vanilla Java, Paper, Modded Java, Bedrock or Terraria")
	}
	setup.Loader = strings.ToLower(strings.TrimSpace(setup.Loader))
	setup.LoaderVersion = strings.TrimSpace(setup.LoaderVersion)
	if setup.ServerType == game.ModdedJava {
		if _, err := minecraft.LoaderAdapterFor(setup.Loader); err != nil {
			return err
		}
		if setup.LoaderVersion != "" && !minecraft.ValidLoaderVersion(setup.LoaderVersion) {
			return errors.New("enter a valid loader version, or leave it blank for the latest stable build")
		}
		if setup.Version == "" {
			return errors.New("choose a Minecraft version for the mod loader")
		}
	} else if setup.Loader != "" || setup.LoaderVersion != "" {
		return errors.New("loader options are for Modded Java creation")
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
	if setup.ServerType == game.Terraria {
		if setup.WorldSize == "" {
			setup.WorldSize = "1"
		}
		if setup.Difficulty == "" {
			setup.Difficulty = "0"
		}
		if setup.MaxPlayers == 0 {
			setup.MaxPlayers = 8
		}
		if setup.Port == 0 {
			setup.Port = 7777
		}
		for key, value := range setup.terrariaSettings() {
			if err := game.ValidateTerrariaValue(key, value); err != nil {
				return err
			}
		}
		return nil
	}
	if setup.Mode == "" {
		setup.Mode = "survival"
	}
	if setup.Mode != "survival" && setup.Mode != "creative" && setup.Mode != "adventure" &&
		!((setup.ServerType == game.VanillaJava || setup.ServerType == game.PaperJava || setup.ServerType == game.ModdedJava) && setup.Mode == "spectator") {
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
	setup.Seed = strings.TrimSpace(setup.Seed)
	setup.LevelType = strings.TrimSpace(setup.LevelType)
	setup.GeneratorSettings = strings.TrimSpace(setup.GeneratorSettings)
	setup.DefaultPermission = strings.TrimSpace(setup.DefaultPermission)
	if len(setup.Seed) > 256 || strings.ContainsAny(setup.Seed, "\r\n\x00") {
		return errors.New("enter a seed up to 256 characters")
	}
	if setup.ServerType == game.VanillaJava || setup.ServerType == game.PaperJava || setup.ServerType == game.ModdedJava {
		if setup.AllowCheats != nil || setup.DefaultPermission != "" {
			return errors.New("allow-cheats and default permission are Bedrock options")
		}
		switch setup.LevelType {
		case "", "normal", "flat", "large_biomes", "amplified", "single_biome_surface":
		default:
			return errors.New("choose a level type: normal, flat, large biomes, amplified or single biome")
		}
		if setup.GeneratorSettings != "" {
			if err := game.ValidateEditorPropertyForVersion(setup.ServerType,
				"generator-settings", setup.GeneratorSettings, true, setup.Version, nil); err != nil {
				return err
			}
		}
		if setup.Hardcore && setup.Mode != "survival" {
			return errors.New("hardcore requires survival game mode")
		}
		if setup.Hardcore {
			setup.Difficulty = "hard"
		}
	} else { // Bedrock
		if setup.LevelType != "" || setup.GeneratorSettings != "" || setup.Hardcore {
			return errors.New("level type, generator settings and hardcore are Java options; Bedrock uses seed, allow-cheats and default permission")
		}
		switch setup.DefaultPermission {
		case "", "visitor", "member", "operator":
		default:
			return errors.New("choose a default player permission: visitor, member or operator")
		}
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
	SHA256    string
	Size      int64
	JavaMajor int
	Version   string
	Build     int // Paper build number, when pinned from Fill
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
	if setup.ServerType == game.PaperJava {
		version := setup.Version
		if version == "" {
			catalog, err := loadPaperCatalog(ctx)
			if err != nil {
				return officialArtifact{}, err
			}
			version = catalog.Latest
		}
		artifact, err := resolvePaperArtifact(ctx, version, maximum)
		if err != nil {
			return officialArtifact{}, err
		}
		if !legacy {
			if _, err := minecraft.ResolveJava(fmt.Sprintf("java-%d", artifact.JavaMajor)); err != nil {
				return officialArtifact{}, fmt.Errorf("Paper %s requires Java %d on this host: %w", version, artifact.JavaMajor, err)
			}
		}
		return artifact, nil
	}
	if setup.ServerType == game.ModdedJava {
		javaMajor, known := minecraft.RequiredJavaForMinecraft(setup.Version)
		if !known {
			return officialArtifact{}, fmt.Errorf("Bonghos does not know which Java Minecraft %s requires, so it will not guess; choose a known release", setup.Version)
		}
		if !legacy {
			if _, err := minecraft.ResolveJava(fmt.Sprintf("java-%d", javaMajor)); err != nil {
				return officialArtifact{}, fmt.Errorf("Minecraft %s requires Java %d on this host: %w", setup.Version, javaMajor, err)
			}
		}
		return officialArtifact{Version: setup.Version, JavaMajor: javaMajor}, nil
	}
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
		if setup.ServerType == game.Bedrock || setup.ServerType == game.Terraria {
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
		return officialArtifact{Version: version, URL: "https://www.minecraft.net" + bedrockBin() + "/bedrock-server-" + version + ".zip"}, nil
	}
	if setup.ServerType == game.Terraria {
		return officialArtifact{}, fmt.Errorf("Terraria %s is no longer the current PC release. Refresh the version list", version)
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
	releaseGate, ok := a.gateOperationCreation(w)
	if !ok {
		return
	}
	defer releaseGate()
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
	if !legacy && setup.ServerType != game.Terraria && !setup.AcceptEULA {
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
	} else if setup.ServerType == game.Terraria {
		host, kind = "terraria.org", "install-terraria"
	} else if setup.ServerType == game.PaperJava {
		host, kind = "fill.papermc.io", "install-paper"
	} else if setup.ServerType == game.ModdedJava {
		host, kind = "", "install-modded-loader"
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
		unlockPath, err = operations.WaitRuntimeLock(r.Context(), a.Home, 0, ".custom-server-path.lock")
		if err != nil {
			writeErr(w, 409, err)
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
	unlock, err := operations.WaitServerLock(r.Context(), a.Home, inst.ID)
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
	if setup.ServerType == game.Terraria {
		queued.GameVersion = artifact.Version
	} else {
		queued.MinecraftVersion = artifact.Version
	}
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
		return officialArtifact{}, errors.New("the official Bedrock ZIP requires an x86-64 host")
	}
	name := strings.TrimSpace(setup.ArchivePath)
	if !filepath.IsAbs(name) || !strings.EqualFold(filepath.Ext(name), ".zip") {
		return officialArtifact{}, errors.New("enter the absolute path of a Bedrock ZIP")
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
	staging, err := os.MkdirTemp(filepath.Join(a.Home, config.DirStaging), "official-")
	if err != nil {
		return err
	}
	defer files.RemoveTree(staging)
	root := filepath.Join(staging, "server")
	if err := os.Mkdir(root, 0o750); err != nil {
		return err
	}
	filename := filepath.Join(root, "server.jar")
	p, _ := game.Lookup(inst.ServerType)
	if p.ID == game.Bedrock || p.ID == game.Terraria {
		filename = filepath.Join(staging, "server.zip")
	}
	if p.ID == game.ModdedJava {
		// Loader adapter install (Fabric/Forge/NeoForge separately):
		// official installer, SHA-256 verified, run only for this
		// explicit creation in the staging folder.
		loaderVersion, script, err := a.installLoader(ctx, opID, root, setup.Loader, setup.Version, setup.LoaderVersion, artifact.JavaMajor)
		if err != nil {
			return err
		}
		inst.Modloader, inst.ModloaderVersion, inst.StartupScript = setup.Loader, loaderVersion, script
		inst.JVMConfigurationSource = "user_jvm_args.txt"
	} else if setup.ArchivePath != "" {
		a.Operations.SetStage(opID, "receiving_upload", "Copying the server ZIP")
		if err := copyFileProgress(ctx, setup.ArchivePath, filename, a.Cfg.MaxArchiveBytes, a.Cfg.FreeSpaceReserveMB<<20, func(done, total int64) {
			a.Operations.Progress(opID, done, total)
		}); err != nil {
			return err
		}
	} else if err := a.downloadOfficial(ctx, opID, artifact, filename); err != nil {
		return err
	}
	if p.ID == game.Bedrock || p.ID == game.Terraria {
		a.Operations.SetStage(opID, "extracting", "Extracting the "+p.Name+" dedicated server")
		if err := files.ExtractContext(ctx, filename, root, files.Limits{
			MaxBytes: a.Cfg.MaxArchiveBytes, MaxFiles: a.Cfg.MaxArchiveFiles, FreeSpaceReserve: a.Cfg.FreeSpaceReserveMB << 20,
		}, nil); err != nil {
			return err
		}
	}
	if p.ID == game.Terraria {
		root = filepath.Join(p.Root(root), game.DistributionFolder())
		if v := game.TerrariaVersion(root); v == "" || v != artifact.Version {
			return errors.New("Terraria version does not match the selected release")
		}
	}
	if p.ID != game.ModdedJava {
		if err := p.Prepare(root); err != nil {
			return err
		}
	}
	if p.ID == game.PaperJava {
		if err := writePaperLock(root, paperLock{
			MinecraftVersion: artifact.Version, Build: artifact.Build, Channel: "STABLE",
			SHA256: artifact.SHA256, DownloadHost: "fill-data.papermc.io",
		}); err != nil {
			return err
		}
		inst.Modloader, inst.ModloaderVersion = "paper", paperBuildLabel(artifact.Build)
	}
	if err := writeOfficialSettings(root, setup); err != nil {
		return err
	}
	if p.ID == game.VanillaJava || p.ID == game.PaperJava || p.ID == game.ModdedJava {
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
	if p.ID != game.Terraria {
		inst.MinecraftVersion = artifact.Version
	}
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
		if err := files.StageIntoEmpty(ctx, root, dest, a.archiveLimits(), nil, nil); err != nil {
			_ = files.RemoveTree(dest)
			return err
		}
		if err := a.recordMount(inst); err != nil {
			_ = files.RemoveTree(dest)
			return err
		}
	} else if err := os.Rename(root, dest); err != nil {
		return err
	}
	return nil
}

// officialFetch picks the artifact download client for an official
// artifact URL. Paper jars must go through the artifact client, not the
// short-timeout Fill metadata client.
func officialFetch(raw string) (func(context.Context, string) (*http.Response, error), string) {
	if strings.HasPrefix(raw, terrariaAPI) {
		return fetchTerraria, "Terraria"
	}
	if strings.HasPrefix(raw, "https://fill-data.papermc.io/") ||
		strings.HasPrefix(raw, "https://fill.papermc.io/") {
		return fetchPaperArtifact, "Paper"
	}
	return fetchMojang, "Minecraft"
}

func (a *App) downloadOfficial(ctx context.Context, opID string, artifact officialArtifact, filename string) error {
	// The stall reader below cancels this context, so it must be the
	// context the request itself runs under.
	ctx, cancelDownload := context.WithCancel(ctx)
	defer cancelDownload()
	fetch, provider := officialFetch(artifact.URL)
	a.Operations.SetStage(opID, operations.StageConnecting, "Connecting to "+provider)
	response, err := fetch(ctx, artifact.URL)
	if err != nil {
		return fmt.Errorf("could not download %s %s: %w", provider, artifact.Version, err)
	}
	defer response.Body.Close()
	limit := a.Cfg.MaxArchiveBytes
	if artifact.Size > 0 {
		limit = artifact.Size
	}
	if response.ContentLength > limit {
		return errors.New(provider + " download exceeds the configured size limit")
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
	endDownload := a.Operations.BeginDownload(opID, "Downloading "+provider+" "+artifact.Version)
	defer endDownload()
	a.Operations.Progress(opID, 0, total)
	hash := sha1.New() // Minecraft supplies SHA-1 for the official Java archive.
	sha256Hash := sha256.New()
	writer := io.MultiWriter(file, hash, sha256Hash)
	// Same body-progress deadline as archive downloads: a stalled
	// official download fails instead of holding its slot. The pause
	// wait stays outside the stall reader.
	reader := download.ControlledReader(ctx, download.StallReader(ctx, cancelDownload,
		io.LimitReader(response.Body, limit+1), download.DefaultOptions().IdleTimeout), func(ctx context.Context) error {
		return a.Operations.WaitForDownload(ctx, opID)
	})
	buffer := make([]byte, 1<<20)
	last := time.Now()
	var received int64
	for {
		n, readErr := reader.Read(buffer)
		if received+int64(n) > limit {
			return errors.New(provider + " download exceeds the configured size limit")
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
	if received == 0 || (artifact.Size > 0 && received != artifact.Size) ||
		(artifact.SHA1 != "" && !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), artifact.SHA1)) ||
		(artifact.SHA256 != "" && !strings.EqualFold(hex.EncodeToString(sha256Hash.Sum(nil)), artifact.SHA256)) {
		return errors.New("the official download failed its size or checksum check")
	}
	if officialDigestURL(artifact.URL) {
		if err := a.checkOfficialDigest(ctx, artifact.URL, hex.EncodeToString(sha256Hash.Sum(nil))); err != nil {
			return err
		}
	}
	a.Operations.Progress(opID, received, total)
	return file.Close()
}

// javaLevelTypeValue maps the canonical creation choice to the spelling
// the selected version expects (namespaced from 1.19, legacy before).
func javaLevelTypeValue(choice, version string) string {
	if choice == "" {
		return ""
	}
	modern := map[string]string{
		"normal": "minecraft:normal", "flat": "minecraft:flat",
		"large_biomes": "minecraft:large_biomes", "amplified": "minecraft:amplified",
		"single_biome_surface": "minecraft:single_biome_surface",
	}
	legacy := map[string]string{
		"normal": "DEFAULT", "flat": "FLAT",
		"large_biomes": "LARGEBIOMES", "amplified": "AMPLIFIED",
		"single_biome_surface": "FLAT",
	}
	if game.VersionAtLeast(version, "1.19") {
		return modern[choice]
	}
	return legacy[choice]
}

func writeOfficialSettings(root string, setup officialSetup) error {
	if setup.ServerType == game.Terraria {
		if err := os.MkdirAll(filepath.Join(root, "Worlds"), 0750); err != nil {
			return err
		}
		return game.WriteTerrariaSettings(root, setup.terrariaSettings())
	}
	properties := map[string]string{
		"level-name": setup.World, "gamemode": setup.Mode, "difficulty": setup.Difficulty,
		"server-port": strconv.Itoa(setup.Port), "max-players": strconv.Itoa(setup.MaxPlayers), "online-mode": "true",
	}
	if setup.Seed != "" {
		properties["level-seed"] = setup.Seed
	}
	if setup.ServerType == game.Bedrock {
		if setup.AllowCheats != nil {
			properties["allow-cheats"] = strconv.FormatBool(*setup.AllowCheats)
		}
		if setup.DefaultPermission != "" {
			properties["default-player-permission-level"] = setup.DefaultPermission
		}
		properties["server-name"] = setup.Message
		properties["allow-list"] = strconv.FormatBool(setup.allowList())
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
		if value := javaLevelTypeValue(setup.LevelType, setup.Version); value != "" {
			properties["level-type"] = value
		}
		if setup.GeneratorSettings != "" {
			properties["generator-settings"] = setup.GeneratorSettings
		}
		if setup.Hardcore {
			properties["hardcore"] = "true"
		}
		properties["motd"] = setup.Message
		properties["white-list"] = strconv.FormatBool(setup.allowList())
		properties["enforce-whitelist"] = strconv.FormatBool(setup.allowList())
		if setup.AcceptEULA {
			if err := os.WriteFile(filepath.Join(root, "eula.txt"), []byte("eula=true\n"), 0o640); err != nil {
				return err
			}
		}
	}
	profile, _ := game.Lookup(setup.ServerType)
	for key, value := range properties {
		if err := minecraft.WritePropertyEdition(root, profile.Edition(), key, value); err != nil {
			return err
		}
	}
	return nil
}

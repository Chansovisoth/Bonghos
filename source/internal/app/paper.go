package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/download"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
)

// Paper MVP: pinned stable build from PaperMC's Fill v3 API
// (fill.papermc.io; the v2 API is retired), SHA-256 verified download,
// plugins/ folder, sibling-aware backup (existing world scope), and
// jar-only updates through the existing protected-backup transaction.
// No bespoke YAML editor: Paper config is edited through Files.

const paperFillBase = "https://fill.papermc.io/v3/projects/paper"

// Metadata (Fill JSON) stays on a short total timeout. The server jar is
// tens of megabytes, so the artifact client gets the same generous bound
// as the other official downloads instead of dying mid-body on slower
// links; the install/update operation context still bounds the transfer.
var paperHTTP = download.ProviderClient(30*time.Second, true)
var paperArtifactHTTP = download.ProviderClient(10*time.Minute, true)

var paperVersionPattern = regexp.MustCompile(`^[0-9][0-9A-Za-z.+_-]{0,31}$`)

// paperLock pins exactly which Paper build is installed.
type paperLock struct {
	MinecraftVersion string `json:"minecraft_version"`
	Build            int    `json:"build"`
	Channel          string `json:"channel"`
	SHA256           string `json:"sha256"`
	DownloadHost     string `json:"download_host"`
	InstalledAt      string `json:"installed_at"`
}

func paperLockPath(root string) string {
	return filepath.Join(root, ".bonghos", "paper-lock.json")
}

func writePaperLock(root string, lock paperLock) error {
	if lock.InstalledAt == "" {
		lock.InstalledAt = time.Now().UTC().Format(time.RFC3339)
	}
	data, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(root, ".bonghos"), 0o750); err != nil {
		return err
	}
	return config.AtomicWrite(paperLockPath(root), append(data, '\n'), 0o640)
}

func readPaperLock(root string) (paperLock, bool) {
	data, err := os.ReadFile(paperLockPath(root))
	if err != nil {
		return paperLock{}, false
	}
	var lock paperLock
	if json.Unmarshal(data, &lock) != nil || lock.Build <= 0 {
		return paperLock{}, false
	}
	return lock, true
}

func paperURLAllowed(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	switch u.Hostname() {
	case "fill.papermc.io", "fill-data.papermc.io":
		return true
	}
	return false
}

func fetchPaper(ctx context.Context, raw string) (*http.Response, error) {
	return fetchPaperWith(ctx, raw, paperHTTP)
}

// fetchPaperArtifact downloads the server jar from fill-data; see
// paperArtifactHTTP for why it does not share the metadata timeout.
func fetchPaperArtifact(ctx context.Context, raw string) (*http.Response, error) {
	return fetchPaperWith(ctx, raw, paperArtifactHTTP)
}

func fetchPaperWith(ctx context.Context, raw string, client *http.Client) (*http.Response, error) {
	u, err := url.Parse(raw)
	if err != nil || !paperURLAllowed(u) {
		return nil, errors.New("invalid PaperMC download URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	// Fill requires a descriptive User-Agent.
	req.Header.Set("User-Agent", "Bonghos/1.0 (+https://github.com/Chansovisoth/Bonghos)")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("PaperMC returned HTTP %d", res.StatusCode)
	}
	return res, nil
}

func readPaperJSON(ctx context.Context, raw string, target any) error {
	res, err := fetchPaper(ctx, raw)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(target)
}

// parsePaperCatalog flattens Fill's grouped version map, newest first,
// dropping pre-release/rc entries (stable channel is checked per build
// at resolve time; a version with no stable build errors actionably).
func parsePaperCatalog(data []byte) (officialCatalog, error) {
	var payload struct {
		Versions map[string][]string `json:"versions"`
	}
	if err := json.Unmarshal(data, &payload); err != nil || len(payload.Versions) == 0 {
		return officialCatalog{}, errors.New("PaperMC did not publish a version list")
	}
	groups := make([]string, 0, len(payload.Versions))
	for group := range payload.Versions {
		groups = append(groups, group)
	}
	sort.Slice(groups, func(i, j int) bool {
		return minecraft.CompareVersions(groups[i], groups[j]) > 0
	})
	result := officialCatalog{}
	for _, group := range groups {
		for _, version := range payload.Versions[group] {
			if !paperVersionPattern.MatchString(version) ||
				strings.Contains(version, "-rc") || strings.Contains(version, "-pre") {
				continue
			}
			result.Versions = append(result.Versions, officialVersion{ID: version, Channel: "stable"})
		}
	}
	if len(result.Versions) == 0 {
		return officialCatalog{}, errors.New("PaperMC did not publish a stable version")
	}
	result.Latest = result.Versions[0].ID
	return result, nil
}

func loadPaperCatalog(ctx context.Context) (officialCatalog, error) {
	res, err := fetchPaper(ctx, paperFillBase)
	if err != nil {
		return officialCatalog{}, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return officialCatalog{}, err
	}
	return parsePaperCatalog(data)
}

type paperBuild struct {
	ID        int    `json:"id"`
	Channel   string `json:"channel"`
	Downloads map[string]struct {
		Name      string            `json:"name"`
		Checksums map[string]string `json:"checksums"`
		Size      int64             `json:"size"`
		URL       string            `json:"url"`
	} `json:"downloads"`
}

// parsePaperBuilds picks the highest STABLE build. ALPHA/BETA builds
// (including /builds/latest) are never pinned silently.
func parsePaperBuilds(data []byte, version string, maximum int64) (officialArtifact, error) {
	var builds []paperBuild
	if err := json.Unmarshal(data, &builds); err != nil {
		return officialArtifact{}, errors.New("PaperMC build list could not be read")
	}
	var best *paperBuild
	for i := range builds {
		if builds[i].Channel != "STABLE" {
			continue
		}
		if best == nil || builds[i].ID > best.ID {
			best = &builds[i]
		}
	}
	if best == nil {
		return officialArtifact{}, fmt.Errorf(
			"Paper has no stable build for Minecraft %s yet; choose an older Minecraft version with a stable Paper build", version)
	}
	downloadInfo, ok := best.Downloads["server:default"]
	if !ok || downloadInfo.Size <= 0 || downloadInfo.Size > maximum ||
		len(downloadInfo.Checksums["sha256"]) != 64 {
		return officialArtifact{}, errors.New("the selected Paper build has no verifiable server download")
	}
	u, err := url.Parse(downloadInfo.URL)
	if err != nil || !paperURLAllowed(u) {
		return officialArtifact{}, errors.New("PaperMC returned an unexpected download host")
	}
	javaMajor, known := minecraft.RequiredJavaForMinecraft(version)
	if !known {
		return officialArtifact{}, fmt.Errorf(
			"Bonghos does not know which Java Minecraft %s requires, so it will not guess; choose a known release", version)
	}
	return officialArtifact{
		URL: downloadInfo.URL, SHA256: strings.ToLower(downloadInfo.Checksums["sha256"]),
		Size: downloadInfo.Size, JavaMajor: javaMajor, Version: version, Build: best.ID,
	}, nil
}

func resolvePaperArtifact(ctx context.Context, version string, maximum int64) (officialArtifact, error) {
	if !paperVersionPattern.MatchString(version) {
		return officialArtifact{}, errors.New("choose a valid Paper Minecraft version")
	}
	res, err := fetchPaper(ctx, paperFillBase+"/versions/"+url.PathEscape(version)+"/builds?channel=STABLE")
	if err != nil {
		return officialArtifact{}, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return officialArtifact{}, err
	}
	return parsePaperBuilds(data, version, maximum)
}

// paperUpdateReleases lists newer Minecraft versions plus the installed
// version when a newer stable build exists for it.
func (a *App) paperUpdateReleases(ctx context.Context, installed string, root string) (updateVersions, error) {
	options := updateVersions{Installed: installed, Releases: []string{}}
	if installed == "" {
		if lock, ok := readPaperLock(root); ok {
			installed = lock.MinecraftVersion
			options.Installed = installed
		}
	}
	if installed == "" {
		installed = vanillaJarVersion(filepath.Join(root, "server.jar"))
		options.Installed = installed
	}
	if installed == "" {
		return options, errors.New("Bonghos could not identify the installed Paper version")
	}
	catalog, err := loadPaperCatalog(ctx)
	if err != nil {
		return options, err
	}
	for _, entry := range catalog.Versions {
		if minecraft.CompareVersions(entry.ID, installed) > 0 {
			options.Releases = append(options.Releases, entry.ID)
		}
	}
	// Same-version build update (e.g. build 59 -> 60).
	if artifact, err := resolvePaperArtifact(ctx, installed, a.Cfg.MaxArchiveBytes); err == nil {
		if lock, ok := readPaperLock(root); !ok || artifact.Build > lock.Build {
			options.Releases = append(options.Releases, installed)
		}
	}
	return options, nil
}

func paperBuildLabel(build int) string { return strconv.Itoa(build) }

var _ = game.PaperJava

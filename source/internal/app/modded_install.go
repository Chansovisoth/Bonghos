package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/download"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
)

// Modded installation: separate Fabric/Forge/NeoForge installer
// adapters and .mrpack installation. Installers are downloaded from
// the loader's official host, verified against its published SHA-256,
// and run only inside the staging folder for an explicit create or
// pack-install action. Pack scripts are never auto-run on inspection
// or import; the generated/selected startup script runs only when the
// user starts the server.

func providerJSONClient(allowedHosts ...string) *http.Client {
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: download.ProviderTransport(download.PublicProviderDialer()),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 4 || req.URL.Scheme != "https" || req.URL.User != nil {
				return errors.New("invalid provider redirect")
			}
			for _, host := range allowedHosts {
				if strings.EqualFold(req.URL.Hostname(), host) {
					return nil
				}
			}
			return errors.New("provider redirect to an unexpected host")
		},
	}
}

func fetchProviderJSON(ctx context.Context, raw string, allowedHosts ...string) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return nil, errors.New("invalid provider URL")
	}
	ok := false
	for _, host := range allowedHosts {
		if strings.EqualFold(u.Hostname(), host) {
			ok = true
		}
	}
	if !ok {
		return nil, errors.New("provider host is not allowlisted")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Bonghos/1.0 (+https://github.com/Chansovisoth/Bonghos)")
	res, err := providerJSONClient(allowedHosts...).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("provider returned HTTP %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 8<<20))
}

// resolveLoaderVersion fills a blank loader version with the latest
// stable build for the Minecraft version, per loader.
func resolveLoaderVersion(ctx context.Context, loader, mc, pinned string) (string, error) {
	if pinned != "" {
		return pinned, nil
	}
	switch loader {
	case "fabric":
		data, err := fetchProviderJSON(ctx,
			"https://meta.fabricmc.net/v2/versions/loader/"+url.PathEscape(mc), "meta.fabricmc.net")
		if err != nil {
			return "", fmt.Errorf("could not load Fabric loader versions: %w", err)
		}
		return minecraft.ParseFabricLoaderVersions(data)
	case "forge":
		data, err := fetchProviderJSON(ctx,
			"https://files.minecraftforge.net/net/minecraftforge/forge/promotions_slim.json",
			"files.minecraftforge.net")
		if err != nil {
			return "", fmt.Errorf("could not load Forge versions: %w", err)
		}
		return minecraft.ParseForgePromotions(data, mc)
	case "neoforge":
		data, err := fetchProviderJSON(ctx,
			"https://maven.neoforged.net/api/maven/versions/releases/net%2Fneoforged%2Fneoforge",
			"maven.neoforged.net")
		if err != nil {
			return "", fmt.Errorf("could not load NeoForge versions: %w", err)
		}
		return minecraft.ParseNeoForgeVersions(data, mc)
	}
	return "", fmt.Errorf("choose a mod loader: fabric, forge or neoforge")
}

// downloadVerified fetches one file through the SSRF-guarded downloader
// (host allowlist, public-address dialer, redirect revalidation) and
// verifies its SHA-256 before moving it into place. The hash is
// mandatory: every provider download Bonghos installs is hash-verified
// (Paper/loader SHA-256, Vanilla SHA-1, .mrpack SHA-512/SHA-1, Bedrock/
// Terraria trust-on-first-use SHA-256, Hytale downloader pinned SHA-256).
// The one caller whose hash is not SHA-256 (.mrpack files) must use
// downloadStaged and verify the pack hashes before publishing.
func (a *App) downloadVerified(ctx context.Context, opID, rawURL, dest string,
	allowedHosts []string, wantSHA256 string, maxBytes int64) error {
	if len(wantSHA256) != 64 {
		return errors.New("refusing to download without a SHA-256 hash to verify against")
	}
	return a.downloadStaged(ctx, opID, rawURL, dest, allowedHosts, wantSHA256, maxBytes)
}

// downloadStaged is downloadVerified without the mandatory-hash guard;
// callers must verify the downloaded file themselves before publishing.
func (a *App) downloadStaged(ctx context.Context, opID, rawURL, dest string,
	allowedHosts []string, wantSHA256 string, maxBytes int64) error {
	stage, err := os.MkdirTemp(filepath.Join(a.Home, config.DirStaging), "download-")
	if err != nil {
		return err
	}
	defer files.RemoveTree(stage)
	opts := a.archiveDownloadOptions()
	opts.TrustedHosts = allowedHosts
	opts.AllowInsecureHTTP = false
	if maxBytes > 0 {
		opts.MaxBytes = maxBytes
	}
	opts.WaitForTransfer = func(ctx context.Context) error {
		return a.Operations.WaitForDownload(ctx, opID)
	}
	result, err := download.Fetch(ctx, rawURL, stage, opts, func(done, total int64) {
		a.Operations.Progress(opID, done, max(total, 0))
	})
	if err != nil {
		return errors.New("download failed; check the host connection and try again")
	}
	if wantSHA256 != "" {
		got, err := fileSHA256(result.Path)
		if err != nil {
			return err
		}
		if !strings.EqualFold(got, wantSHA256) {
			return errors.New("download failed its SHA-256 hash check; refusing to install it")
		}
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return err
	}
	if err := os.Rename(result.Path, dest); err != nil {
		// Cross-device staging: copy instead.
		return copyFileProgress(ctx, result.Path, dest, opts.MaxBytes,
			a.Cfg.FreeSpaceReserveMB<<20, nil)
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// installLoader runs one loader adapter into root and returns the
// resolved loader version and the startup script to select.
func (a *App) installLoader(ctx context.Context, opID, root, loader, mc, pinned string, javaMajor int) (string, string, error) {
	adapter, err := minecraft.LoaderAdapterFor(loader)
	if err != nil {
		return "", "", err
	}
	loaderVersion, err := resolveLoaderVersion(ctx, loader, mc, pinned)
	if err != nil {
		return "", "", err
	}
	var jarURL, shaURL string
	var hosts []string
	if loader == "fabric" {
		data, err := fetchProviderJSON(ctx, "https://meta.fabricmc.net/v2/versions/installer", "meta.fabricmc.net")
		if err != nil {
			return "", "", fmt.Errorf("could not load Fabric installer versions: %w", err)
		}
		installerVersion, err := minecraft.ParseFabricInstallerVersions(data)
		if err != nil {
			return "", "", err
		}
		jarURL, shaURL, err = minecraft.FabricInstallerURL(installerVersion)
		if err != nil {
			return "", "", err
		}
		hosts = []string{"maven.fabricmc.net"}
	} else {
		jarURL, shaURL, err = adapter.InstallerURL(mc, loaderVersion)
		if err != nil {
			return "", "", err
		}
		u, _ := url.Parse(jarURL)
		hosts = []string{u.Hostname()}
	}
	a.Operations.SetStage(opID, "downloading_loader",
		fmt.Sprintf("Downloading the %s %s installer", loader, loaderVersion))
	shaData, err := fetchProviderJSON(ctx, shaURL, hosts...)
	if err != nil {
		return "", "", fmt.Errorf("could not load the %s installer checksum: %w", loader, err)
	}
	wantSHA := strings.Fields(string(shaData))
	if len(wantSHA) == 0 || len(wantSHA[0]) != 64 {
		return "", "", fmt.Errorf("the %s installer checksum is not published in the expected form", loader)
	}
	installerPath := filepath.Join(root, ".bonghos-installer.jar")
	if err := a.downloadVerified(ctx, opID, jarURL, installerPath, hosts, wantSHA[0], 256<<20); err != nil {
		return "", "", err
	}
	defer os.Remove(installerPath)

	javaPath, err := minecraft.ResolveJava(fmt.Sprintf("java-%d", javaMajor))
	if err != nil {
		return "", "", fmt.Errorf("Minecraft %s requires Java %d on this host: %w", mc, javaMajor, err)
	}
	a.Operations.SetStage(opID, "installing_loader",
		fmt.Sprintf("Installing %s %s for Minecraft %s", loader, loaderVersion, mc))
	runCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(runCtx, javaPath, adapter.InstallArgs(installerPath, mc, loaderVersion)...)
	cmd.Dir = root
	cmd.Env = loaderInstallEnv(javaPath)
	var output bytes.Buffer
	cmd.Stdout = &limitedWriter{buf: &output, max: 64 << 10}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Run(); err != nil {
		return "", "", fmt.Errorf("the %s installer failed: %w\n%s", loader, err, tailLines(output.String(), 12))
	}
	a.opLog(opID, "%s installer output:\n%s", loader, output.String())

	script, err := finishLoaderInstall(root, loader, adapter)
	if err != nil {
		return "", "", err
	}
	return loaderVersion, script, nil
}

func loaderInstallEnv(javaPath string) []string {
	env := []string{"JAVA=" + javaPath, "JAVA_HOME=" + filepath.Dir(filepath.Dir(javaPath))}
	if runtime.GOOS == "windows" {
		for _, key := range []string{"SystemRoot", "TEMP", "TMP", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "ProgramFiles", "COMSPEC", "PATHEXT"} {
			if value := os.Getenv(key); value != "" {
				env = append(env, key+"="+value)
			}
		}
		return append(env, "PATH="+filepath.Dir(javaPath)+";"+filepath.Join(os.Getenv("SystemRoot"), "System32"))
	}
	if home := os.Getenv("HOME"); filepath.IsAbs(home) {
		env = append(env, "HOME="+home)
	}
	return append(env, "PATH="+filepath.Dir(javaPath)+":/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8")
}

type limitedWriter struct {
	buf *bytes.Buffer
	max int
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if w.buf.Len() < w.max {
		room := w.max - w.buf.Len()
		if len(p) > room {
			w.buf.Write(p[:room])
		} else {
			w.buf.Write(p)
		}
	}
	return len(p), nil
}

func tailLines(text string, count int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return strings.Join(lines, "\n")
}

// finishLoaderInstall verifies installer output, ensures JVM memory
// settings exist, and selects (or writes, for Fabric) the launcher.
func finishLoaderInstall(root, loader string, adapter minecraft.LoaderAdapter) (string, error) {
	if err := os.MkdirAll(filepath.Join(root, "mods"), 0o750); err != nil {
		return "", err
	}
	if err := ensureUserJVMArgs(root); err != nil {
		return "", err
	}
	if loader == "fabric" {
		for _, name := range []string{"fabric-server-launch.jar", "server.jar"} {
			if info, err := os.Lstat(filepath.Join(root, name)); err != nil || !info.Mode().IsRegular() {
				return "", fmt.Errorf("the Fabric installer did not produce %s", name)
			}
		}
		name, content := adapter.StartupScript()
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o750); err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(root, "run.bat"), []byte(minecraft.FabricWindowsScript()), 0o640); err != nil {
			return "", err
		}
		if runtime.GOOS == "windows" {
			return "run.bat", nil
		}
		return name, nil
	}
	// Forge/NeoForge installers generate run.sh/run.bat (Forge 1.17+).
	preferred := "run.sh"
	if runtime.GOOS == "windows" {
		preferred = "run.bat"
	}
	for _, name := range append([]string{preferred}, adapter.GeneratedScripts()...) {
		if info, err := os.Lstat(filepath.Join(root, name)); err == nil && info.Mode().IsRegular() {
			if runtime.GOOS != "windows" {
				_ = os.Chmod(filepath.Join(root, name), 0o750)
			}
			return name, nil
		}
	}
	return "", fmt.Errorf("the %s installer did not generate a startup script; Bonghos supports the Forge 1.17+ / NeoForge installer layout (run.sh/run.bat). Import a ready server pack for older builds", loader)
}

func ensureUserJVMArgs(root string) error {
	path := filepath.Join(root, "user_jvm_args.txt")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if strings.Contains(string(data), "-Xmx") {
		return nil
	}
	content := string(data)
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += "# Memory set by Bonghos; edit here or in Configuration.\n-Xms512M\n-Xmx2G\n"
	return os.WriteFile(path, []byte(content), 0o640)
}

// --- .mrpack installation -------------------------------------------------

type packLock struct {
	Source           string   `json:"source"`
	Name             string   `json:"name"`
	VersionID        string   `json:"version_id"`
	MinecraftVersion string   `json:"minecraft_version"`
	Loader           string   `json:"loader"`
	LoaderVersion    string   `json:"loader_version"`
	InstalledFiles   []string `json:"installed_files"`
	SkippedClient    []string `json:"skipped_client_only_files"`
	OverrideFiles    int      `json:"override_files"`
	Warnings         []string `json:"warnings,omitempty"`
	InstalledAt      string   `json:"installed_at"`
}

// installMrpackInto builds a server in root from an extracted .mrpack:
// hash-verified server files, then overrides/, then server-overrides/
// (later layers win). client-overrides/ is never installed. Protected
// paths (eula.txt, .bonghos/) cannot be planted by overrides.
func (a *App) installMrpackInto(ctx context.Context, opID, packDir, root string,
	inspection minecraft.PackInspection) (packLock, error) {
	indexData, err := os.ReadFile(filepath.Join(packDir, "modrinth.index.json"))
	if err != nil {
		// One wrapping folder is allowed, mirroring pack sniffing.
		entries, _ := os.ReadDir(packDir)
		for _, entry := range entries {
			if entry.IsDir() {
				indexData, err = os.ReadFile(filepath.Join(packDir, entry.Name(), "modrinth.index.json"))
				if err == nil {
					packDir = filepath.Join(packDir, entry.Name())
					break
				}
			}
		}
		if err != nil {
			return packLock{}, errors.New("modrinth.index.json is missing from the .mrpack")
		}
	}
	index, err := minecraft.ParseMrpackIndex(indexData)
	if err != nil {
		return packLock{}, err
	}
	loader, loaderVersion, err := index.Loader()
	if err != nil {
		return packLock{}, err
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return packLock{}, err
	}
	install, skipped := index.ServerFiles()
	lock := packLock{
		Source: "modrinth-mrpack", Name: index.Name, VersionID: index.VersionID,
		MinecraftVersion: index.MinecraftVersion(), Loader: loader, LoaderVersion: loaderVersion,
		Warnings: inspection.Warnings, InstalledAt: time.Now().UTC().Format(time.RFC3339),
	}
	for _, file := range skipped {
		lock.SkippedClient = append(lock.SkippedClient, file.Path)
	}
	hosts := append(append([]string{}, minecraft.MrpackDownloadHosts...),
		"objects.githubusercontent.com", "release-assets.githubusercontent.com")
	for i, file := range install {
		if protectedPackPath(file.Path) {
			// Indexed files get the same protection as overrides: a pack
			// cannot plant EULA acceptance or Bonghos-internal files.
			lock.Warnings = append(lock.Warnings, "Skipped protected pack file "+file.Path+".")
			continue
		}
		a.Operations.SetStage(opID, "downloading_pack_files",
			fmt.Sprintf("Downloading pack file %d of %d: %s", i+1, len(install), file.Path))
		dest := filepath.Join(root, filepath.FromSlash(file.Path))
		var lastErr error
		for _, raw := range file.Downloads {
			// Download to a temp name, verify hashes, then publish.
			tmp := dest + ".bonghos-partial"
			_ = os.Remove(tmp)
			// Pack SHA-512/SHA-1 verified below, before publish.
			if err := a.downloadStaged(ctx, opID, raw, tmp, hosts, "", a.Cfg.MaxArchiveBytes); err != nil {
				lastErr = err
				continue
			}
			if err := minecraft.VerifyMrpackFile(tmp, file); err != nil {
				_ = os.Remove(tmp)
				lastErr = err
				continue
			}
			if err := os.Rename(tmp, dest); err != nil {
				lastErr = err
				continue
			}
			lastErr = nil
			break
		}
		if lastErr != nil {
			return packLock{}, lastErr
		}
		lock.InstalledFiles = append(lock.InstalledFiles, file.Path)
	}
	for _, layer := range []string{"overrides", "server-overrides"} {
		count, warnings, err := copyOverrideLayer(filepath.Join(packDir, layer), root, a.Cfg.MaxArchiveBytes)
		if err != nil {
			return packLock{}, err
		}
		lock.OverrideFiles += count
		lock.Warnings = append(lock.Warnings, warnings...)
	}
	javaMajor, known := minecraft.RequiredJavaForMinecraft(index.MinecraftVersion())
	if !known {
		return packLock{}, fmt.Errorf("Bonghos does not know which Java Minecraft %s requires, so it will not guess", index.MinecraftVersion())
	}
	_, script, err := a.installLoader(ctx, opID, root, loader, index.MinecraftVersion(), loaderVersion, javaMajor)
	if err != nil {
		return packLock{}, err
	}
	// New servers are private by default; never plant EULA acceptance.
	if _, err := os.Lstat(filepath.Join(root, "server.properties")); errors.Is(err, fs.ErrNotExist) {
		if err := os.WriteFile(filepath.Join(root, "server.properties"),
			[]byte("white-list=true\nenforce-whitelist=true\nonline-mode=true\n"), 0o640); err != nil {
			return packLock{}, err
		}
	}
	lock.Warnings = append(lock.Warnings,
		"Accept the Minecraft EULA in Configuration before the first start; Bonghos does not accept it for you.",
		"Startup script "+script+" was generated/selected by Bonghos. Scripts shipped in the pack were copied as data only and were not run during installation.")
	if err := os.MkdirAll(filepath.Join(root, ".bonghos"), 0o750); err != nil {
		return packLock{}, err
	}
	data, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return packLock{}, err
	}
	if err := config.AtomicWrite(filepath.Join(root, ".bonghos", "pack-lock.json"),
		append(data, '\n'), 0o640); err != nil {
		return packLock{}, err
	}
	return lock, nil
}

func protectedPackPath(relSlash string) bool {
	// Case-insensitive: on Windows a differently cased entry is the
	// same file the EULA check reads.
	lower := strings.ToLower(relSlash)
	return lower == "eula.txt" || strings.HasPrefix(lower, ".bonghos/") ||
		lower == "forwarding.secret"
}

func copyOverrideLayer(src, root string, maxBytes int64) (int, []string, error) {
	info, err := os.Lstat(src)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil, nil
	}
	if err != nil || !info.IsDir() {
		return 0, nil, errors.New("pack overrides must be a directory")
	}
	count := 0
	var total int64
	var warnings []string
	err = filepath.WalkDir(src, func(p string, entry fs.DirEntry, err error) error {
		if err != nil || p == src {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if entry.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("pack overrides contain a symbolic link (%s); refusing", relSlash)
		}
		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(root, rel), 0o750)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("pack overrides contain a non-regular file (%s); refusing", relSlash)
		}
		if protectedPackPath(relSlash) {
			warnings = append(warnings, "Skipped protected override file "+relSlash+".")
			return nil
		}
		fileInfo, err := entry.Info()
		if err != nil {
			return err
		}
		total += fileInfo.Size()
		if maxBytes > 0 && total > maxBytes {
			return files.ErrTooLarge
		}
		dest := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		mode := os.FileMode(0o640)
		if info, err := os.Stat(dest); err == nil {
			mode &= info.Mode().Perm()
			_ = os.Chmod(dest, mode|0o200)
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
		if err != nil {
			in.Close()
			return err
		}
		_ = out.Chmod(mode)
		_, copyErr := io.Copy(out, in)
		closeErr := errors.Join(in.Close(), out.Close())
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		count++
		return nil
	})
	return count, warnings, err
}

var _ = instance.Instance{}

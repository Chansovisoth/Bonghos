package minecraft

import (
	"crypto/sha1"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Modrinth .mrpack support (formatVersion 1). The index lists files to
// download with hashes and per-side env flags; overrides/ applies to
// both sides, server-overrides/ layers after it on a server, and
// client-overrides/ is never installed on a server. Pack scripts inside
// overrides are copied as data only and are never executed by Bonghos
// during inspection or installation.

type MrpackEnv struct {
	Client string `json:"client"`
	Server string `json:"server"`
}

type MrpackFile struct {
	Path      string            `json:"path"`
	Hashes    map[string]string `json:"hashes"`
	Env       *MrpackEnv        `json:"env,omitempty"`
	Downloads []string          `json:"downloads"`
	FileSize  int64             `json:"fileSize"`
}

type MrpackIndex struct {
	FormatVersion int               `json:"formatVersion"`
	Game          string            `json:"game"`
	VersionID     string            `json:"versionId"`
	Name          string            `json:"name"`
	Summary       string            `json:"summary,omitempty"`
	Files         []MrpackFile      `json:"files"`
	Dependencies  map[string]string `json:"dependencies"`
}

var mrpackVersion = regexp.MustCompile(`^[0-9][0-9A-Za-z.+_-]{0,63}$`)

// MrpackDownloadHosts are the only hosts the .mrpack specification
// allows in file download URLs.
var MrpackDownloadHosts = []string{"cdn.modrinth.com", "github.com", "gitlab.com"}

func ParseMrpackIndex(data []byte) (MrpackIndex, error) {
	var index MrpackIndex
	if len(data) == 0 || len(data) > 16<<20 {
		return index, errors.New("modrinth.index.json is missing or too large")
	}
	if err := json.Unmarshal(data, &index); err != nil {
		return index, fmt.Errorf("modrinth.index.json is not valid JSON: %w", err)
	}
	if index.FormatVersion != 1 || index.Game != "minecraft" {
		return index, errors.New("unsupported .mrpack format (expected formatVersion 1 for Minecraft)")
	}
	mc := index.Dependencies["minecraft"]
	if !mrpackVersion.MatchString(mc) {
		return index, errors.New("the .mrpack does not name a valid Minecraft version in dependencies")
	}
	loader, loaderVersion, err := index.Loader()
	if err != nil {
		return index, err
	}
	_ = loader
	_ = loaderVersion
	if len(index.Files) > 10000 {
		return index, errors.New("the .mrpack lists too many files")
	}
	seen := map[string]bool{}
	for _, file := range index.Files {
		if err := ValidateMrpackPath(file.Path); err != nil {
			return index, err
		}
		if seen[file.Path] {
			return index, fmt.Errorf("the .mrpack lists %s twice", file.Path)
		}
		seen[file.Path] = true
		sha512Hex := file.Hashes["sha512"]
		if len(sha512Hex) != 128 {
			return index, fmt.Errorf("the .mrpack file %s has no SHA-512 hash; refusing unverified downloads", file.Path)
		}
		if _, err := hex.DecodeString(sha512Hex); err != nil {
			return index, fmt.Errorf("the .mrpack file %s has an invalid SHA-512 hash", file.Path)
		}
		if sha1Hex, ok := file.Hashes["sha1"]; ok && len(sha1Hex) != 40 {
			return index, fmt.Errorf("the .mrpack file %s has an invalid SHA-1 hash", file.Path)
		}
		if file.FileSize < 0 {
			return index, fmt.Errorf("the .mrpack file %s has an invalid size", file.Path)
		}
		if file.Env != nil {
			for _, side := range []string{file.Env.Client, file.Env.Server} {
				switch side {
				case "", "required", "optional", "unsupported":
				default:
					return index, fmt.Errorf("the .mrpack file %s has an invalid env value %q", file.Path, side)
				}
			}
		}
		if len(file.Downloads) == 0 {
			return index, fmt.Errorf("the .mrpack file %s has no download URL", file.Path)
		}
		for _, raw := range file.Downloads {
			if err := ValidateMrpackDownloadURL(raw); err != nil {
				return index, fmt.Errorf("the .mrpack file %s: %w", file.Path, err)
			}
		}
	}
	return index, nil
}

// Loader returns the single mod loader the pack depends on. Quilt packs
// are labelled unsupported rather than silently installed as Fabric.
func (index MrpackIndex) Loader() (name, version string, err error) {
	found := map[string]string{}
	for key, value := range index.Dependencies {
		switch key {
		case "fabric-loader":
			found["fabric"] = value
		case "forge":
			found["forge"] = value
		case "neoforge":
			found["neoforge"] = value
		case "quilt-loader":
			return "", "", errors.New("this .mrpack uses Quilt, which Bonghos does not install yet (labelled unsupported); use a Fabric, Forge or NeoForge pack, or install the loader manually and import the folder")
		}
	}
	if len(found) == 0 {
		return "", "", errors.New("the .mrpack does not name a Fabric, Forge or NeoForge loader in dependencies")
	}
	if len(found) > 1 {
		return "", "", errors.New("the .mrpack names more than one mod loader; refusing to guess")
	}
	for name, version = range found {
		if !mrpackVersion.MatchString(version) {
			return "", "", fmt.Errorf("the .mrpack names an invalid %s version", name)
		}
		return name, version, nil
	}
	return "", "", errors.New("the .mrpack loader could not be resolved")
}

func (index MrpackIndex) MinecraftVersion() string {
	return index.Dependencies["minecraft"]
}

// ServerFiles splits pack files by env.server: unsupported files are
// client-only and skipped; required and optional server files install.
func (index MrpackIndex) ServerFiles() (install, skipped []MrpackFile) {
	for _, file := range index.Files {
		if file.Env != nil && file.Env.Server == "unsupported" {
			skipped = append(skipped, file)
			continue
		}
		install = append(install, file)
	}
	return install, skipped
}

func ValidateMrpackPath(name string) error {
	if name == "" || strings.Contains(name, "\\") || strings.ContainsRune(name, 0) ||
		path.IsAbs(name) || path.Clean(name) != name || !filepath.IsLocal(filepath.FromSlash(name)) {
		return fmt.Errorf("the .mrpack contains an unsafe file path %q", name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("the .mrpack contains an unsafe file path %q", name)
		}
	}
	return nil
}

func ValidateMrpackDownloadURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" ||
		(u.Port() != "" && u.Port() != "443") {
		return errors.New("download URLs must be plain https URLs")
	}
	for _, host := range MrpackDownloadHosts {
		if strings.EqualFold(u.Hostname(), host) {
			return nil
		}
	}
	return fmt.Errorf("download host %q is not allowed by the .mrpack format (only cdn.modrinth.com, github.com, gitlab.com)", u.Hostname())
}

// VerifyMrpackFile checks size and hashes of a downloaded pack file.
func VerifyMrpackFile(filePath string, file MrpackFile) error {
	info, err := os.Lstat(filePath)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("%s was not downloaded as a regular file", file.Path)
	}
	if file.FileSize > 0 && info.Size() != file.FileSize {
		return fmt.Errorf("%s failed its size check (got %d bytes, expected %d)", file.Path, info.Size(), file.FileSize)
	}
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()
	h512 := sha512.New()
	h1 := sha1.New()
	if _, err := io.Copy(io.MultiWriter(h512, h1), f); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(h512.Sum(nil)), file.Hashes["sha512"]) {
		return fmt.Errorf("%s failed its SHA-512 hash check; refusing to install it", file.Path)
	}
	if want := file.Hashes["sha1"]; want != "" &&
		!strings.EqualFold(hex.EncodeToString(h1.Sum(nil)), want) {
		return fmt.Errorf("%s failed its SHA-1 hash check; refusing to install it", file.Path)
	}
	return nil
}

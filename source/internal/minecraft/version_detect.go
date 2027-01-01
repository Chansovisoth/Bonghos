package minecraft

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

// Confidence is the tri-state version evidence level. Capability gating
// may only treat Confirmed as supported/unsupported evidence; Inferred
// is shown to the user but never silently drives a migration, Java
// switch or transport rewrite, and Unknown preserves existing config.
type Confidence string

const (
	ConfidenceConfirmed Confidence = "confirmed"
	ConfidenceInferred  Confidence = "inferred"
	ConfidenceUnknown   Confidence = "unknown"
)

// VersionDetection is one detected version with its evidence.
type VersionDetection struct {
	Version    string     `json:"version,omitempty"`
	Confidence Confidence `json:"confidence"`
	Source     string     `json:"source,omitempty"`
}

func unknownVersion() VersionDetection { return VersionDetection{Confidence: ConfidenceUnknown} }

// DetectVanillaVersion reads the version Mojang embeds in server.jar
// (version.json, or META-INF/versions.list in bundled builds). This is
// confirmed evidence for imported vanilla servers with no stored version.
func DetectVanillaVersion(root string) VersionDetection {
	path := filepath.Join(root, "server.jar")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return unknownVersion()
	}
	file, err := os.Open(path)
	if err != nil {
		return unknownVersion()
	}
	defer file.Close()
	if err := files.CheckZIPDirectoryAllowTrailing(context.Background(), file, info.Size(), 100000); err != nil {
		return unknownVersion()
	}
	jar, err := zip.NewReader(file, info.Size())
	if err != nil {
		return unknownVersion()
	}
	if f, err := jar.Open("version.json"); err == nil {
		defer f.Close()
		var data struct{ ID string }
		if json.NewDecoder(io.LimitReader(f, 16<<10)).Decode(&data) == nil && data.ID != "" {
			return VersionDetection{Version: data.ID, Confidence: ConfidenceConfirmed, Source: "server.jar version.json"}
		}
	}
	f, err := jar.Open("META-INF/versions.list")
	if err != nil {
		return unknownVersion()
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 4096))
	fields := strings.Split(strings.TrimSpace(string(data)), "\t")
	if err != nil || len(fields) != 3 || fields[1] == "" {
		return unknownVersion()
	}
	return VersionDetection{Version: fields[1], Confidence: ConfidenceConfirmed, Source: "server.jar versions.list"}
}

var bedrockPackLayer = regexp.MustCompile(`^vanilla_(\d+)\.(\d+)\.(\d+)$`)

// DetectBedrockVersion infers the BDS version from shipped files. BDS
// has no version file: the layered vanilla behavior packs
// (behavior_packs/vanilla_1.26.51) track the release line, and the
// vanilla manifest min_engine_version is a floor. Both are inference,
// never confirmed, so callers must not gate migrations on them alone.
func DetectBedrockVersion(root string) VersionDetection {
	best := ""
	var bestParts []int
	if entries, err := os.ReadDir(filepath.Join(root, "behavior_packs")); err == nil {
		for _, entry := range entries {
			m := bedrockPackLayer.FindStringSubmatch(entry.Name())
			if m == nil || !entry.IsDir() {
				continue
			}
			parts := []int{atoi(m[1]), atoi(m[2]), atoi(m[3])}
			if bestParts == nil || compareParts(parts, bestParts) > 0 {
				bestParts, best = parts, m[1]+"."+m[2]+"."+m[3]
			}
		}
	}
	if best != "" {
		return VersionDetection{Version: best, Confidence: ConfidenceInferred, Source: "behavior_packs vanilla layer"}
	}
	for _, pack := range []string{"behavior_packs/vanilla/manifest.json", "resource_packs/vanilla/manifest.json"} {
		data, err := security.ReadRegular(root, pack, 256<<10)
		if err != nil {
			continue
		}
		var manifest struct {
			Header struct {
				MinEngineVersion []int `json:"min_engine_version"`
			} `json:"header"`
		}
		if json.Unmarshal(data, &manifest) == nil && len(manifest.Header.MinEngineVersion) >= 3 {
			parts := manifest.Header.MinEngineVersion[:3]
			version := strconv.Itoa(parts[0]) + "." + strconv.Itoa(parts[1]) + "." + strconv.Itoa(parts[2])
			return VersionDetection{Version: version, Confidence: ConfidenceInferred, Source: "vanilla pack min_engine_version"}
		}
	}
	return unknownVersion()
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

func compareParts(a, b []int) int {
	for i := range a {
		if a[i] != b[i] {
			return a[i] - b[i]
		}
	}
	return 0
}

// SortedVersionNames is a small helper for deterministic pack scans.
func SortedVersionNames(names []string) []string {
	sort.Strings(names)
	return names
}

// CompareVersions compares dotted numeric versions (1.21.8, 26.3.1).
// Non-numeric suffixes are ignored for ordering; callers validate the
// version shape first and never treat this as capability evidence.
func CompareVersions(a, b string) int {
	parse := func(v string) []int {
		parts := strings.Split(strings.SplitN(v, "-", 2)[0], ".")
		nums := make([]int, 3)
		for i := 0; i < len(parts) && i < 3; i++ {
			nums[i] = atoi(parts[i])
		}
		return nums
	}
	return compareParts(parse(a), parse(b))
}

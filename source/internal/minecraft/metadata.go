package minecraft

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/security"
)

var (
	versionAssignment = regexp.MustCompile(`(?mi)^\s*(?:(?:export|set)\s+)?["']?([A-Z][A-Z0-9_]*)\s*=\s*["']?([0-9][A-Za-z0-9.+_-]{0,63})(?:["'\t ]*(?:#.*)?$)`)
	loaderVersionKey  = map[string]string{
		"neoforge": "NEOFORGE_VERSION", "forge": "FORGE_VERSION",
		"fabric": "FABRIC_LOADER_VERSION", "quilt": "QUILT_LOADER_VERSION",
	}
)

// DetectModpackVersions reads literal version assignments without running the
// pack's scripts. It is also used for linked projects with no stored versions.
func DetectModpackVersions(root, startupScript, loader string) (minecraft, modloader string) {
	key := loaderVersionKey[strings.ToLower(loader)]
	for _, name := range []string{startupScript, "variables.txt"} {
		if name == "" {
			continue
		}
		data, err := security.ReadRegular(root, name, 64<<10)
		if err != nil {
			continue
		}
		for _, match := range versionAssignment.FindAllStringSubmatch(string(data), -1) {
			switch strings.ToUpper(match[1]) {
			case "MINECRAFT_VERSION", "MC_VERSION":
				minecraft = match[2]
			case "MODLOADER_VERSION", "MOD_LOADER_VERSION", key:
				modloader = match[2]
			}
		}
	}
	if minecraft == "" && strings.EqualFold(loader, "neoforge") {
		minecraft = minecraftVersionFromNeoForge(modloader)
	}
	return minecraft, modloader
}

func minecraftVersionFromNeoForge(version string) string {
	parts := strings.SplitN(version, ".", 3)
	if len(parts) != 3 {
		return ""
	}
	major, err := strconv.Atoi(parts[0])
	_, minorErr := strconv.Atoi(parts[1])
	if err != nil || minorErr != nil {
		return ""
	}
	if major >= 26 {
		return parts[0] + "." + parts[1]
	}
	return "1." + parts[0] + "." + parts[1]
}

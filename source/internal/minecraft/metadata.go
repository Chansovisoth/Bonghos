package minecraft

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/security"
)

var (
	versionAssignment = regexp.MustCompile(`(?mi)^[ \t]*(?:(?:export|set)[ \t]+)?["']?([A-Z][A-Z0-9_]*)[ \t]*=[ \t]*["']?([A-Z0-9][A-Z0-9.+_-]{0,63})["'\t ]*(?:#.*)?\r?$`)
	forgeArgsPath     = regexp.MustCompile(`(?:^|\s)["']?@["']?(?:\./)?(libraries/net/(neoforged/neoforge|minecraftforge/forge)/([0-9][A-Za-z0-9.+_-]{0,63})/unix_args\.txt)["']?(?:\s|$)`)
	forgeVersionArg   = regexp.MustCompile(`(?:^|\s)--fml\.(mcVersion|neoForgeVersion|forgeVersion)(?:=|\s+)["']?([0-9][A-Za-z0-9.+_-]{0,63})\b`)
	argComment        = regexp.MustCompile(`(?m)#.*$`)
	loaderVersionKey  = map[string]string{
		"neoforge": "NEOFORGE_VERSION", "forge": "FORGE_VERSION",
		"fabric": "FABRIC_LOADER_VERSION", "quilt": "QUILT_LOADER_VERSION",
	}
)

type ModpackMetadata struct {
	MinecraftVersion string
	Modloader        string
	ModloaderVersion string
	// Confidence is confirmed for literal assignments and launcher
	// argument files, inferred when the Minecraft version is derived
	// from a NeoForge version, and unknown when nothing was found.
	Confidence Confidence
}

func DetectModpackVersions(root, startupScript, loader string) (minecraft, modloader string) {
	pack := DetectModpackMetadata(root, startupScript, loader)
	return pack.MinecraftVersion, pack.ModloaderVersion
}

// DetectModpackMetadata reads only literal settings and the argument file named
// by the selected launcher. Old libraries often remain after a pack upgrade.
func DetectModpackMetadata(root, startupScript, loader string) ModpackMetadata {
	pack := ModpackMetadata{Modloader: strings.ToLower(loader)}
	versions := make(map[string]string)
	for _, name := range []string{startupScript, "variables.txt"} {
		if name == "" {
			continue
		}
		data, err := security.ReadRegular(root, name, 64<<10)
		if err != nil {
			continue
		}
		body := string(data)
		if name == startupScript {
			if m := forgeArgsPath.FindStringSubmatch(argComment.ReplaceAllString(body, "")); m != nil {
				return forgeLaunchMetadata(root, m[1], m[2], m[3])
			}
		}
		for _, match := range versionAssignment.FindAllStringSubmatch(body, -1) {
			key, value := strings.ToUpper(match[1]), match[2]
			if key == "MODLOADER" || key == "MOD_LOADER" {
				if loader := strings.ToLower(value); loaderVersionKey[loader] != "" {
					pack.Modloader = loader
				}
			} else if value[0] >= '0' && value[0] <= '9' {
				versions[key] = value
			}
		}
	}
	pack.MinecraftVersion = cmp.Or(versions["MINECRAFT_VERSION"], versions["MC_VERSION"])
	if pack.MinecraftVersion != "" {
		pack.Confidence = ConfidenceConfirmed
	}
	pack.ModloaderVersion = cmp.Or(versions["MODLOADER_VERSION"], versions["MOD_LOADER_VERSION"], versions[loaderVersionKey[pack.Modloader]])
	if pack.MinecraftVersion == "" && pack.Modloader == "neoforge" {
		pack.MinecraftVersion = minecraftVersionFromNeoForge(pack.ModloaderVersion)
		if pack.MinecraftVersion != "" {
			pack.Confidence = ConfidenceInferred
		}
	}
	if pack.Confidence == "" {
		pack.Confidence = ConfidenceUnknown
	}
	return pack
}

func forgeLaunchMetadata(root, path, artifact, version string) ModpackMetadata {
	pack := ModpackMetadata{Modloader: "neoforge", ModloaderVersion: version, Confidence: ConfidenceUnknown}
	if artifact == "minecraftforge/forge" {
		pack.Modloader = "forge"
		if mc, forge, ok := strings.Cut(version, "-"); ok {
			pack.MinecraftVersion, pack.ModloaderVersion = mc, forge
		}
	}
	if data, err := security.ReadRegular(root, path, 256<<10); err == nil {
		args := argComment.ReplaceAllString(string(data), "")
		for _, match := range forgeVersionArg.FindAllStringSubmatch(args, -1) {
			switch match[1] {
			case "mcVersion":
				pack.MinecraftVersion = match[2]
			case "neoForgeVersion", "forgeVersion":
				pack.ModloaderVersion = match[2]
			}
		}
	}
	if pack.MinecraftVersion == "" && pack.Modloader == "neoforge" {
		pack.MinecraftVersion = minecraftVersionFromNeoForge(pack.ModloaderVersion)
		if pack.MinecraftVersion != "" {
			pack.Confidence = ConfidenceInferred
		}
	} else if pack.MinecraftVersion != "" {
		pack.Confidence = ConfidenceConfirmed
	}
	return pack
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
	if parts[1] == "0" {
		return "1." + parts[0]
	}
	return "1." + parts[0] + "." + parts[1]
}

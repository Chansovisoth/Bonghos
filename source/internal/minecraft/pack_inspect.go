package minecraft

import (
	"archive/zip"
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/files"
)

// PackKind classifies an imported Minecraft pack by inspection only.
// Inspection reads names (and, for a zip, its central directory); it
// never executes pack scripts, installers, or jars.
type PackKind string

const (
	PackServer           PackKind = "server"
	PackModrinth         PackKind = "modrinth"
	PackCurseForgeClient PackKind = "curseforge-client"
	PackClient           PackKind = "client"
	PackVelocity         PackKind = "velocity"
	PackUnknown          PackKind = "unknown"
)

// PackInspection is the result of sniffing a pack before import.
type PackInspection struct {
	Kind     PackKind `json:"kind"`
	Refuse   bool     `json:"refuse"`
	Reason   string   `json:"reason,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	Scripts  []string `json:"scripts,omitempty"`
}

// InspectPackNames classifies a pack from its relative file names.
func InspectPackNames(names []string) PackInspection {
	clean := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.Trim(strings.ReplaceAll(name, "\\", "/"), "/")
		if name != "" && name != "." {
			clean = append(clean, name)
		}
	}
	// Unwrap one common top-level folder (ServerFiles-1.0/mods/...).
	if len(clean) > 1 {
		prefix := ""
		shared := true
		for _, name := range clean {
			top, _, ok := strings.Cut(name, "/")
			if !ok {
				shared = false
				break
			}
			if prefix == "" {
				prefix = top
			} else if top != prefix {
				shared = false
				break
			}
		}
		if shared {
			for i, name := range clean {
				clean[i] = strings.TrimPrefix(name, prefix+"/")
			}
		}
	}
	has := func(want string) bool {
		for _, name := range clean {
			if strings.EqualFold(name, want) {
				return true
			}
		}
		return false
	}
	hasPrefix := func(prefix string) bool {
		for _, name := range clean {
			if strings.HasPrefix(strings.ToLower(name), prefix) {
				return true
			}
		}
		return false
	}
	modJars := 0
	var scripts []string
	installer := false
	for _, name := range clean {
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "mods/") && strings.HasSuffix(lower, ".jar") &&
			!strings.Contains(strings.TrimPrefix(lower, "mods/"), "/") {
			modJars++
		}
		switch path.Ext(lower) {
		case ".sh", ".bat", ".cmd", ".ps1":
			if !strings.Contains(lower, "/") || strings.Count(lower, "/") <= 1 {
				scripts = append(scripts, name)
			}
		}
		if strings.HasSuffix(lower, "-installer.jar") || strings.HasSuffix(lower, "installer.jar") {
			installer = true
		}
	}
	sort.Strings(scripts)
	serverMarkers := has("server.properties") || has("eula.txt") || has("server.jar") ||
		has("fabric-server-launch.jar") || hasPrefix("libraries/net/minecraftforge/") ||
		hasPrefix("libraries/net/neoforged/") || hasPrefix("libraries/net/fabricmc/") ||
		modJars > 0 || len(scripts) > 0
	result := PackInspection{Kind: PackUnknown, Scripts: scripts}
	if len(scripts) > 0 {
		result.Warnings = append(result.Warnings,
			"Pack scripts ("+strings.Join(scripts, ", ")+") were not run during inspection or import. A script only runs when you start the server with it selected.")
	}
	if installer {
		result.Warnings = append(result.Warnings,
			"The pack contains a loader installer jar. Bonghos does not run it during inspection or import.")
	}
	for _, marker := range []struct{ prefix, label string }{
		{"options.txt", "options.txt (client settings)"},
		{"servers.dat", "servers.dat (client server list)"},
		{"resourcepacks/", "resourcepacks/ (client resources)"},
		{"shaderpacks/", "shaderpacks/ (client shaders)"},
		{"saves/", "saves/ (single-player worlds)"},
	} {
		if has(marker.prefix) || hasPrefix(marker.prefix) {
			result.Warnings = append(result.Warnings, "Client-only content found: "+marker.label+". It is kept as-is; remove it if the server should not carry it.")
		}
	}

	// Velocity is a proxy, not a game server. Support is deferred and
	// labelled as such instead of importing it as a broken server.
	if has("velocity.toml") || has("forwarding.secret") || has("velocity.jar") || hasPrefix("velocity-") {
		result.Kind = PackVelocity
		result.Refuse = true
		result.Reason = "This looks like a Velocity proxy, not a Minecraft game server. Velocity support is deferred in Bonghos (labelled unsupported for now); import the backend Paper/modded servers instead and run Velocity separately."
		return result
	}
	if has("modrinth.index.json") {
		result.Kind = PackModrinth
		return result
	}
	// A CurseForge client pack is a shopping list: manifest.json +
	// overrides, with the mods themselves absent. The server pack is a
	// separate "Additional Files" download containing mods/ and a start
	// script or loader.
	if has("manifest.json") && (hasPrefix("overrides/") || has("modlist.html")) && modJars == 0 &&
		!hasPrefix("libraries/") && len(scripts) == 0 {
		result.Kind = PackCurseForgeClient
		result.Refuse = true
		result.Reason = "This is a CurseForge client pack (manifest.json + overrides, no server mods or loader), so it cannot run as a server. On the pack's CurseForge page open the exact version your players use, then download the server files from Additional Files (often named ServerFiles-*.zip) and import that instead. Bonghos imports CurseForge server packs only."
		return result
	}
	clientMarkers := has("launcher_profiles.json") || has("launcher_accounts.json") ||
		(has("options.txt") && has("servers.dat")) ||
		(hasPrefix("saves/") && has("options.txt")) ||
		(hasPrefix("assets/") && hasPrefix("versions/"))
	if clientMarkers && !serverMarkers {
		result.Kind = PackClient
		result.Refuse = true
		result.Reason = "This looks like a Minecraft client instance (launcher/client files, no dedicated-server files), so it cannot run as a server. Import a dedicated server pack instead: for CurseForge use the server files from Additional Files, for Modrinth import the .mrpack itself, or create a Paper/modded server and copy only mods/ and config/ across."
		return result
	}
	if serverMarkers {
		result.Kind = PackServer
	}
	return result
}

// InspectPackDir sniffs a directory tree without following symlinks and
// without executing anything in it.
func InspectPackDir(root string) PackInspection {
	var names []string
	_ = filepath.WalkDir(root, func(p string, entry fs.DirEntry, err error) error {
		if err != nil || p == root {
			return nil
		}
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if strings.Count(rel, "/") > 4 || len(names) > 20000 {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		names = append(names, rel)
		return nil
	})
	return InspectPackNames(names)
}

// InspectZipPack sniffs a zip/.mrpack by its central directory only.
// Nothing is extracted or executed. The central-directory preflight
// runs before archive/zip allocates its file slice, with the same
// entry limit extraction will enforce (maxFiles <= 0 is
// unlimited by count, bounded by directory bytes), so a hostile
// directory cannot allocate
// first and be rejected later. The preflight bounds the entry
// count and directory size before archive/zip allocates, so a
// valid pack above 100k entries (a large .mrpack) is still
// recognised instead of falling through to the generic importer.
func InspectZipPack(archivePath string, maxFiles int64) (PackInspection, bool) {
	// maxFiles <= 0 is extraction's unlimited-by-count setting;
	// the preflight still bounds directory bytes and counts
	// actual records, so inspection follows the same limit.
	info, err := os.Lstat(archivePath)
	if err != nil || !info.Mode().IsRegular() {
		return PackInspection{}, false
	}
	file, err := os.Open(archivePath)
	if err != nil {
		return PackInspection{}, false
	}
	defer file.Close()
	if err := files.CheckZIPDirectory(context.Background(), file, info.Size(), maxFiles); err != nil {
		return PackInspection{}, false
	}
	reader, err := zip.NewReader(file, info.Size())
	if err != nil {
		return PackInspection{}, false
	}
	names := make([]string, 0, len(reader.File))
	for _, entry := range reader.File {
		names = append(names, entry.Name)
	}
	return InspectPackNames(names), true
}

package game

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/security"
)

// DetectServerType inspects installed files without running executables or
// modifying the directory. An empty result requires a user's choice.
func DetectServerType(dir string) string {
	var matches []string
	for _, profile := range Profiles() {
		switch profile.ID {
		case ModdedJava:
			if hasModdedJavaMarkers(dir) {
				matches = append(matches, profile.ID)
			}
		case PaperJava:
			if hasPaperMarkers(dir) {
				matches = append(matches, profile.ID)
			}
		case VanillaJava:
			if hasVanillaJavaMarkers(dir) && !hasPaperMarkers(dir) {
				matches = append(matches, profile.ID)
			}
		default:
			if profile.hasFiles(dir) {
				matches = append(matches, profile.ID)
			}
		}
	}
	if len(matches) == 1 {
		return matches[0]
	}
	return ""
}

// CheckLinkedFiles checks whether a selected profile can use this folder.
// Modded Java allows a custom launcher to be selected later in Configuration.
func (p Profile) CheckLinkedFiles(dir string) error {
	if err := checkPlatformFiles(p.ID, dir, runtime.GOOS); err != nil {
		return err
	}
	if p.ID != ModdedJava && !p.hasFiles(dir) {
		if root := p.Root(dir); root != dir {
			return fmt.Errorf("%s server files are in the %q subfolder; import that folder instead",
				p.Name, filepath.Base(root))
		}
		return fmt.Errorf("%s server files are missing from this folder", p.Name)
	}
	return nil
}

// checkPlatformFiles rejects a package built for the other OS, which
// otherwise imports cleanly and only fails at launch. The Linux Terraria
// package ships a mono TerrariaServer.exe, so its Linux folder (or the
// flat .bin.x86_64 next to that exe) is the tell. Users also present the
// package still wrapped in its download folder (1462/Linux/...), so when
// this folder holds no usable binary for this OS, immediate subfolders
// are checked too; otherwise those layouts fell through to a generic
// "server files are missing" message.
func checkPlatformFiles(profileID, dir, goos string) error {
	return checkPlatformFilesDepth(profileID, dir, goos, 2)
}

func checkPlatformFilesDepth(profileID, dir, goos string, depth int) error {
	magic := func(name string) string {
		f, err := security.OpenRegular(dir, name)
		if err != nil {
			return ""
		}
		defer f.Close()
		var head [4]byte
		n, _ := f.Read(head[:])
		switch {
		case n >= 4 && head[0] == 0x7f && string(head[1:4]) == "ELF":
			return "elf"
		case n >= 2 && string(head[:2]) == "MZ":
			return "pe"
		}
		return ""
	}
	exists := func(name string) bool {
		_, err := regular(dir, name)
		return err == nil
	}
	// usable reports a binary for this OS at this level. The official
	// Terraria download ships every platform side by side, so a usable
	// binary also stops the subfolder scan from flagging the other
	// platform's folder inside a correct package.
	usable := false
	switch profileID {
	case Terraria:
		linuxBin := exists("Linux/TerrariaServer.bin.x86_64") || exists("TerrariaServer.bin.x86_64")
		windowsExe := exists("Windows/TerrariaServer.exe")
		if goos == "windows" {
			usable = windowsExe || exists("TerrariaServer.exe") && magic("TerrariaServer.exe") != "elf" && !linuxBin
			if linuxBin && !windowsExe {
				return fmt.Errorf("this is the Linux Terraria package; import the Windows package with Windows/TerrariaServer.exe")
			}
			if magic("TerrariaServer.exe") == "elf" && !windowsExe {
				return fmt.Errorf("TerrariaServer.exe is a Linux binary; import the Windows Terraria package")
			}
		} else {
			usable = linuxBin
			// A flat Windows install is just the PE exe; the Linux
			// package's mono exe is also PE, but it always sits next
			// to the .bin.x86_64, which linuxBin already covers.
			if (windowsExe || magic("TerrariaServer.exe") == "pe") && !linuxBin {
				return fmt.Errorf("this is the Windows Terraria package; import the Linux package with Linux/TerrariaServer.bin.x86_64")
			}
		}
	case Bedrock:
		if goos == "windows" {
			usable = exists("bedrock_server.exe") && magic("bedrock_server.exe") != "elf"
			if magic("bedrock_server.exe") == "elf" || magic("bedrock_server") == "elf" && !usable {
				return fmt.Errorf("this is the Linux Bedrock package; import the Windows Bedrock package with bedrock_server.exe")
			}
		} else {
			usable = exists("bedrock_server") && magic("bedrock_server") != "pe"
			if magic("bedrock_server") == "pe" || magic("bedrock_server.exe") == "pe" && !usable {
				return fmt.Errorf("this is the Windows Bedrock package; import the Linux Bedrock package with bedrock_server")
			}
		}
	default:
		return nil
	}
	if usable || depth == 0 {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for i, entry := range entries {
		if i >= 64 {
			break
		}
		if !entry.IsDir() {
			continue
		}
		if err := checkPlatformFilesDepth(profileID, filepath.Join(dir, entry.Name()), goos, depth-1); err != nil {
			return err
		}
	}
	return nil
}

func hasModdedJavaMarkers(dir string) bool {
	for _, name := range []string{"libraries/net/minecraftforge/forge", "libraries/net/neoforged/neoforge",
		"libraries/net/fabricmc/fabric-loader", "libraries/org/quiltmc/quilt-loader"} {
		full, err := security.EvalWithinRoot(dir, filepath.Join(dir, name))
		if err == nil {
			if info, err := os.Stat(full); err == nil && info.IsDir() {
				return true
			}
		}
	}
	for _, name := range []string{"fabric-server-launch.jar", "quilt-server-launch.jar"} {
		if _, err := regular(dir, name); err == nil {
			return true
		}
	}
	return false
}

func hasVanillaJavaMarkers(dir string) bool {
	file, err := security.OpenRegular(dir, "server.jar")
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() > 256<<20 {
		return false
	}
	jar, err := zip.NewReader(file, info.Size())
	if err != nil {
		return false
	}
	var main, versions, nestedServer bool
	for _, entry := range jar.File {
		switch entry.Name {
		case "net/minecraft/bundler/Main.class":
			main = true
		case "META-INF/versions.list":
			versions = true
		}
		if strings.HasPrefix(entry.Name, "META-INF/versions/") && strings.HasSuffix(entry.Name, ".jar") {
			nestedServer = true
		}
	}
	return main && versions && nestedServer
}

// hasPaperMarkers reports Paper-specific files. A Paper jar alone is a
// bundler like Vanilla's, so detection needs Paper config or the
// Bonghos pin lock instead of guessing from server.jar.
func hasPaperMarkers(dir string) bool {
	for _, name := range []string{"config/paper-global.yml", "config/paper-world-defaults.yml",
		"paper.yml", "paper-global.yml", ".bonghos/paper-lock.json"} {
		if _, err := regular(dir, name); err == nil {
			if _, err := regular(dir, "server.jar"); err == nil {
				return true
			}
		}
	}
	return false
}

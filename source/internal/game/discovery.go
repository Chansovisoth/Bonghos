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
		case VanillaJava:
			if hasVanillaJavaMarkers(dir) {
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
		return fmt.Errorf("%s server files are missing from this folder", p.Name)
	}
	return nil
}

// checkPlatformFiles rejects a package built for the other OS, which
// otherwise imports cleanly and only fails at launch. The Linux Terraria
// package ships a mono TerrariaServer.exe, so its Linux folder is the tell.
func checkPlatformFiles(profileID, dir, goos string) error {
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
	switch profileID {
	case Terraria:
		if goos == "windows" && exists("Linux/TerrariaServer.bin.x86_64") && !exists("Windows/TerrariaServer.exe") {
			return fmt.Errorf("this is the Linux Terraria package; import the Windows package with Windows/TerrariaServer.exe")
		}
		if goos != "windows" && exists("Windows/TerrariaServer.exe") && !exists("Linux/TerrariaServer.bin.x86_64") {
			return fmt.Errorf("this is the Windows Terraria package; import the Linux package with Linux/TerrariaServer.bin.x86_64")
		}
		if goos == "windows" && magic("TerrariaServer.exe") == "elf" && !exists("Windows/TerrariaServer.exe") {
			return fmt.Errorf("TerrariaServer.exe is a Linux binary; import the Windows Terraria package")
		}
	case Bedrock:
		if goos == "windows" && magic("bedrock_server.exe") == "elf" {
			return fmt.Errorf("bedrock_server.exe is a Linux binary; import the Windows Bedrock package")
		}
		if goos != "windows" && magic("bedrock_server") == "pe" {
			return fmt.Errorf("bedrock_server is a Windows binary; import the Linux Bedrock package")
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

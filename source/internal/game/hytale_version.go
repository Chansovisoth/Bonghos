package game

import (
	"archive/zip"
	"io"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/security"
)

// HytaleVersion reads the installed server's JAR manifest without executing it.
func HytaleVersion(root string) string {
	for _, name := range []string{"HytaleServer.jar", "Server/HytaleServer.jar"} {
		file, err := security.OpenRegular(root, name)
		if err != nil {
			continue
		}
		info, err := file.Stat()
		if err != nil {
			file.Close()
			return ""
		}
		jar, err := zip.NewReader(file, info.Size())
		if err != nil {
			file.Close()
			return ""
		}
		version := ""
		for _, entry := range jar.File {
			if entry.Name != "META-INF/MANIFEST.MF" || entry.UncompressedSize64 > 64<<10 {
				continue
			}
			manifest, err := entry.Open()
			if err != nil {
				break
			}
			data, err := io.ReadAll(io.LimitReader(manifest, (64<<10)+1))
			manifest.Close()
			if err != nil || len(data) > 64<<10 {
				break
			}
			// Manifest continuation lines start with a single space.
			content := strings.ReplaceAll(string(data), "\r\n", "\n")
			content = strings.ReplaceAll(content, "\n ", "")
			for _, line := range strings.Split(content, "\n") {
				if line == "" {
					break
				}
				key, value, ok := strings.Cut(line, ": ")
				if ok && strings.EqualFold(key, "Implementation-Version") {
					version = strings.TrimSpace(value)
					break
				}
			}
			break
		}
		file.Close()
		return version
	}
	return ""
}

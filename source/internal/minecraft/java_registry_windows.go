package minecraft

import (
	"os"
	"regexp"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// registryJavaHomes returns JDK homes recorded by installers in the
// registry. Vendor layouts differ (JavaSoft\JDK\<version> has JavaHome,
// Adoptium and Microsoft use <version>\hotspot\MSI\Path, others use
// InstallDir), so walk each vendor key a few levels and collect the
// well-known value names. Candidates still have to contain a real
// bin\java.exe before discovery accepts them.
func registryJavaHomes() []string {
	vendors := []string{
		`JavaSoft`, `Eclipse Adoptium`, `Eclipse Foundation`,
		`Microsoft\JDK`, `Amazon Corretto`, `Azul Systems`, `BellSoft`,
		`Oracle`, `SapMachine`,
	}
	var homes []string
	budget := 1024
	var walk func(key registry.Key, depth int)
	walk = func(key registry.Key, depth int) {
		if budget <= 0 {
			return
		}
		budget--
		if names, err := key.ReadValueNames(-1); err == nil {
			for _, name := range names {
				switch strings.ToLower(name) {
				case "javahome", "path", "installdir", "installationpath", "installlocation":
					if value, _, err := key.GetStringValue(name); err == nil && value != "" {
						homes = append(homes, expandRegistryEnv(value))
					}
				}
			}
		}
		if depth == 0 {
			return
		}
		subkeys, err := key.ReadSubKeyNames(-1)
		if err != nil {
			return
		}
		for _, name := range subkeys {
			sub, err := registry.OpenKey(key, name, registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS)
			if err != nil {
				continue
			}
			walk(sub, depth-1)
			sub.Close()
		}
	}
	for _, hive := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		for _, prefix := range []string{`SOFTWARE\`, `SOFTWARE\WOW6432Node\`} {
			for _, vendor := range vendors {
				key, err := registry.OpenKey(hive, prefix+vendor,
					registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS)
				if err != nil {
					continue
				}
				walk(key, 4)
				key.Close()
			}
		}
	}
	return homes
}

var reRegistryEnv = regexp.MustCompile(`%([^%]+)%`)

// expandRegistryEnv expands %VAR% references, which REG_EXPAND_SZ values
// may contain and GetStringValue returns unexpanded.
func expandRegistryEnv(value string) string {
	return reRegistryEnv.ReplaceAllStringFunc(value, func(match string) string {
		if expanded := os.Getenv(match[1 : len(match)-1]); expanded != "" {
			return expanded
		}
		return match
	})
}

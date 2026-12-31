package minecraft

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/security"
)

// WorldScope is the resolved set of top-level directories that together
// hold one Java world. Backup, reset, download and replacement-restore
// must all use this resolver so they agree on the scope: the level-name
// directory, its exact Paper/Spigot dimension siblings
// (<world>_nether, <world>_the_end — never a <world>_* prefix match,
// which would swallow unrelated folders like world_backup_old), and any
// custom worlds declared in bukkit.yml. Modern (26.1+) layouts keep
// dimensions inside the world directory, so the single directory already
// covers them; legacy siblings are included only when they exist.
func WorldScope(serverDir string) []string {
	world := WorldDir(serverDir)
	seen := map[string]bool{}
	var out []string
	add := func(name string) {
		if name == "" || seen[name] || !filepath.IsLocal(name) || name == "." {
			return
		}
		info, err := os.Lstat(filepath.Join(serverDir, name))
		if err != nil || !info.IsDir() {
			return
		}
		seen[name] = true
		out = append(out, name)
	}
	add(world)
	add(world + "_nether")
	add(world + "_the_end")
	for _, custom := range bukkitCustomWorlds(serverDir) {
		add(custom)
		add(custom + "_nether")
		add(custom + "_the_end")
	}
	sort.Strings(out)
	return out
}

// WorldScopeNames returns the candidate scope names for a world name
// without requiring them to exist (restore matching against an archive).
func WorldScopeNames(world string) []string {
	if world == "" {
		world = "world"
	}
	return []string{world, world + "_nether", world + "_the_end"}
}

// bukkitCustomWorlds reads the top-level `worlds:` mapping from
// bukkit.yml, where Paper/Spigot servers declare custom worlds. Only
// the mapping keys are read; values are generator settings.
func bukkitCustomWorlds(serverDir string) []string {
	data, err := security.ReadRegular(serverDir, "bukkit.yml", 1<<20)
	if err != nil {
		return nil
	}
	var out []string
	inWorlds := false
	worldIndent := -1
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		trimmed := strings.TrimSpace(line)
		if indent == 0 {
			inWorlds = trimmed == "worlds:" || strings.HasPrefix(trimmed, "worlds: ")
			worldIndent = -1
			continue
		}
		if !inWorlds {
			continue
		}
		// Only the first mapping level under worlds: names worlds.
		// Deeper keys (generator:, generator-settings:) are settings
		// for that world, never worlds themselves — treating one as a
		// world would pull an unrelated folder into backup/reset scope.
		if worldIndent < 0 {
			worldIndent = indent
		}
		if indent != worldIndent {
			continue
		}
		key, _, ok := strings.Cut(trimmed, ":")
		key = strings.Trim(strings.TrimSpace(key), "\"'")
		if ok && key != "" && !strings.ContainsAny(key, "/\\") {
			out = append(out, key)
		}
	}
	return out
}

// IsSessionLock reports whether a path is a Minecraft session lock, which
// must never be archived: restoring one can make a world look owned by a
// dead process.
func IsSessionLock(rel string) bool {
	return filepath.Base(rel) == "session.lock"
}

package app

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
)

// Bedrock update adapter on the existing update transaction: the
// candidate starts as a copy of the live server, the new BDS package is
// overlaid, and identity/world/config paths are never taken from the
// package. The protected pre-update backup plus whole-state swap give
// rollback; a failed health check after start rolls back automatically.

var bedrockPreservedPaths = map[string]bool{
	"worlds": true, "server.properties": true,
	"allowlist.json": true, "permissions.json": true,
	"keys": true, "config": true,
	"development_behavior_packs": true, "development_resource_packs": true,
}

func newerBedrockVersion(installed, release string) bool {
	parse := func(v string) ([4]int, bool) {
		var numbers [4]int
		fields := strings.Split(strings.TrimSpace(v), ".")
		if len(fields) < 3 || len(fields) > 4 {
			return numbers, false
		}
		for i, field := range fields {
			n, err := strconv.Atoi(field)
			if err != nil || n < 0 {
				return numbers, false
			}
			numbers[i] = n
		}
		return numbers, true
	}
	old, ok := parse(installed)
	next, valid := parse(release)
	if !valid {
		return false
	}
	if !ok {
		return true // unknown installed version: offer, never assume current
	}
	for i := range old {
		if next[i] != old[i] {
			return next[i] > old[i]
		}
	}
	return false
}

// bedrockPackVersion identifies a staged BDS package: binary must be
// present for this platform; version comes from the vanilla pack layer
// (inferred) when the source did not name one.
func bedrockPackVersion(root string) (string, error) {
	profile, _ := game.Lookup(game.Bedrock)
	if _, err := profile.Launch(root, "", "", "", ""); err != nil {
		return "", errors.New("the package does not contain the Bedrock server binary for this platform")
	}
	return minecraft.DetectBedrockVersion(root).Version, nil
}

func (a *App) stageBedrockUpdate(id, root, pack, candidate string) error {
	if _, err := bedrockPackVersion(pack); err != nil {
		return err
	}
	for _, base := range []string{root, pack} {
		if err := filepath.WalkDir(base, func(path string, e os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.Type()&os.ModeSymlink != 0 {
				return errors.New("Bedrock updates require a server directory without symbolic links")
			}
			return nil
		}); err != nil {
			return err
		}
	}
	size := files.DirSize(root) + files.DirSize(pack)
	report := a.updateByteProgress(id, size)
	var copied int64
	progress := func(n int64) { copied += n; report(copied) }
	if err := files.CopyTreeWithProgress(root, candidate, progress); err != nil {
		return err
	}
	// Drop stale shipped vanilla pack layers so the candidate carries
	// only the new release's; custom packs beside them stay.
	for _, packsDir := range []string{"behavior_packs", "resource_packs"} {
		entries, err := os.ReadDir(filepath.Join(candidate, packsDir))
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() && isShippedSystemPackLayer(entry.Name()) {
				if err := os.RemoveAll(filepath.Join(candidate, packsDir, entry.Name())); err != nil {
					return err
				}
			}
		}
	}
	if err := files.CopyTreeFiltered(pack, candidate, progress, func(rel string) bool {
		top := strings.Split(filepath.ToSlash(rel), "/")[0]
		return bedrockPreservedPaths[top]
	}); err != nil {
		return err
	}
	// Health gate before publication: binary present/executable,
	// properties parse in the Bedrock dialect, endpoints resolve.
	profile, _ := game.Lookup(game.Bedrock)
	if err := profile.Prepare(candidate); err != nil {
		return err
	}
	if _, err := minecraft.ReadPropertiesEdition(candidate, minecraft.EditionBedrock); err != nil {
		return err
	}
	if _, err := profile.Endpoints(candidate); err != nil {
		return err
	}
	return files.ValidateTree(candidate)
}

// isShippedSystemPackLayer reports whether a pack folder is a BDS
// shipped system layer (vanilla/chemistry/editor, or a
// version-suffixed vanilla_/chemistry_/experimental_ layer), as
// opposed to a user's own pack that merely shares the prefix
// (vanilla_custom, chemistry_custom), which an update must never
// delete. Case-insensitive, matching system-pack classification.
func isShippedSystemPackLayer(name string) bool {
	name = strings.ToLower(name)
	if name == "vanilla" || name == "chemistry" || name == "editor" {
		return true
	}
	for _, prefix := range []string{"vanilla_", "chemistry_", "experimental_"} {
		rest, ok := strings.CutPrefix(name, prefix)
		if !ok || rest == "" {
			continue
		}
		version := true
		for _, part := range strings.Split(rest, ".") {
			if part == "" {
				version = false
				break
			}
			for _, c := range part {
				if c < '0' || c > '9' {
					version = false
				}
			}
		}
		if version {
			return true
		}
	}
	return false
}

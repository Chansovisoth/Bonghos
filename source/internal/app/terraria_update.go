package app

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
)

func newerTerrariaVersion(installed, release string) bool {
	parse := func(v string) ([4]int, bool) {
		var numbers [4]int
		fields := strings.Split(v, ".")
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
	if !ok || !valid {
		return false
	}
	for i := range old {
		if next[i] != old[i] {
			return next[i] > old[i]
		}
	}
	return false
}

// Only overlay files from the official runtime for this host. Keep the original
// layout, including custom worlds, rollbacks, ban lists and configuration.
func (a *App) stageTerrariaUpdate(id, root, pack, candidate, version string) error {
	if version == "" || game.TerrariaVersion(pack) != version {
		return errors.New("Terraria package changed after preparation")
	}
	prefix := ""
	if _, err := os.Lstat(filepath.Join(root, game.TerrariaBinary())); errors.Is(err, os.ErrNotExist) {
		prefix = game.DistributionFolder()
	}
	size := files.DirSize(root) + files.DirSize(pack)
	report := a.updateByteProgress(id, size)
	var copied int64
	progress := func(n int64) { copied += n; report(copied) }
	// Refuse redirected writes during the overlay.
	for _, base := range []string{root, pack} {
		if err := filepath.WalkDir(base, func(path string, e os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.Type()&os.ModeSymlink != 0 {
				return errors.New("Terraria updates require a server directory without symbolic links")
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if err := files.CopyTreeWithProgress(root, candidate, progress); err != nil {
		return err
	}
	dest := filepath.Join(candidate, prefix)
	if err := files.CopyTreeFiltered(pack, dest, progress, func(rel string) bool {
		switch strings.ToLower(filepath.Base(rel)) {
		case "worlds", "serverconfig.txt", "banlist.txt", "favorites.json", "server-icon.png":
			return true
		}
		return strings.Contains(strings.ToLower(rel), ".wld")
	}); err != nil {
		return err
	}
	if game.TerrariaVersion(candidate) != version {
		return errors.New("could not verify updated Terraria version")
	}
	return (game.Profile{ID: game.Terraria}).Prepare(candidate)
}

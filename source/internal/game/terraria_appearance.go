package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/security"
)

// TerrariaAppearanceFile is the file the optional Bonghos TShock plugin
// (source/plugins/tshock-avatar) writes into the server directory. Vanilla
// Terraria servers never produce it, so its absence is not an error.
// Contract (version 1):
//
//	{"version":1,"updated_at":"<RFC3339>","players":[
//	  {"name":"...","updated_at":"<RFC3339>","appearance":{...}}]}
//
// The plugin rewrites the whole file atomically (temp file + rename) and
// keeps last-seen entries for offline players, so Bonghos only has to merge
// entries that are newer than what it already stored.
const TerrariaAppearanceFile = "bonghos-avatars.json"

const (
	maxTerrariaAppearanceBytes   = 1 << 20
	maxTerrariaAppearancePlayers = 255
	maxTerrariaItemID            = 100000
)

// TerrariaColors are "#rrggbb" strings; empty means the plugin did not
// report that color and renderers should use their default.
type TerrariaColors struct {
	Hair       string `json:"hair,omitempty"`
	Skin       string `json:"skin,omitempty"`
	Eye        string `json:"eye,omitempty"`
	Shirt      string `json:"shirt,omitempty"`
	Undershirt string `json:"undershirt,omitempty"`
	Pants      string `json:"pants,omitempty"`
	Shoes      string `json:"shoes,omitempty"`
}

// TerrariaAppearance is one player's last-seen look. Equipment slices hold
// Terraria item type IDs (0 = empty slot) in Terraria's own slot order:
// armor is 20 slots (3 armor, 7 accessories, 3 vanity armor, 7 vanity
// accessories), dye 10, misc_equip/misc_dye 5 each (pet, light pet,
// minecart, mount, hook). Shorter slices mean the plugin reported fewer
// slots; renderers must tolerate any length.
type TerrariaAppearance struct {
	Hair        int            `json:"hair"`
	HairDye     int            `json:"hair_dye"`
	SkinVariant int            `json:"skin_variant"`
	Male        bool           `json:"male"`
	Colors      TerrariaColors `json:"colors"`
	Armor       []int          `json:"armor,omitempty"`
	Dye         []int          `json:"dye,omitempty"`
	MiscEquip   []int          `json:"misc_equip,omitempty"`
	MiscDye     []int          `json:"misc_dye,omitempty"`
	HideVisual  []bool         `json:"hide_visual,omitempty"`
	HideMisc    []bool         `json:"hide_misc,omitempty"`
}

// TerrariaAppearanceEntry is one validated, normalized player record.
type TerrariaAppearanceEntry struct {
	Name       string
	UpdatedAt  time.Time
	Appearance TerrariaAppearance
}

type terrariaAppearanceFile struct {
	Version   int    `json:"version"`
	UpdatedAt string `json:"updated_at"`
	Players   []struct {
		Name       string             `json:"name"`
		UpdatedAt  string             `json:"updated_at"`
		Appearance TerrariaAppearance `json:"appearance"`
	} `json:"players"`
}

var terrariaColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// ReadTerrariaAppearances reads and validates the plugin file in dir.
// A missing file returns no entries and no error. Entries with an invalid
// name are skipped; out-of-range values are clamped or dropped rather than
// rejecting the whole file, because the file is written by a game server
// plugin Bonghos does not control. Duplicate names (case-insensitive) keep
// the newest updated_at.
func ReadTerrariaAppearances(dir string) ([]TerrariaAppearanceEntry, error) {
	data, err := security.ReadRegular(dir, TerrariaAppearanceFile, maxTerrariaAppearanceBytes)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var fileTime time.Time
	if info, statErr := os.Lstat(filepath.Join(dir, TerrariaAppearanceFile)); statErr == nil {
		fileTime = info.ModTime().UTC()
	}
	return ParseTerrariaAppearances(data, fileTime)
}

// ParseTerrariaAppearances validates raw plugin-file bytes. fallback is
// used as updated_at when neither the entry nor the file carries a valid
// timestamp (normally the file's mtime).
func ParseTerrariaAppearances(data []byte, fallback time.Time) ([]TerrariaAppearanceEntry, error) {
	var raw terrariaAppearanceFile
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("invalid %s: %w", TerrariaAppearanceFile, err)
	}
	if raw.Version > 1 {
		return nil, fmt.Errorf("%s version %d is newer than this Bonghos understands", TerrariaAppearanceFile, raw.Version)
	}
	fileTime := parseAppearanceTime(raw.UpdatedAt, fallback)
	byName := map[string]TerrariaAppearanceEntry{}
	var order []string
	for _, p := range raw.Players {
		name := strings.TrimSpace(p.Name)
		// Same name rules as console join/leave parsing, so appearance
		// entries can always be matched to tracked players.
		if !validTerrariaPlayerName(name) {
			continue
		}
		entry := TerrariaAppearanceEntry{
			Name:       name,
			UpdatedAt:  parseAppearanceTime(p.UpdatedAt, fileTime),
			Appearance: normalizeTerrariaAppearance(p.Appearance),
		}
		key := strings.ToLower(name)
		if existing, ok := byName[key]; ok {
			if entry.UpdatedAt.Before(existing.UpdatedAt) {
				continue
			}
		} else {
			if len(order) >= maxTerrariaAppearancePlayers {
				continue
			}
			order = append(order, key)
		}
		byName[key] = entry
	}
	entries := make([]TerrariaAppearanceEntry, 0, len(order))
	for _, key := range order {
		entries = append(entries, byName[key])
	}
	return entries, nil
}

func validTerrariaPlayerName(name string) bool {
	if name == "" || len([]rune(name)) > 20 || strings.TrimSpace(name) != name {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune("<>[]:", r) {
			return false
		}
	}
	return true
}

func parseAppearanceTime(value string, fallback time.Time) time.Time {
	if t, err := time.Parse(time.RFC3339, strings.TrimSpace(value)); err == nil {
		return t.UTC()
	}
	return fallback
}

func normalizeTerrariaAppearance(a TerrariaAppearance) TerrariaAppearance {
	a.Hair = clampAppearance(a.Hair, 0, 999)
	a.HairDye = clampAppearance(a.HairDye, 0, 255)
	a.SkinVariant = clampAppearance(a.SkinVariant, 0, 63)
	a.Colors.Hair = normalizeTerrariaColor(a.Colors.Hair)
	a.Colors.Skin = normalizeTerrariaColor(a.Colors.Skin)
	a.Colors.Eye = normalizeTerrariaColor(a.Colors.Eye)
	a.Colors.Shirt = normalizeTerrariaColor(a.Colors.Shirt)
	a.Colors.Undershirt = normalizeTerrariaColor(a.Colors.Undershirt)
	a.Colors.Pants = normalizeTerrariaColor(a.Colors.Pants)
	a.Colors.Shoes = normalizeTerrariaColor(a.Colors.Shoes)
	a.Armor = normalizeTerrariaItems(a.Armor, 20)
	a.Dye = normalizeTerrariaItems(a.Dye, 10)
	a.MiscEquip = normalizeTerrariaItems(a.MiscEquip, 5)
	a.MiscDye = normalizeTerrariaItems(a.MiscDye, 5)
	a.HideVisual = truncateBools(a.HideVisual, 20)
	a.HideMisc = truncateBools(a.HideMisc, 5)
	return a
}

func clampAppearance(value, low, high int) int {
	return min(max(value, low), high)
}

func normalizeTerrariaColor(value string) string {
	value = strings.TrimSpace(value)
	if !terrariaColor.MatchString(value) {
		return ""
	}
	return strings.ToLower(value)
}

func normalizeTerrariaItems(items []int, limit int) []int {
	if len(items) == 0 {
		return nil
	}
	if len(items) > limit {
		items = items[:limit]
	}
	out := make([]int, len(items))
	for i, id := range items {
		out[i] = clampAppearance(id, 0, maxTerrariaItemID)
	}
	return out
}

func truncateBools(values []bool, limit int) []bool {
	if len(values) == 0 {
		return nil
	}
	if len(values) > limit {
		values = values[:limit]
	}
	return append([]bool(nil), values...)
}

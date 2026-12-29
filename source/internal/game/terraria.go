package game

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

var terrariaReady = regexp.MustCompile(`^(?::\s*)?server started\.?$`)
var terrariaVersion = regexp.MustCompile(`^Version ([0-9]+(?:\.[0-9]+){2,4})\b`)

func TerrariaVersion(dir string) string {
	for _, name := range []string{"changelog.txt", DistributionFolder() + "/changelog.txt"} {
		f, err := security.OpenRegular(dir, name)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Scan()
		f.Close()
		if m := terrariaVersion.FindStringSubmatch(strings.TrimPrefix(sc.Text(), "\ufeff")); m != nil {
			return m[1]
		}
	}
	return ""
}

const defaultTerrariaConfig = "world=Worlds/world.wld\nworldname=Terraria\nworldpath=Worlds\nautocreate=1\ndifficulty=0\nport=7777\nmaxplayers=8\nbanlist=banlist.txt\nupnp=0\npriority=1\nlanguage=en-US\n"

// TerrariaWorlds lists the native save folders and the project root.
func TerrariaWorlds(dir string) []string {
	var worlds []string
	for _, sub := range []string{"Worlds", "worlds", "."} {
		path := filepath.Join(dir, sub)
		if info, err := os.Lstat(path); err != nil || !info.IsDir() {
			continue
		}
		entries, _ := os.ReadDir(path)
		for _, e := range entries {
			if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".wld") && !strings.ContainsAny(e.Name(), "\r\n\\:") {
				worlds = append(worlds, filepath.ToSlash(filepath.Join(sub, e.Name())))
			}
		}
	}
	return worlds
}

func initialTerrariaSettings(dir string) string {
	data := defaultTerrariaConfig
	if worlds := TerrariaWorlds(dir); len(worlds) > 0 {
		data = strings.Replace(data, "Worlds/world.wld", worlds[0], 1)
		data = strings.Replace(data, "autocreate=1\n", "", 1)
	}
	return data
}

func prepareTerraria(dir string) error {
	path := filepath.Join(dir, "serverconfig.txt")
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return config.AtomicWrite(path, []byte(initialTerrariaSettings(dir)), 0600)
}

// Keep writable files portable across duplicates, moves and restores. Never
// follow links, including dangling links, when generating a new world.
func terrariaPath(dir, name string) (string, error) {
	if name == "" || filepath.IsAbs(name) || strings.ContainsAny(name, "\\:\r\n\x00") || !filepath.IsLocal(name) || strings.Contains(name, "../") {
		return "", errors.New("use a relative path inside this server")
	}
	path := dir
	for _, part := range strings.Split(filepath.ToSlash(filepath.Clean(name)), "/") {
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if info != nil && info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("symbolic links are not allowed")
		}
	}
	return path, nil
}

func TerrariaWorld(dir string) (string, error) {
	props, err := ReadSettings(dir, Profile{ID: Terraria})
	name := props["world"]
	if errors.Is(err, os.ErrNotExist) {
		// Match the world that first start would select for a linked folder.
		if worlds := TerrariaWorlds(dir); len(worlds) != 0 {
			name = worlds[0]
		}
	} else if err != nil {
		return "", err
	}
	if _, err := terrariaPath(dir, name); err != nil || !strings.HasSuffix(name, ".wld") {
		return "", errors.New("choose a .wld file inside the server directory")
	}
	return regular(dir, name)
}

// TerrariaBanlist returns the configured ban list when it is a regular
// file within the server directory.
func TerrariaBanlist(dir string, props map[string]string) (string, error) {
	name := props["banlist"]
	if name == "" {
		name = "banlist.txt"
	}
	if _, err := terrariaPath(dir, name); err != nil {
		return "", err
	}
	name = filepath.Clean(name)
	if _, err := regular(dir, name); err != nil {
		return "", err
	}
	return name, nil
}

var terrariaLimits = map[string][2]int{
	"port": {1, 65535}, "maxplayers": {1, 255}, "autocreate": {1, 3}, "difficulty": {0, 3},
	"worldrollbackstokeep": {0, 99}, "secure": {0, 1}, "npcstream": {0, 60}, "priority": {0, 5}, "slowliquids": {0, 1},
}

var terrariaJourney = regexp.MustCompile(`^journeypermission_(time_set(frozen|dawn|noon|dusk|midnight|speed)|godmode|wind_set(strength|frozen)|rain_set(strength|frozen)|increaseplacementrange|setdifficulty|biomespread_setfrozen|setspawnrate)$`)
var terrariaSeed = regexp.MustCompile(`^seed_(celebration|theconstant|notthebees|notraps|fortheworthy|remix|drunk|zenith|skyblock)$`)

// TerrariaSpecialSeeds maps each special-seed setting to its bit in the
// formatted world seed ("size.difficulty.evil.special.identifier"). The
// seed_* config keys override the seed text, which would discard the evil
// biome encoded in it, so Bonghos folds special seeds into this bitmask
// instead of writing seed_* keys. Skyblock has no seed_* key at all.
var TerrariaSpecialSeeds = map[string]int{
	"seed_drunk": 1, "seed_notthebees": 2, "seed_fortheworthy": 4,
	"seed_celebration": 8, "seed_theconstant": 16, "seed_remix": 32,
	"seed_notraps": 64, "seed_zenith": 128, "seed_skyblock": 256,
}

// TerrariaLanguages are the server language codes from the shipped
// serverconfig.txt example (1.4.6.2, including ja-JP, ko-KR and zh-Hant).
var TerrariaLanguages = map[string]bool{
	"en-US": true, "de-DE": true, "it-IT": true, "fr-FR": true,
	"es-ES": true, "ru-RU": true, "zh-Hans": true, "pt-BR": true,
	"pl-PL": true, "ja-JP": true, "ko-KR": true, "zh-Hant": true,
}

func ValidateTerrariaValue(key, value string) error {
	if strings.ContainsAny(value, "\r\n\x00") || len(value) > 512 || strings.TrimSpace(value) != value {
		return fmt.Errorf("invalid %s value", key)
	}
	limits, number := terrariaLimits[key]
	if terrariaJourney.MatchString(key) {
		limits, number = [2]int{0, 2}, true
	}
	if terrariaSeed.MatchString(key) {
		limits, number = [2]int{0, 1}, true
	}
	if number {
		if value == "" && (key == "autocreate" || terrariaJourney.MatchString(key) || terrariaSeed.MatchString(key)) {
			return nil
		}
		n, err := strconv.Atoi(value)
		if err != nil || n < limits[0] || n > limits[1] {
			return fmt.Errorf("%s must be between %d and %d", key, limits[0], limits[1])
		}
		return nil
	}
	switch key {
	case "ip":
		if value != "" && (net.ParseIP(value).To4() == nil || strings.Contains(value, ":")) {
			return errors.New("use an IPv4 address or leave the bind address blank")
		}
	case "world":
		if !strings.HasSuffix(value, ".wld") || !filepath.IsLocal(value) || strings.ContainsAny(value, "\\:") {
			return errors.New("enter a relative world file ending in .wld")
		}
	case "worldname":
		if len([]rune(value)) > 64 || strings.ContainsAny(value, "/\\") {
			return errors.New("use a world name up to 64 characters without path separators")
		}
	case "language":
		if !TerrariaLanguages[value] {
			return errors.New("choose a supported Terraria server language")
		}
	case "seed", "motd", "password":
	case "worldevil":
		if value != "" && value != "0" && value != "1" && value != "2" {
			return errors.New("world evil must be Random, Corruption or Crimson")
		}
	default:
		return fmt.Errorf("unsupported Terraria setting %q", key)
	}
	return nil
}

func validateTerrariaPaths(dir string, props map[string]string) (string, error) {
	for _, key := range []string{"world", "worldpath", "banlist"} {
		name := props[key]
		if name == "" && key == "banlist" {
			name = "banlist.txt"
		}
		if name == "" && key == "worldpath" {
			continue
		}
		if _, err := terrariaPath(dir, name); err != nil {
			return "", fmt.Errorf("%s: %w", key, err)
		}
	}
	if err := ValidateTerrariaValue("world", props["world"]); err != nil {
		return "", err
	}
	path := filepath.Join(dir, props["world"])
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		if props["autocreate"] == "" || ValidateTerrariaValue("autocreate", props["autocreate"]) != nil {
			return "", errors.New("upload the world or choose a world size to create it on startup")
		}
	} else if err != nil {
		return "", err
	} else if !info.Mode().IsRegular() {
		return "", errors.New("the selected world must be a regular file")
	}
	return path, nil
}

// parseTerrariaSeed splits a formatted world seed
// "size.difficulty.evil.special.identifier". Evil 0 means random (the
// server reports Evil: -1 for it); anything else is a plain identifier.
func parseTerrariaSeed(seed string) ([]string, bool) {
	parts := strings.SplitN(seed, ".", 5)
	if len(parts) != 5 {
		return nil, false
	}
	size, err1 := strconv.Atoi(parts[0])
	diff, err2 := strconv.Atoi(parts[1])
	evil, err3 := strconv.Atoi(parts[2])
	special, err4 := strconv.Atoi(parts[3])
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil ||
		size < 1 || size > 3 || diff < 1 || diff > 4 ||
		evil < 0 || evil > 2 || special < 0 || special > 511 {
		return nil, false
	}
	return parts, true
}

// TerrariaSeedEvil extracts the evil biome (1 Corruption, 2 Crimson) from a
// formatted world seed; "0" means random or unformatted.
func TerrariaSeedEvil(seed string) string {
	if parts, ok := parseTerrariaSeed(seed); ok {
		return parts[2]
	}
	return "0"
}

// TerrariaSeedSpecial extracts the special-seed bitmask from a formatted
// world seed, or 0 for a plain identifier.
func TerrariaSeedSpecial(seed string) int {
	if parts, ok := parseTerrariaSeed(seed); ok {
		special, _ := strconv.Atoi(parts[3])
		return special
	}
	return 0
}

// ComposeTerrariaSeed encodes size/difficulty/evil/special seeds into the
// seed, the only server-side way to choose Corruption vs Crimson
// (serverconfig.txt has no evil option) without seed_* keys overriding the
// seed text. Difficulty here is the serverconfig value 0-3; the seed format
// uses 1-4. A random evil with no special seeds leaves the identifier
// untouched; a blank identifier gets a random one when formatting is needed.
// A seed that is already formatted keeps its size/difficulty parts, so a
// pasted seed is only adjusted for the explicit evil/special choices.
func ComposeTerrariaSeed(size, difficulty, evil string, special int, seed string) string {
	if parts, ok := parseTerrariaSeed(seed); ok {
		if evil == "1" || evil == "2" || evil == "0" {
			parts[2] = evil
		}
		parts[3] = strconv.Itoa(special)
		if parts[2] == "0" && special == 0 {
			return parts[4]
		}
		return strings.Join(parts, ".")
	}
	if evil != "1" && evil != "2" && special == 0 {
		return seed
	}
	if evil != "1" && evil != "2" {
		evil = "0"
	}
	diff, _ := strconv.Atoi(difficulty)
	if diff < 0 || diff > 3 {
		diff = 0
	}
	if size != "1" && size != "2" && size != "3" {
		size = "1"
	}
	identifier := seed
	if identifier == "" {
		identifier = strconv.Itoa(int(time.Now().UnixNano() % 2147483647))
	}
	return fmt.Sprintf("%s.%d.%s.%d.%s", size, diff+1, evil, special, identifier)
}

// Merge a single form submission atomically, retaining comments and settings
// from newer releases. Clear optional values by removing their directives.
func WriteTerrariaSettings(dir string, changes map[string]string) error {
	data, err := security.ReadRegular(dir, "serverconfig.txt", 2<<20)
	if errors.Is(err, os.ErrNotExist) {
		data = []byte(initialTerrariaSettings(dir))
	} else if err != nil {
		return err
	}
	var lines []string
	props := map[string]string{}
	existing := map[string]string{}
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(strings.TrimPrefix(line, "\ufeff")), "=")
		key = strings.ToLower(strings.TrimSpace(key))
		if ok {
			existing[key] = strings.TrimSpace(value)
			if _, replaced := changes[key]; replaced {
				continue
			}
			props[key] = strings.TrimSpace(value)
		}
		lines = append(lines, strings.TrimSuffix(line, "\r"))
	}
	evil, hasEvil := changes["worldevil"]
	delete(changes, "worldevil")
	if hasEvil {
		if err := ValidateTerrariaValue("worldevil", evil); err != nil {
			return err
		}
	}
	// Effective special seeds come from legacy seed_* keys and from the
	// bitmask of an already formatted seed alike.
	effectiveSpecial := TerrariaSeedSpecial(existing["seed"])
	for key, bit := range TerrariaSpecialSeeds {
		if existing[key] == "1" {
			effectiveSpecial |= bit
		}
	}
	// Journey permissions only exist in Journey mode (difficulty 3). Reject
	// changes to them for other difficulties instead of writing settings the
	// server will ignore; unchanged resubmits and clearing stay allowed.
	difficulty := props["difficulty"]
	if changed, ok := changes["difficulty"]; ok {
		difficulty = changed
	}
	if difficulty != "3" {
		for key, value := range changes {
			if terrariaJourney.MatchString(key) && value != "" && value != existing[key] {
				return errors.New("Journey permissions only apply when the difficulty is Journey")
			}
		}
	}
	// World-creation settings are baked into the .wld file: once it exists
	// the server ignores them, so refuse changes instead of silently
	// pretending they applied. Equal values (form resubmits) are fine.
	worldName := props["world"]
	if changed, ok := changes["world"]; ok {
		worldName = changed
	}
	worldExists := false
	if worldPath, err := terrariaPath(dir, worldName); err == nil {
		if info, statErr := os.Stat(worldPath); statErr == nil && info.Mode().IsRegular() {
			worldExists = true
			for _, key := range []string{"autocreate", "difficulty", "worldname", "seed"} {
				if value, changed := changes[key]; changed && value != existing[key] {
					return fmt.Errorf("%s is fixed when the world is created; create a new world to change it", key)
				}
			}
			if hasEvil && evil != "" && evil != TerrariaSeedEvil(existing["seed"]) {
				return errors.New("world evil is fixed when the world is created; create a new world to change it")
			}
			for key, bit := range TerrariaSpecialSeeds {
				if value, changed := changes[key]; changed {
					current := "0"
					if effectiveSpecial&bit != 0 {
						current = "1"
					}
					if value != "" && value != current {
						return errors.New("special seeds are fixed when the world is created; create a new world to change them")
					}
				}
			}
		}
	}
	for k, v := range changes {
		if err := ValidateTerrariaValue(k, v); err != nil {
			return err
		}
		props[k] = v
	}
	// Fold special seeds into the seed bitmask whenever the submission
	// touches seed, evil or a special seed, migrating legacy seed_* keys
	// (which override the seed text and would discard the evil choice).
	// Unrelated saves and existing worlds keep the file as it is.
	_, seedTouched := changes["seed"]
	specialTouched := false
	for key := range TerrariaSpecialSeeds {
		if _, ok := changes[key]; ok {
			specialTouched = true
		}
	}
	if worldExists {
		// Unchanged special-seed resubmits must not rewrite seed_* keys.
		for key := range TerrariaSpecialSeeds {
			delete(changes, key)
		}
	} else if hasEvil || seedTouched || specialTouched {
		special := effectiveSpecial
		if seedTouched {
			// A newly entered formatted seed carries its own bitmask;
			// legacy seed_* keys still union in unless toggled off below.
			special = TerrariaSeedSpecial(props["seed"])
			for key, bit := range TerrariaSpecialSeeds {
				if existing[key] == "1" {
					special |= bit
				}
			}
		}
		for key, bit := range TerrariaSpecialSeeds {
			switch changes[key] {
			case "1":
				special |= bit
			case "0", "":
				if _, changed := changes[key]; changed {
					special &^= bit
				}
			}
			changes[key] = ""
			delete(props, key)
		}
		if !hasEvil {
			evil = TerrariaSeedEvil(props["seed"])
		}
		seed := ComposeTerrariaSeed(props["autocreate"], props["difficulty"], evil, special, props["seed"])
		props["seed"] = seed
		changes["seed"] = seed
	}
	if _, err := validateTerrariaPaths(dir, props); err != nil {
		return err
	}
	kept := lines[:0]
	for _, line := range lines {
		if key, _, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			if _, replaced := changes[strings.ToLower(strings.TrimSpace(key))]; replaced {
				continue
			}
		}
		kept = append(kept, line)
	}
	lines = kept
	var keys []string
	for k, v := range changes {
		if v != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		lines = append(lines, k+"="+changes[k])
	}
	return config.AtomicWrite(filepath.Join(dir, "serverconfig.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0600)
}

func (p Profile) terrariaLaunch(dir string) (Launch, error) {
	bin, err := terrariaExecutable(dir)
	if err != nil {
		return Launch{}, err
	}
	if err := prepareTerraria(dir); err != nil {
		return Launch{}, err
	}
	props, err := ReadSettings(dir, p)
	if err != nil {
		return Launch{}, err
	}
	for _, k := range []string{"ip", "port", "maxplayers", "difficulty", "autocreate"} {
		if val, exists := props[k]; exists {
			if err := ValidateTerrariaValue(k, val); err != nil {
				return Launch{}, err
			}
		}
	}
	world, err := validateTerrariaPaths(dir, props)
	if err != nil {
		return Launch{}, err
	}
	if err := os.MkdirAll(filepath.Dir(world), 0750); err != nil {
		return Launch{}, err
	}
	if info, err := os.Stat(bin); err == nil && info.Mode().Perm()&0100 == 0 {
		if err := os.Chmod(bin, 0750); err != nil {
			return Launch{}, err
		}
	}
	endpoints, err := p.Endpoints(dir)
	if err != nil {
		return Launch{}, err
	}
	args := []string{bin, "-config", filepath.Join(dir, "serverconfig.txt"), "-savedirectory", dir, "-noupnp", "-port", strconv.Itoa(endpoints[0].Port)}
	if ip := props["ip"]; ip != "" {
		args = append(args, "-ip", ip)
	}
	// Terraria reads serverconfig.txt after command-line options. Normalize a
	// private copy for this run so duplicate directives cannot override the
	// checked endpoint or world.
	if !TerrariaLanguages[props["language"]] {
		props["language"] = "en-US"
	}
	if ValidateTerrariaValue("priority", props["priority"]) != nil {
		// Match the shipped example's default when the key is absent.
		props["priority"] = "1"
	}
	props["upnp"] = "0"
	var settings strings.Builder
	var keys []string
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if strings.ContainsAny(key+props[key], "\r\n\x00") {
			return Launch{}, errors.New("invalid Terraria configuration line")
		}
		fmt.Fprintf(&settings, "%s=%s\n", key, props[key])
	}
	if runtime.GOOS == "windows" {
		return Launch{TerrariaConfig: settings.String(), Args: args, Dir: dir, Endpoints: endpoints}, nil
	}
	libs := filepath.Dir(bin)
	return Launch{TerrariaConfig: settings.String(), Args: args, Env: []string{"LD_LIBRARY_PATH=" + libs + ":" + filepath.Join(libs, "lib64"), "MONO_IOMAP=all", "XDG_DATA_HOME=" + dir, "HOME=" + dir, "LANG=C.UTF-8"}, Dir: dir, Endpoints: endpoints}, nil
}

var terrariaPlayer = regexp.MustCompile(`^([^<>\[\]:\p{C}]{1,20}) has (joined|left)\.$`)
var terrariaProgress = regexp.MustCompile(`^(?:[0-9]+\.[0-9]+% - |(?:Loading world data|Settling liquids|Saving world data|Validating world save):? [0-9]+%)`)

func TerrariaPlayerEvent(line string) (string, bool) {
	m := terrariaPlayer.FindStringSubmatch(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), ":")))
	if m == nil || strings.TrimSpace(m[1]) != m[1] {
		return "", false
	}
	return m[1], m[2] == "joined"
}

func IsTerrariaProgress(line string) bool { return terrariaProgress.MatchString(line) }

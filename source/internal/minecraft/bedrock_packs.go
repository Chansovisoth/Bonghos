package minecraft

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

// BedrockPack is one behavior/resource pack found on disk. System packs
// shipped with BDS (vanilla/chemistry/experimental/editor layers) are
// counted separately and never offered for toggling: copying a pack
// folder alone does nothing, activation is the world_*_packs.json list.
type BedrockPack struct {
	Kind                string   `json:"kind"` // behavior | resource
	Name                string   `json:"name"`
	Description         string   `json:"description,omitempty"`
	UUID                string   `json:"uuid,omitempty"`
	Version             string   `json:"version,omitempty"`
	VersionParts        []int    `json:"-"`
	Path                string   `json:"path"`   // relative to server root, slash form
	Source              string   `json:"source"` // server | development | world
	Active              bool     `json:"active"`
	ActiveOrder         int      `json:"active_order,omitempty"`
	System              bool     `json:"-"`
	Dependencies        []string `json:"dependencies,omitempty"`
	MissingDependencies []string `json:"missing_dependencies,omitempty"`
	Error               string   `json:"error,omitempty"`
	Warning             string   `json:"warning,omitempty"`
}

// BedrockPacksState is the Configuration view of Bedrock packs.
type BedrockPacksState struct {
	LevelName   string        `json:"level_name"`
	WorldExists bool          `json:"world_exists"`
	Packs       []BedrockPack `json:"packs"`
	SystemCount int           `json:"system_count"`
	Warnings    []string      `json:"warnings,omitempty"`
}

func bedrockLevelName(dir string) string {
	props, _ := ReadPropertiesEdition(dir, EditionBedrock)
	level := strings.TrimSpace(props["level-name"])
	if level == "" || level == "." || strings.Contains(level, "..") ||
		filepath.IsAbs(level) || strings.ContainsAny(level, "/\\") {
		return "Bedrock level"
	}
	return level
}

type packManifest struct {
	Header struct {
		Name             string          `json:"name"`
		Description      string          `json:"description"`
		UUID             string          `json:"uuid"`
		Version          json.RawMessage `json:"version"`
		MinEngineVersion json.RawMessage `json:"min_engine_version"`
	} `json:"header"`
	Modules []struct {
		Type string `json:"type"`
	} `json:"modules"`
	Dependencies []struct {
		UUID string `json:"uuid"`
	} `json:"dependencies"`
}

func parsePackVersion(raw json.RawMessage) ([]int, string) {
	if len(raw) == 0 {
		return nil, ""
	}
	var parts []int
	if json.Unmarshal(raw, &parts) == nil && len(parts) > 0 {
		text := make([]string, len(parts))
		for i, p := range parts {
			text[i] = strconv.Itoa(p)
		}
		return parts, strings.Join(text, ".")
	}
	var text string
	if json.Unmarshal(raw, &text) == nil && text != "" {
		for _, piece := range strings.Split(text, ".") {
			n, err := strconv.Atoi(piece)
			if err != nil {
				return nil, text
			}
			parts = append(parts, n)
		}
		return parts, text
	}
	return nil, ""
}

func isSystemPackFolder(name string) bool {
	name = strings.ToLower(name)
	if name == "vanilla" || name == "chemistry" || name == "editor" {
		return true
	}
	// Shipped layers are version-suffixed (vanilla_1.26.51). A user's
	// own vanilla_custom pack is not a system pack and stays toggleable.
	for _, prefix := range []string{"vanilla_", "chemistry_", "experimental_"} {
		if rest, ok := strings.CutPrefix(name, prefix); ok && isDottedVersion(rest) {
			return true
		}
	}
	return false
}

func isDottedVersion(s string) bool {
	if s == "" {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if part == "" {
			return false
		}
		for _, c := range part {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}

type packRoot struct {
	rel, kind, source string
}

func bedrockPackRoots(level string) []packRoot {
	return []packRoot{
		{"behavior_packs", "behavior", "server"},
		{"development_behavior_packs", "behavior", "development"},
		{filepath.ToSlash(filepath.Join("worlds", level, "behavior_packs")), "behavior", "world"},
		{"resource_packs", "resource", "server"},
		{"development_resource_packs", "resource", "development"},
		{filepath.ToSlash(filepath.Join("worlds", level, "resource_packs")), "resource", "world"},
	}
}

// activationEntry preserves unknown fields (for example subpack) on
// entries Bonghos did not create.
type activationEntry struct {
	raw     json.RawMessage
	packID  string
	version []int
}

func readActivation(dir, level, kind string) ([]activationEntry, error) {
	name := filepath.ToSlash(filepath.Join("worlds", level, "world_"+kind+"_packs.json"))
	info, err := os.Lstat(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	data, err := security.ReadRegular(dir, name, 8<<20)
	if err != nil {
		return nil, err
	}
	var entries []json.RawMessage
	if json.Unmarshal(data, &entries) != nil || entries == nil {
		return nil, fmt.Errorf("%s must contain a JSON array; fix it in Files before toggling packs", name)
	}
	out := make([]activationEntry, 0, len(entries))
	for _, raw := range entries {
		var entry struct {
			PackID  string          `json:"pack_id"`
			Version json.RawMessage `json:"version"`
		}
		if json.Unmarshal(raw, &entry) != nil || entry.PackID == "" {
			return nil, fmt.Errorf("%s contains an entry without pack_id; fix it in Files before toggling packs", name)
		}
		parts, _ := parsePackVersion(entry.Version)
		out = append(out, activationEntry{raw: raw, packID: entry.PackID, version: parts})
	}
	return out, nil
}

func writeActivation(dir, level, kind string, entries []activationEntry) error {
	worldDir := filepath.Join(dir, "worlds", level)
	if err := os.MkdirAll(worldDir, 0o750); err != nil {
		return err
	}
	raw := make([]json.RawMessage, 0, len(entries))
	for _, entry := range entries {
		raw = append(raw, entry.raw)
	}
	output, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	name := filepath.ToSlash(filepath.Join("worlds", level, "world_"+kind+"_packs.json"))
	return (&files.Manager{Root: dir, MaxEditBytes: 8 << 20}).WriteText(name, string(output)+"\n")
}

// ReadBedrockPacks scans every pack root and the world's activation
// lists. Malformed manifests surface as pack errors; malformed
// activation files surface as warnings and block toggling.
func ReadBedrockPacks(dir string) BedrockPacksState {
	level := bedrockLevelName(dir)
	state := BedrockPacksState{LevelName: level, Packs: []BedrockPack{}}
	if info, err := os.Stat(filepath.Join(dir, "worlds", level, "level.dat")); err == nil && info.Mode().IsRegular() {
		state.WorldExists = true
	}
	active := map[string]map[string]int{} // kind -> uuid -> order
	for _, kind := range []string{"behavior", "resource"} {
		entries, err := readActivation(dir, level, kind)
		if err != nil {
			state.Warnings = append(state.Warnings, err.Error())
			continue
		}
		active[kind] = map[string]int{}
		for i, entry := range entries {
			active[kind][strings.ToLower(entry.packID)] = i + 1
		}
	}
	known := map[string]bool{}
	packs := []BedrockPack{}
	for _, root := range bedrockPackRoots(level) {
		entries, err := os.ReadDir(filepath.Join(dir, root.rel))
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			rel := filepath.ToSlash(filepath.Join(root.rel, entry.Name()))
			pack := BedrockPack{Kind: root.kind, Path: rel, Source: root.source, Name: entry.Name()}
			if root.source == "server" && isSystemPackFolder(entry.Name()) {
				pack.System = true
			}
			data, err := security.ReadRegular(dir, filepath.ToSlash(filepath.Join(rel, "manifest.json")), 1<<20)
			if err != nil {
				if pack.System {
					state.SystemCount++
					continue
				}
				pack.Error = "manifest.json is missing or unreadable"
				packs = append(packs, pack)
				continue
			}
			var manifest packManifest
			if json.Unmarshal(data, &manifest) != nil || manifest.Header.UUID == "" {
				if pack.System {
					state.SystemCount++
					continue
				}
				pack.Error = "manifest.json is invalid or has no header uuid"
				packs = append(packs, pack)
				continue
			}
			pack.UUID = manifest.Header.UUID
			if len(manifest.Header.MinEngineVersion) == 0 {
				// Current BDS refuses to load such packs ("Missing
				// '/header/min_engine_version'"); warn, do not block,
				// older packs may still load on older servers.
				pack.Warning = "manifest has no min_engine_version; current Bedrock Dedicated Server refuses to load it"
			}
			pack.VersionParts, pack.Version = parsePackVersion(manifest.Header.Version)
			if name := strings.TrimSpace(manifest.Header.Name); name != "" && !strings.Contains(name, ".") {
				pack.Name = name
			} else if name != "" && !pack.System {
				pack.Name = name
			}
			pack.Description = manifest.Header.Description
			if strings.Contains(pack.Description, ".") && !strings.Contains(pack.Description, " ") {
				pack.Description = "" // localisation key, not prose
			}
			for _, dep := range manifest.Dependencies {
				if dep.UUID != "" {
					pack.Dependencies = append(pack.Dependencies, dep.UUID)
				}
			}
			known[strings.ToLower(pack.UUID)] = true
			if pack.System {
				state.SystemCount++
				continue
			}
			if order, ok := active[pack.Kind][strings.ToLower(pack.UUID)]; ok {
				pack.Active = true
				pack.ActiveOrder = order
			}
			packs = append(packs, pack)
		}
	}
	for i := range packs {
		for _, dep := range packs[i].Dependencies {
			if !known[strings.ToLower(dep)] {
				packs[i].MissingDependencies = append(packs[i].MissingDependencies, dep)
			}
		}
	}
	sort.Slice(packs, func(i, j int) bool {
		if packs[i].Kind != packs[j].Kind {
			return packs[i].Kind < packs[j].Kind
		}
		if packs[i].Active != packs[j].Active {
			return packs[i].Active
		}
		if packs[i].ActiveOrder != packs[j].ActiveOrder {
			return packs[i].ActiveOrder < packs[j].ActiveOrder
		}
		return strings.ToLower(packs[i].Name) < strings.ToLower(packs[j].Name)
	})
	state.Packs = packs
	return state
}

func findBedrockPack(dir, path string) (BedrockPack, BedrockPacksState, error) {
	path = filepath.ToSlash(filepath.Clean(strings.TrimSpace(path)))
	state := ReadBedrockPacks(dir)
	for _, pack := range state.Packs {
		if pack.Path == path {
			return pack, state, nil
		}
	}
	// System packs are not in the toggleable list; name them clearly.
	for _, root := range bedrockPackRoots(state.LevelName) {
		if strings.HasPrefix(path, root.rel+"/") && root.source == "server" &&
			isSystemPackFolder(filepath.Base(path)) {
			return BedrockPack{}, state, errors.New("that is a pack shipped with Bedrock Dedicated Server; it cannot be activated or deactivated from the panel")
		}
	}
	return BedrockPack{}, state, errors.New("pack not found; refresh Configuration and try again")
}

// SetBedrockPackActive activates or deactivates one custom pack by
// editing worlds/<level>/world_<kind>_packs.json. It takes effect on
// next start; the caller tells the user a restart is required.
func SetBedrockPackActive(dir, path string, active bool) error {
	pack, state, err := findBedrockPack(dir, path)
	if err != nil {
		return err
	}
	if pack.Error != "" {
		return fmt.Errorf("%s cannot be toggled: %s", pack.Name, pack.Error)
	}
	if active && len(pack.MissingDependencies) > 0 {
		return fmt.Errorf("%s is missing dependencies (%s); install them first, then activate", pack.Name, strings.Join(pack.MissingDependencies, ", "))
	}
	entries, err := readActivation(dir, state.LevelName, pack.Kind)
	if err != nil {
		return err
	}
	updated := make([]activationEntry, 0, len(entries)+1)
	found := false
	for _, entry := range entries {
		if strings.EqualFold(entry.packID, pack.UUID) {
			found = true
			if !active {
				continue
			}
		}
		updated = append(updated, entry)
	}
	if active && !found {
		version := pack.VersionParts
		if len(version) == 0 {
			version = []int{1, 0, 0}
		}
		raw, err := json.Marshal(map[string]any{"pack_id": pack.UUID, "version": version})
		if err != nil {
			return err
		}
		updated = append(updated, activationEntry{raw: raw, packID: pack.UUID, version: version})
	}
	return writeActivation(dir, state.LevelName, pack.Kind, updated)
}

// MoveBedrockPack reorders an active pack in its activation list
// (stack order). Direction is -1 (earlier) or +1 (later).
func MoveBedrockPack(dir, path string, direction int) error {
	if direction != -1 && direction != 1 {
		return errors.New("move direction must be -1 or 1")
	}
	pack, state, err := findBedrockPack(dir, path)
	if err != nil {
		return err
	}
	if !pack.Active {
		return errors.New("only active packs can be reordered")
	}
	entries, err := readActivation(dir, state.LevelName, pack.Kind)
	if err != nil {
		return err
	}
	index := -1
	for i, entry := range entries {
		if strings.EqualFold(entry.packID, pack.UUID) {
			index = i
			break
		}
	}
	target := index + direction
	if index < 0 || target < 0 || target >= len(entries) {
		return errors.New("pack is already at that end of the stack")
	}
	entries[index], entries[target] = entries[target], entries[index]
	return writeActivation(dir, state.LevelName, pack.Kind, entries)
}

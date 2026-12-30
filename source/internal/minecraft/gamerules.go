package minecraft

import (
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// GameRule is one curated rule. Java renamed every rule to snake_case in
// 1.21.11 (keepInventory -> keep_inventory, doDaylightCycle ->
// advance_time); older servers reject the new names and vice versa.
// Bedrock keeps its own lowercase names. Desired values are stored by
// Bonghos separately from the world; nothing here writes to a world.
type GameRule struct {
	ID      string `json:"id"`      // stable Bonghos id (new Java name)
	JavaOld string `json:"-"`       // pre-1.21.11 Java name, "" if none
	Bedrock string `json:"-"`       // Bedrock name, "" if unsupported
	Kind    string `json:"kind"`    // bool | int
	Default string `json:"default"` // Java default, for display only
	Min     int    `json:"min,omitempty"`
	Max     int    `json:"max,omitempty"`
}

var gameRuleCatalog = []GameRule{
	{ID: "pvp", JavaOld: "pvp", Bedrock: "pvp", Kind: "bool", Default: "true"},
	{ID: "keep_inventory", JavaOld: "keepInventory", Bedrock: "keepinventory", Kind: "bool", Default: "false"},
	{ID: "mob_griefing", JavaOld: "mobGriefing", Bedrock: "mobgriefing", Kind: "bool", Default: "true"},
	{ID: "advance_time", JavaOld: "doDaylightCycle", Bedrock: "dodaylightcycle", Kind: "bool", Default: "true"},
	{ID: "advance_weather", JavaOld: "doWeatherCycle", Bedrock: "doweathercycle", Kind: "bool", Default: "true"},
	{ID: "spawn_mobs", JavaOld: "doMobSpawning", Bedrock: "domobspawning", Kind: "bool", Default: "true"},
	{ID: "spawn_monsters", Bedrock: "spawnmonsters", Kind: "bool", Default: "true"},
	{ID: "show_death_messages", JavaOld: "showDeathMessages", Bedrock: "showdeathmessages", Kind: "bool", Default: "true"},
	{ID: "immediate_respawn", JavaOld: "doImmediateRespawn", Bedrock: "doimmediaterespawn", Kind: "bool", Default: "false"},
	{ID: "fall_damage", JavaOld: "fallDamage", Bedrock: "falldamage", Kind: "bool", Default: "true"},
	{ID: "fire_damage", JavaOld: "fireDamage", Bedrock: "firedamage", Kind: "bool", Default: "true"},
	{ID: "drowning_damage", JavaOld: "drowningDamage", Bedrock: "drowningdamage", Kind: "bool", Default: "true"},
	{ID: "natural_health_regeneration", JavaOld: "naturalRegeneration", Bedrock: "naturalregeneration", Kind: "bool", Default: "true"},
	{ID: "random_tick_speed", JavaOld: "randomTickSpeed", Bedrock: "randomtickspeed", Kind: "int", Default: "3", Min: 0, Max: 10000},
	{ID: "players_sleeping_percentage", JavaOld: "playersSleepingPercentage", Bedrock: "playerssleepingpercentage", Kind: "int", Default: "100", Min: 0, Max: 100},
	{ID: "respawn_radius", JavaOld: "spawnRadius", Bedrock: "spawnradius", Kind: "int", Default: "10", Min: 0, Max: 1000},
	{ID: "max_entity_cramming", JavaOld: "maxEntityCramming", Kind: "int", Default: "24", Min: 0, Max: 10000},
}

// GameRules returns the curated catalog.
func GameRules() []GameRule { return append([]GameRule(nil), gameRuleCatalog...) }

func LookupGameRule(id string) (GameRule, bool) {
	for _, rule := range gameRuleCatalog {
		if rule.ID == id {
			return rule, true
		}
	}
	return GameRule{}, false
}

var gameRuleValueRE = regexp.MustCompile(`^-?\d+$`)

// ValidateGameRuleValue checks a desired value against the rule kind.
func ValidateGameRuleValue(rule GameRule, value string) error {
	switch rule.Kind {
	case "bool":
		if value != "true" && value != "false" {
			return fmt.Errorf("%s must be true or false", rule.ID)
		}
	case "int":
		if !gameRuleValueRE.MatchString(value) {
			return fmt.Errorf("%s must be a whole number", rule.ID)
		}
		n, _ := strconv.Atoi(value)
		if n < rule.Min || n > rule.Max {
			return fmt.Errorf("%s must be between %d and %d", rule.ID, rule.Min, rule.Max)
		}
	default:
		return errors.New("unknown gamerule kind")
	}
	return nil
}

// GameRuleName resolves the console name for an edition/version. Java
// before 1.21.11 uses camelCase; 1.21.11+ uses snake_case; unknown
// version returns "" so callers preserve and prompt instead of guessing
// a name the server would reject. pvp only exists as a Java gamerule
// from 1.21.9.
func GameRuleName(rule GameRule, edition Edition, version string) string {
	if edition == EditionBedrock {
		return rule.Bedrock
	}
	parts, ok := parseVersionParts(version)
	if !ok {
		return ""
	}
	if rule.ID == "pvp" && compareParts(pad3(parts), []int{1, 21, 9}) < 0 && parts[0] < 26 {
		return ""
	}
	if parts[0] >= 26 || compareParts(pad3(parts), []int{1, 21, 11}) >= 0 {
		return rule.ID
	}
	return rule.JavaOld
}

func pad3(parts []int) []int {
	for len(parts) < 3 {
		parts = append(parts, 0)
	}
	return parts[:3]
}

func parseVersionParts(version string) ([]int, bool) {
	version = strings.TrimSpace(version)
	if version == "" {
		return nil, false
	}
	var parts []int
	for _, field := range strings.Split(version, ".") {
		n, err := strconv.Atoi(field)
		if err != nil {
			return nil, false
		}
		parts = append(parts, n)
	}
	return parts, len(parts) >= 2
}

// GameRuleCommand builds the fixed console command for an explicit
// apply. Values are validated first; no user text reaches the console
// beyond the catalog name and a bool/int.
func GameRuleCommand(rule GameRule, edition Edition, version, value string) (string, error) {
	if err := ValidateGameRuleValue(rule, value); err != nil {
		return "", err
	}
	name := GameRuleName(rule, edition, version)
	if name == "" {
		return "", fmt.Errorf("the %s gamerule name is unknown for this version; confirm the server version first", rule.ID)
	}
	return "gamerule " + name + " " + value, nil
}

// ActualGameRules reads the world's stored gamerules without modifying
// anything: Data.GameRules in level.dat before 26.1, and
// data/minecraft/game_rules.dat from 26.1. Keys are returned as stored
// (camelCase or snake_case depending on the world). A missing or
// unreadable world yields an empty map: actual is unknown, not default.
func ActualGameRules(serverDir string) map[string]string {
	world := WorldDir(serverDir)
	for _, rel := range []string{
		filepath.Join(world, "data", "minecraft", "game_rules.dat"),
		filepath.Join(world, "level.dat"),
	} {
		if rules := readGameRulesNBT(filepath.Join(serverDir, rel)); len(rules) > 0 {
			return rules
		}
	}
	return map[string]string{}
}

// ActualGameRuleValue maps a catalog rule onto stored keys of either
// naming era.
func ActualGameRuleValue(actual map[string]string, rule GameRule) (string, bool) {
	for _, key := range []string{rule.ID, rule.JavaOld, rule.Bedrock} {
		if key != "" {
			if value, ok := actual[key]; ok {
				return value, true
			}
		}
	}
	return "", false
}

// --- minimal read-only NBT (gzip, big-endian Java) -------------------------

type nbtReader struct {
	data []byte
	pos  int
	err  error
}

func readGameRulesNBT(path string) map[string]string {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	gz, err := gzip.NewReader(io.LimitReader(file, 16<<20))
	if err != nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(gz, 16<<20))
	if err != nil || len(data) == 0 {
		return nil
	}
	r := &nbtReader{data: data}
	root := r.readNamed()
	if r.err != nil {
		return nil
	}
	rules := map[string]string{}
	collectGameRules(root, rules, 0)
	return rules
}

func collectGameRules(node any, out map[string]string, depth int) {
	if depth > 6 {
		return
	}
	compound, ok := node.(map[string]any)
	if !ok {
		return
	}
	for key, value := range compound {
		if key == "GameRules" || key == "game_rules" {
			if rules, ok := value.(map[string]any); ok {
				for name, ruleValue := range rules {
					switch v := ruleValue.(type) {
					case string:
						out[name] = v
					case int32:
						out[name] = strconv.Itoa(int(v))
					case int64:
						out[name] = strconv.FormatInt(v, 10)
					case byte:
						if v != 0 {
							out[name] = "true"
						} else {
							out[name] = "false"
						}
					}
				}
			}
			continue
		}
		collectGameRules(value, out, depth+1)
	}
}

func (r *nbtReader) take(n int) []byte {
	if r.err != nil || n < 0 || r.pos+n > len(r.data) {
		r.err = errors.New("truncated NBT")
		return nil
	}
	b := r.data[r.pos : r.pos+n]
	r.pos += n
	return b
}

func (r *nbtReader) u8() byte {
	b := r.take(1)
	if b == nil {
		return 0
	}
	return b[0]
}

func (r *nbtReader) name() string {
	b := r.take(2)
	if b == nil {
		return ""
	}
	return string(r.take(int(binary.BigEndian.Uint16(b))))
}

func (r *nbtReader) readNamed() any {
	tag := r.u8()
	if tag == 0 {
		return nil
	}
	_ = r.name()
	return r.readPayload(tag)
}

func (r *nbtReader) readPayload(tag byte) any {
	switch tag {
	case 1:
		return r.u8()
	case 2:
		b := r.take(2)
		if b == nil {
			return nil
		}
		return int32(int16(binary.BigEndian.Uint16(b)))
	case 3:
		b := r.take(4)
		if b == nil {
			return nil
		}
		return int32(binary.BigEndian.Uint32(b))
	case 4:
		b := r.take(8)
		if b == nil {
			return nil
		}
		return int64(binary.BigEndian.Uint64(b))
	case 5:
		r.take(4)
	case 6:
		r.take(8)
	case 7:
		b := r.take(4)
		if b != nil {
			r.take(int(int32(binary.BigEndian.Uint32(b))))
		}
	case 8:
		return r.name()
	case 9:
		elem := r.u8()
		b := r.take(4)
		if b == nil {
			return nil
		}
		count := int(int32(binary.BigEndian.Uint32(b)))
		if count < 0 || count > 1<<20 {
			r.err = errors.New("bad NBT list")
			return nil
		}
		for i := 0; i < count; i++ {
			r.readPayload(elem)
		}
	case 10:
		compound := map[string]any{}
		for {
			childTag := r.u8()
			if childTag == 0 || r.err != nil {
				return compound
			}
			key := r.name()
			compound[key] = r.readPayload(childTag)
		}
	case 11:
		b := r.take(4)
		if b != nil {
			r.take(4 * int(int32(binary.BigEndian.Uint32(b))))
		}
	case 12:
		b := r.take(4)
		if b != nil {
			r.take(8 * int(int32(binary.BigEndian.Uint32(b))))
		}
	default:
		r.err = fmt.Errorf("unknown NBT tag %d", tag)
	}
	return nil
}

package game

import (
	"encoding/json"
	"errors"
	"math"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// EditorField is one curated server.properties editor row. The catalog is
// the single source for validation and for the Configuration UI, so the
// frontend no longer duplicates the field list.
type EditorField struct {
	Key              string         `json:"key"`
	Label            string         `json:"label"`
	Kind             string         `json:"kind"` // bool | enum | int | float | text
	Options          []EditorOption `json:"options,omitempty"`
	Min              *float64       `json:"min,omitempty"`
	Max              *float64       `json:"max,omitempty"`
	OwnerOnly        bool           `json:"owner_only,omitempty"`
	LockedAfterWorld bool           `json:"locked_after_world,omitempty"`
	Capability       Capability     `json:"capability"`
}

type EditorOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

var decimalFloat = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`)

func f64(v float64) *float64 { return &v }

func boolField(key string) EditorField {
	return EditorField{Key: key, Label: key, Kind: "bool",
		Options:    []EditorOption{{"true", "True"}, {"false", "False"}},
		Capability: Capability{State: CapabilitySupported}}
}

func enumField(key string, values ...string) EditorField {
	f := EditorField{Key: key, Label: key, Kind: "enum",
		Capability: Capability{State: CapabilitySupported}}
	for _, v := range values {
		f.Options = append(f.Options, EditorOption{v, v})
	}
	return f
}

func intField(key string, min, max float64) EditorField {
	return EditorField{Key: key, Label: key, Kind: "int", Min: f64(min), Max: f64(max),
		Capability: Capability{State: CapabilitySupported}}
}

func floatField(key string, min, max float64) EditorField {
	return EditorField{Key: key, Label: key, Kind: "float", Min: f64(min), Max: f64(max),
		Capability: Capability{State: CapabilitySupported}}
}

func textField(key string) EditorField {
	return EditorField{Key: key, Label: key, Kind: "text",
		Capability: Capability{State: CapabilitySupported}}
}

// versionGated marks a field that only exists from a Minecraft version.
// A key already present in the shipped file is evidence of support even
// when the version is unknown; an unknown version without the key
// preserves instead of guessing.
func versionGated(f EditorField, version, floor string, props map[string]string, note string) EditorField {
	if _, present := props[f.Key]; present {
		f.Capability = Capability{State: CapabilitySupported, Note: "Present in server.properties."}
		return f
	}
	if _, ok := parseMinecraftVersion(version); !ok {
		f.Capability = Capability{State: CapabilityUnknown,
			Note: "Minecraft version unknown; the existing value is preserved. " + note}
		return f
	}
	if VersionAtLeast(version, floor) {
		f.Capability = Capability{State: CapabilitySupported}
	} else {
		f.Capability = Capability{State: CapabilityUnsupported, Note: note}
	}
	return f
}

// levelTypeField: spelling changed in 1.19 (minecraft:flat) from the
// legacy enum (FLAT). Unknown version without the key stays unknown.
func levelTypeField(version string, props map[string]string) EditorField {
	modern := []string{"minecraft:normal", "minecraft:flat", "minecraft:large_biomes",
		"minecraft:amplified", "minecraft:single_biome_surface"}
	legacy := []string{"DEFAULT", "FLAT", "LARGEBIOMES", "AMPLIFIED"}
	f := EditorField{Key: "level-type", Label: "level-type", Kind: "enum", LockedAfterWorld: true}
	if _, ok := parseMinecraftVersion(version); ok {
		if VersionAtLeast(version, "1.19") {
			f = enumField("level-type", modern...)
		} else {
			f = enumField("level-type", legacy...)
		}
		f.LockedAfterWorld = true
		return f
	}
	if current, present := props["level-type"]; present {
		// The shipped spelling proves the era; offer that family only.
		if strings.Contains(current, ":") {
			f = enumField("level-type", modern...)
		} else {
			f = enumField("level-type", legacy...)
		}
		f.LockedAfterWorld = true
		f.Capability.Note = "Present in server.properties."
		return f
	}
	f.Options = []EditorOption{}
	for _, v := range modern {
		f.Options = append(f.Options, EditorOption{v, v})
	}
	f.Capability = Capability{State: CapabilityUnknown,
		Note: "Minecraft version unknown; the existing level type is preserved. Confirm the version to edit it."}
	return f
}

func javaEditorFields(version string, props map[string]string) []EditorField {
	locked := func(f EditorField) EditorField { f.LockedAfterWorld = true; return f }
	owner := func(f EditorField) EditorField { f.OwnerOnly = true; return f }
	pvp := boolField("pvp")
	pvp.Capability = MinecraftCapabilities(VanillaJava, version, props).PvPProperty
	fields := []EditorField{
		textField("motd"),
		locked(owner(textField("level-name"))),
		locked(textField("level-seed")),
		levelTypeField(version, props),
		locked(textField("generator-settings")),
		locked(boolField("hardcore")),
		locked(boolField("generate-structures")),
		enumField("gamemode", "survival", "creative", "adventure", "spectator"),
		boolField("force-gamemode"),
		enumField("difficulty", "peaceful", "easy", "normal", "hard"),
		pvp,
		boolField("white-list"),
		boolField("enforce-whitelist"),
		owner(boolField("online-mode")),
		intField("server-port", 1, 65535),
		intField("max-players", 0, 10000),
		intField("view-distance", 3, 32),
		intField("simulation-distance", 3, 32),
		intField("spawn-protection", 0, 1000000),
		intField("max-world-size", 1, 29999984),
		intField("entity-broadcast-range-percentage", 10, 1000),
		intField("player-idle-timeout", 0, 2147483647),
		intField("network-compression-threshold", -1, 65535),
		intField("rate-limit", 0, 2147483647),
		owner(intField("op-permission-level", 1, 4)),
		owner(intField("function-permission-level", 1, 4)),
		boolField("allow-flight"),
		boolField("allow-nether"),
		boolField("spawn-animals"),
		boolField("spawn-monsters"),
		boolField("spawn-npcs"),
		boolField("enable-command-block"),
		boolField("broadcast-console-to-ops"),
		boolField("broadcast-rcon-to-ops"),
		boolField("log-ips"),
		boolField("hide-online-players"),
		boolField("prevent-proxy-connections"),
		boolField("sync-chunk-writes"),
		boolField("use-native-transport"),
		intField("max-tick-time", -1, 2147483647),
		versionGated(boolField("accepts-transfers"), version, "1.20.5", props,
			"accepts-transfers exists from Minecraft 1.20.5."),
		versionGated(enumField("region-file-compression", "deflate", "lz4", "none"),
			version, "1.20.5", props, "region-file-compression exists from Minecraft 1.20.5."),
	}
	return fields
}

func bedrockEditorFields(version string, props map[string]string) []EditorField {
	locked := func(f EditorField) EditorField { f.LockedAfterWorld = true; return f }
	owner := func(f EditorField) EditorField { f.OwnerOnly = true; return f }
	transport := enumField("transport", "", "nethernet", "raknet")
	transport.Options[0].Label = "Unknown (not set — preserved as-is)"
	transport.OwnerOnly = true
	transport.Capability = MinecraftCapabilities(Bedrock, version, props).Transport
	fields := []EditorField{
		textField("server-name"),
		locked(owner(textField("level-name"))),
		locked(textField("level-seed")),
		enumField("gamemode", "survival", "creative", "adventure"),
		boolField("force-gamemode"),
		enumField("difficulty", "peaceful", "easy", "normal", "hard"),
		boolField("allow-cheats"),
		intField("max-players", 1, 10000),
		boolField("allow-list"),
		owner(boolField("online-mode")),
		owner(enumField("default-player-permission-level", "visitor", "member", "operator")),
		intField("server-port", 1, 65535),
		intField("server-portv6", 1, 65535),
		owner(boolField("enable-lan-visibility")),
		transport,
		owner(textField("server-udp-ports")),
		owner(textField("server-public-ip")),
		intField("view-distance", 5, 96),
		intField("tick-distance", 4, 12),
		intField("player-idle-timeout", 0, 2147483647),
		intField("max-threads", 0, 1024),
		boolField("texturepack-required"),
		intField("compression-threshold", 0, 65535),
		enumField("compression-algorithm", "zlib", "snappy"),
		enumField("server-authoritative-movement", "server-auth", "client-auth", "server-auth-with-rewind"),
		intField("player-movement-score-threshold", 0, 1000000),
		floatField("player-movement-distance-threshold", 0, 1000),
		intField("player-movement-duration-threshold", 0, 1000000),
		boolField("correct-player-movement"),
		boolField("server-authoritative-block-breaking"),
		enumField("chat-restriction", "none", "disabled", "dropped"),
		boolField("disable-player-interaction"),
		boolField("client-side-chunk-generation-enabled"),
		boolField("block-network-ids-are-hashes"),
		boolField("disable-persona"),
		boolField("disable-custom-skins"),
		floatField("server-build-radius-ratio", 0, 1),
		boolField("emit-server-telemetry"),
	}
	return fields
}

// EditorFields returns the curated editor catalog for one server.
// version may be "" (unknown); props is the current server.properties.
func EditorFields(id, version string, props map[string]string) []EditorField {
	p, err := Lookup(id)
	if err != nil {
		return nil
	}
	if props == nil {
		props = map[string]string{}
	}
	switch {
	case p.MinecraftJava:
		return javaEditorFields(version, props)
	case id == Bedrock:
		return bedrockEditorFields(version, props)
	}
	return nil
}

// LockedEditorKeys are creation settings fixed once the world exists
// (Terraria pattern): the editor disables them and the API refuses
// changes while a world is present.
func LockedEditorKeys(id string) []string {
	var keys []string
	for _, f := range EditorFields(id, "1.21.8", map[string]string{}) {
		if f.LockedAfterWorld {
			keys = append(keys, f.Key)
		}
	}
	return keys
}

// WorldExists reports whether the resolved world already exists on disk:
// Java <level-name>/level.dat, Bedrock worlds/<level-name>/level.dat.
func WorldExists(dir, id string, props map[string]string) bool {
	level := strings.TrimSpace(props["level-name"])
	if level == "" {
		if id == Bedrock {
			level = "Bedrock level"
		} else {
			level = "world"
		}
	}
	if level == "." || strings.Contains(level, "..") || filepath.IsAbs(level) ||
		strings.ContainsAny(level, "/\\") {
		return false
	}
	path := filepath.Join(dir, level, "level.dat")
	if id == Bedrock {
		path = filepath.Join(dir, "worlds", level, "level.dat")
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// ValidateEditorProperty covers the structured Minecraft editor. Creation and
// restore have their own policies and share the line-safe file writer.
func ValidateEditorProperty(id, key, value string, owner bool) error {
	return ValidateEditorPropertyForVersion(id, key, value, owner, "", nil)
}

// ValidateEditorPropertyForVersion additionally gates version-dependent
// keys through the capability seam: a dead key (pvp on Java >= 1.21.9)
// is rejected with the gamerule guidance, and an unknown version
// preserves the existing value instead of guessing.
func ValidateEditorPropertyForVersion(id, key, value string, owner bool, version string, props map[string]string) error {
	p, err := Lookup(id)
	if err != nil || (!p.MinecraftJava && id != Bedrock) {
		return errors.New("this game has no server.properties editor")
	}
	invalid := errors.New("unsupported setting or invalid value for this game")
	var field *EditorField
	fields := EditorFields(id, version, props)
	for i := range fields {
		if fields[i].Key == key {
			field = &fields[i]
			break
		}
	}
	if field == nil {
		return invalid
	}
	if field.OwnerOnly && !owner {
		return invalid
	}
	if field.Capability.State != CapabilitySupported {
		// Transport is the one unknown-state field the owner may set
		// explicitly; setting it is how it stops being unknown.
		if !(id == Bedrock && key == "transport" && owner) {
			if field.Capability.Note != "" {
				return errors.New(field.Capability.Note)
			}
			return invalid
		}
	}
	// Special shapes the generic kinds cannot express.
	switch key {
	case "level-name":
		if filepath.IsLocal(value) && value != "." && value == strings.TrimSpace(value) &&
			!strings.ContainsAny(value, "/\\:") && len(value) <= 128 && value != "" {
			return nil
		}
		return invalid
	case "level-seed":
		if len(value) <= 256 && !strings.ContainsAny(value, "\r\n\x00") {
			return nil
		}
		return invalid
	case "generator-settings":
		if value == "" {
			return nil
		}
		if len(value) > 8192 {
			return invalid
		}
		var obj map[string]any
		if json.Unmarshal([]byte(value), &obj) != nil || obj == nil {
			return errors.New("generator-settings must be a JSON object (for example a flat-world layers object)")
		}
		return nil
	case "motd":
		if utf8.RuneCountInString(value) <= 512 {
			return nil
		}
		return invalid
	case "server-name":
		if utf8.RuneCountInString(value) <= 256 {
			return nil
		}
		return invalid
	case "server-public-ip":
		if value == "" || net.ParseIP(value) != nil {
			return nil
		}
		return invalid
	case "server-udp-ports":
		_, _, err := netherNetPorts(value)
		if value == "" || err == nil {
			return nil
		}
		return invalid
	case "transport":
		if value == "" || strings.EqualFold(value, "raknet") || strings.EqualFold(value, "nethernet") {
			return nil
		}
		return invalid
	}
	switch field.Kind {
	case "bool", "enum":
		for _, option := range field.Options {
			if option.Value == value {
				return nil
			}
		}
		return invalid
	case "int":
		n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil || value != strings.TrimSpace(value) {
			return invalid
		}
		if field.Min != nil && float64(n) < *field.Min {
			return invalid
		}
		if field.Max != nil && float64(n) > *field.Max {
			return invalid
		}
		return nil
	case "float":
		// Decimal syntax only: ParseFloat also accepts hex floats
		// and underscores, which the game will not parse.
		if !decimalFloat.MatchString(value) {
			return invalid
		}
		n, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		// ParseFloat accepts NaN/Inf; NaN comparisons are all false,
		// so the range check below would wave it through into the file.
		if err != nil || value != strings.TrimSpace(value) ||
			math.IsNaN(n) || math.IsInf(n, 0) {
			return invalid
		}
		if field.Min != nil && n < *field.Min {
			return invalid
		}
		if field.Max != nil && n > *field.Max {
			return invalid
		}
		return nil
	case "text":
		if len(value) <= 1024 && !strings.ContainsAny(value, "\r\n\x00") {
			return nil
		}
		return invalid
	}
	return invalid
}

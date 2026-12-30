package game

import (
	"errors"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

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
	number := func(low, high int) bool {
		if value == "" || strings.Trim(value, "0123456789") != "" {
			return false
		}
		n, e := strconv.Atoi(value)
		return e == nil && n >= low && n <= high
	}
	boolean := value == "true" || value == "false"
	bed := id == Bedrock
	ok := false
	switch key {
	case "difficulty":
		ok = value == "peaceful" || value == "easy" || value == "normal" || value == "hard"
	case "gamemode":
		ok = value == "survival" || value == "creative" || value == "adventure" || (!bed && value == "spectator")
	case "online-mode":
		ok = owner && boolean
	case "server-port":
		ok = number(1, 65535)
	case "max-players":
		ok = number(1, 10000) || (!bed && value == "0")
	case "view-distance":
		// Java accepts 3-32; outside that the server silently resets to
		// 10, so the editor rejects instead of writing a dead value.
		ok = (!bed && number(3, 32)) || (bed && number(5, 96))
	case "simulation-distance":
		ok = !bed && number(3, 32)
	case "white-list":
		ok = !bed && boolean
	case "pvp":
		if bed || !boolean {
			ok = false
			break
		}
		capability := MinecraftCapabilities(id, version, props).PvPProperty
		if capability.State != CapabilitySupported {
			return errors.New(capability.Note)
		}
		ok = true
	case "motd":
		ok = !bed && utf8.RuneCountInString(value) <= 512
	case "server-name":
		ok = bed && utf8.RuneCountInString(value) <= 256
	case "level-name":
		ok = bed && owner && filepath.IsLocal(value) && value != "." && value == strings.TrimSpace(value) && !strings.ContainsAny(value, "/\\:") && len(value) <= 128
	case "level-seed":
		ok = bed && len(value) <= 256
	case "allow-cheats", "allow-list", "force-gamemode", "texturepack-required":
		ok = bed && boolean
	case "enable-lan-visibility":
		ok = bed && owner && boolean
	case "default-player-permission-level":
		ok = bed && owner && (value == "visitor" || value == "member" || value == "operator")
	case "server-portv6":
		ok = bed && number(1, 65535)
	case "transport":
		ok = bed && owner && (strings.EqualFold(value, "raknet") || strings.EqualFold(value, "nethernet"))
	case "server-public-ip":
		ok = bed && owner && (value == "" || net.ParseIP(value) != nil)
	case "server-udp-ports":
		_, _, err := netherNetPorts(value)
		ok = bed && owner && (value == "" || err == nil)
	case "tick-distance":
		ok = bed && number(4, 12)
	case "player-idle-timeout":
		ok = bed && number(0, 2147483647)
	case "max-threads":
		ok = bed && number(0, 1024)
	}
	if !ok {
		return invalid
	}
	return nil
}

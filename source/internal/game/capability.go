package game

import (
	"strconv"
	"strings"
)

// CapabilityState is the tri-state answer for a version-dependent
// behaviour. Unknown is a first-class answer: when the version or the
// shipped configuration cannot prove support, Bonghos preserves the
// existing config and prompts instead of silently guessing.
type CapabilityState string

const (
	CapabilitySupported   CapabilityState = "supported"
	CapabilityUnsupported CapabilityState = "unsupported"
	CapabilityUnknown     CapabilityState = "unknown"
)

// Capability pairs a state with the human-readable evidence or guidance
// the UI shows next to the field.
type Capability struct {
	State CapabilityState `json:"state"`
	Note  string          `json:"note,omitempty"`
}

// Capability table (maintained per Minecraft drop — Phase 5 checklist:
// when a new Java/Bedrock release lands, re-check every row against the
// official changelog/wiki, update this table, the editor catalog, the
// Docs capability table and the tests in the same change):
//
//	Behaviour                 Supported            Unsupported          Unknown version
//	pvp property (Java)       < 1.21.9             >= 1.21.9 (gamerule) preserve + prompt
//	white-list (Java)         all known            —                    preserve
//	allow-list (Bedrock)      all known            —                    preserve
//	transport (Bedrock)       key present in file  Java servers         absent = unknown,
//	                                                                      never assumed RakNet
//	level-type spelling       minecraft:* >= 1.19  legacy FLAT < 1.19   preserve
//	accepts-transfers         >= 1.20.5            < 1.20.5 hidden      preserve if present
//	region-file-compression   >= 1.20.5            < 1.20.5 hidden      preserve if present
//	Automatic Java            known MC version     —                    manual prompt, no guess
//
// Capabilities is the thin seam consumed by the configuration editor.
// It grows one consumer at a time; it is not a registry of every
// version-dependent behaviour.
type Capabilities struct {
	// PvPProperty: the pvp server.properties key. Removed as a property
	// in Java 1.21.9, where PvP became the pvp gamerule.
	PvPProperty Capability `json:"pvp_property"`
	// Whitelist: white-list/enforce-whitelist (Java) or allow-list
	// (Bedrock).
	Whitelist Capability `json:"whitelist"`
	// Transport: Bedrock transport selection. An absent transport key
	// is unknown, never assumed to be RakNet.
	Transport Capability `json:"transport"`
}

// parseMinecraftVersion parses "1.21.8", "26.1" or "1.26.71.1" into
// numeric components. ok is false for empty or non-numeric versions
// (snapshots, custom builds), which must stay unknown.
func parseMinecraftVersion(version string) ([]int, bool) {
	version = strings.TrimSpace(version)
	if version == "" {
		return nil, false
	}
	parts := strings.Split(version, ".")
	if len(parts) < 2 || len(parts) > 4 {
		return nil, false
	}
	out := make([]int, len(parts))
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil, false
		}
		out[i] = n
	}
	return out, true
}

// VersionAtLeast reports whether version >= floor, comparing numeric
// components. Both must parse; unparseable versions are never at least.
func VersionAtLeast(version, floor string) bool {
	v, ok := parseMinecraftVersion(version)
	if !ok {
		return false
	}
	f, _ := parseMinecraftVersion(floor)
	for i := range f {
		got := 0
		if i < len(v) {
			got = v[i]
		}
		if got != f[i] {
			return got > f[i]
		}
	}
	return true
}

// MinecraftCapabilities resolves the editor capabilities for one server.
// version is the detected/confirmed Minecraft version ("" when unknown);
// props is the current server.properties content.
func MinecraftCapabilities(id, version string, props map[string]string) Capabilities {
	profile, err := Lookup(id)
	known := false
	if _, ok := parseMinecraftVersion(version); ok {
		known = true
	}
	caps := Capabilities{
		PvPProperty: Capability{State: CapabilityUnknown, Note: "Minecraft version unknown; the existing value is preserved. Confirm the version to edit PvP."},
		Whitelist:   Capability{State: CapabilityUnknown, Note: "Minecraft version unknown; the existing whitelist setting is preserved."},
		Transport:   Capability{State: CapabilityUnsupported, Note: "Transport selection applies to Bedrock servers."},
	}
	if err != nil || (!profile.MinecraftJava && id != Bedrock) {
		return caps
	}
	if profile.MinecraftJava {
		if known {
			caps.Whitelist = Capability{State: CapabilitySupported}
			if VersionAtLeast(version, "1.21.9") {
				caps.PvPProperty = Capability{State: CapabilityUnsupported,
					Note: "Since Minecraft 1.21.9 PvP is the pvp gamerule, not a server.properties key. Use the console: gamerule pvp true/false."}
			} else {
				caps.PvPProperty = Capability{State: CapabilitySupported}
			}
		}
		return caps
	}
	// Bedrock.
	caps.PvPProperty = Capability{State: CapabilityUnsupported, Note: "Bedrock has no pvp server.properties key."}
	if known {
		caps.Whitelist = Capability{State: CapabilitySupported}
	}
	if transport := strings.ToLower(strings.TrimSpace(props["transport"])); transport == "nethernet" || transport == "raknet" {
		caps.Transport = Capability{State: CapabilitySupported, Note: "Transport is set explicitly in server.properties."}
	} else if transport != "" {
		caps.Transport = Capability{State: CapabilityUnknown,
			Note: "Transport value in server.properties is not recognised; Bonghos preserves it as-is and does not assume RakNet. Set transport to nethernet or raknet."}
	} else {
		caps.Transport = Capability{State: CapabilityUnknown,
			Note: "No transport key in server.properties; the server default applies and Bonghos preserves it as-is. Set transport explicitly to change it."}
	}
	return caps
}

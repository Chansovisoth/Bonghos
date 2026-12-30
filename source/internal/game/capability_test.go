package game

import "testing"

func TestMinecraftCapabilities(t *testing.T) {
	cases := []struct {
		id, version string
		props       map[string]string
		pvp         CapabilityState
		whitelist   CapabilityState
		transport   CapabilityState
	}{
		{VanillaJava, "1.21.8", nil, CapabilitySupported, CapabilitySupported, CapabilityUnsupported},
		{VanillaJava, "1.21.9", nil, CapabilityUnsupported, CapabilitySupported, CapabilityUnsupported},
		{VanillaJava, "26.1", nil, CapabilityUnsupported, CapabilitySupported, CapabilityUnsupported},
		{ModdedJava, "", nil, CapabilityUnknown, CapabilityUnknown, CapabilityUnsupported},
		{ModdedJava, "snapshot", nil, CapabilityUnknown, CapabilityUnknown, CapabilityUnsupported},
		{Bedrock, "1.26.71.1", map[string]string{}, CapabilityUnsupported, CapabilitySupported, CapabilityUnknown},
		{Bedrock, "1.26.71.1", map[string]string{"transport": "nethernet"}, CapabilityUnsupported, CapabilitySupported, CapabilitySupported},
		{Bedrock, "", nil, CapabilityUnsupported, CapabilityUnknown, CapabilityUnknown},
	}
	for _, c := range cases {
		caps := MinecraftCapabilities(c.id, c.version, c.props)
		if caps.PvPProperty.State != c.pvp || caps.Whitelist.State != c.whitelist ||
			caps.Transport.State != c.transport {
			t.Errorf("%s %q: got %+v", c.id, c.version, caps)
		}
	}
	// Dead-key and unknown-version pvp edits are rejected; supported works.
	if err := ValidateEditorPropertyForVersion(VanillaJava, "pvp", "false", true, "1.21.9", nil); err == nil {
		t.Error("pvp edit on 1.21.9 should be rejected as a gamerule")
	}
	if err := ValidateEditorPropertyForVersion(VanillaJava, "pvp", "false", true, "", nil); err == nil {
		t.Error("pvp edit with unknown version should preserve, not guess")
	}
	if err := ValidateEditorPropertyForVersion(VanillaJava, "pvp", "false", true, "1.21.8", nil); err != nil {
		t.Errorf("pvp edit on 1.21.8: %v", err)
	}
	// View/simulation clamp to the range Java actually accepts.
	for _, key := range []string{"view-distance", "simulation-distance"} {
		for _, bad := range []string{"0", "2", "33"} {
			if err := ValidateEditorProperty(VanillaJava, key, bad, true); err == nil {
				t.Errorf("%s=%s should be rejected", key, bad)
			}
		}
		if err := ValidateEditorProperty(VanillaJava, key, "10", true); err != nil {
			t.Errorf("%s=10: %v", key, err)
		}
	}
}

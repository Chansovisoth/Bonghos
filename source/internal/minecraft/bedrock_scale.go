package minecraft

import "errors"

// BedrockScalePreset is a named bundle of the BDS performance levers
// that actually move cost: view-distance dominates (chunks per
// player), tick-distance bounds simulation, max-players caps the
// multiplier, compression trades CPU against bandwidth. max-threads
// is deliberately untouched: its 0=automatic semantics are
// version-dependent and it does not parallelise world simulation.
type BedrockScalePreset struct {
	ID          string            `json:"id"`
	Label       string            `json:"label"`
	Description string            `json:"description"`
	Properties  map[string]string `json:"properties"`
}

// BedrockScalePresets returns the presets in UI order. BDS ships
// view-distance=32 (4225 chunks per player); every preset is below
// that because no small host needs it.
func BedrockScalePresets() []BedrockScalePreset {
	return []BedrockScalePreset{
		{
			ID: "small", Label: "Small group",
			Description: "Up to 10 players on a modest host. Shortest view distance, cheapest compression.",
			Properties: map[string]string{
				"view-distance": "10", "tick-distance": "4", "max-players": "10",
				"compression-threshold": "256", "compression-algorithm": "snappy",
			},
		},
		{
			ID: "friends", Label: "Friends",
			Description: "Up to 20 players. Balanced view distance for a typical home server.",
			Properties: map[string]string{
				"view-distance": "12", "tick-distance": "4", "max-players": "20",
				"compression-threshold": "128", "compression-algorithm": "zlib",
			},
		},
		{
			ID: "large", Label: "Large group",
			Description: "Up to 50 players on a strong host. Wider view and simulation radius; watch CPU.",
			Properties: map[string]string{
				"view-distance": "16", "tick-distance": "6", "max-players": "50",
				"compression-threshold": "1", "compression-algorithm": "zlib",
			},
		},
	}
}

// CurrentBedrockScalePreset reports the preset whose values all match
// server.properties, or "" for a custom mix.
func CurrentBedrockScalePreset(dir string) string {
	props, err := ReadPropertiesEdition(dir, EditionBedrock)
	if err != nil {
		return ""
	}
	for _, preset := range BedrockScalePresets() {
		match := true
		for key, value := range preset.Properties {
			if props[key] != value {
				match = false
				break
			}
		}
		if match {
			return preset.ID
		}
	}
	return ""
}

// ApplyBedrockScalePreset writes the preset in one atomic properties
// update, preserving every unrelated key. Takes effect on restart.
func ApplyBedrockScalePreset(dir, id string) (BedrockScalePreset, error) {
	for _, preset := range BedrockScalePresets() {
		if preset.ID == id {
			if err := WritePropertiesEdition(dir, EditionBedrock, preset.Properties); err != nil {
				return BedrockScalePreset{}, err
			}
			return preset, nil
		}
	}
	return BedrockScalePreset{}, errors.New("unknown scale preset")
}

package game

import "strings"

// BedrockNetwork is the deployment- and version-aware endpoint policy
// for one Bedrock server. Every field is always reported, with an
// explicit unknown state when server.properties does not set it:
// absent transport is never assumed to be RakNet, absent
// server-udp-ports is never pinned unconditionally, and a managed
// Playit state is labelled by transport instead of faking an endpoint:
// the managed Bedrock (UDP) preset carries RakNet, while NetherNet
// needs playit's experimental NetherNet tunnel plus WaterdogPE.
type BedrockNetwork struct {
	Transport       string          `json:"transport"`
	TransportState  CapabilityState `json:"transport_state"`
	UDP             string          `json:"server_udp_ports"`
	UDPState        CapabilityState `json:"udp_state"`
	PublicIP        string          `json:"server_public_ip"`
	PublicIPState   CapabilityState `json:"public_ip_state"`
	Deployment      string          `json:"deployment"`
	PlayitSupported bool            `json:"playit_supported"`
	PlayitNote      string          `json:"playit_note"`
	Notes           []string        `json:"notes,omitempty"`
}

const (
	bedrockPlayitRakNet    = "Playit Bedrock (UDP) tunnels are managed in Settings. Players join the tunnel address and port."
	bedrockPlayitNetherNet = "Playit supports Bedrock NetherNet with its experimental NetherNet tunnel plus WaterdogPE in front of BDS. Bonghos does not manage WaterdogPE yet. The managed Bedrock (UDP) preset needs transport=raknet."
	bedrockPlayitUnknown   = "Playit supports Bedrock tunnels. The managed Bedrock (UDP) preset needs transport=raknet. NetherNet needs Playit's experimental NetherNet tunnel plus WaterdogPE, which Bonghos does not manage yet."
)

// BedrockNetworkPolicy resolves the endpoint fields from the current
// properties without rewriting any of them.
func BedrockNetworkPolicy(version string, props map[string]string) BedrockNetwork {
	network := BedrockNetwork{
		Transport:       strings.ToLower(strings.TrimSpace(props["transport"])),
		UDP:             strings.TrimSpace(props["server-udp-ports"]),
		PublicIP:        strings.TrimSpace(props["server-public-ip"]),
		Deployment:      "unknown",
		PlayitSupported: strings.EqualFold(strings.TrimSpace(props["transport"]), "raknet"),
		PlayitNote:      bedrockPlayitNote(props["transport"]),
	}
	if network.Transport == "nethernet" || network.Transport == "raknet" {
		network.TransportState = CapabilitySupported
	} else if network.Transport != "" {
		network.TransportState = CapabilityUnknown
		network.Notes = append(network.Notes,
			"transport value is not recognised: Bonghos preserves it as-is and does not assume RakNet. Set transport explicitly (nethernet or raknet).")
	} else {
		network.TransportState = CapabilityUnknown
		network.Notes = append(network.Notes,
			"transport is not set: the server default for its version applies and Bonghos preserves it as-is. Set transport explicitly (nethernet or raknet) to change it.")
	}
	if network.UDP != "" {
		network.UDPState = CapabilitySupported
	} else {
		network.UDPState = CapabilityUnknown
		network.Notes = append(network.Notes,
			"server-udp-ports is not set: unset semantics depend on the Bedrock version (same as server-port on newer builds, ephemeral on older ones), so Bonghos does not pin it unconditionally. Set it only for a fixed port mapping.")
	}
	if network.PublicIP != "" {
		network.PublicIPState = CapabilitySupported
		network.Deployment = "advertised"
	} else {
		network.PublicIPState = CapabilityUnknown
		network.Notes = append(network.Notes,
			"server-public-ip is not set: set it to the advertised address when the server sits behind NAT or port forwarding.")
	}
	if network.Deployment == "unknown" {
		switch {
		case network.Transport == "raknet":
			network.Deployment = "raknet"
		case strings.EqualFold(props["enable-lan-visibility"], "true"):
			network.Deployment = "lan"
		case network.Transport == "nethernet":
			network.Deployment = "direct"
		}
	}
	if _, known := parseMinecraftVersion(version); !known {
		network.Notes = append(network.Notes,
			"Minecraft version unknown: transport and UDP defaults are preserved until the version is confirmed.")
	}
	return network
}

func bedrockPlayitNote(transport string) string {
	switch strings.ToLower(strings.TrimSpace(transport)) {
	case "raknet":
		return bedrockPlayitRakNet
	case "nethernet":
		return bedrockPlayitNetherNet
	default:
		return bedrockPlayitUnknown
	}
}

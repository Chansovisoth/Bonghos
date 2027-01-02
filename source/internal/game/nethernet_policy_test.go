package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBedrockNetworkPolicyStates(t *testing.T) {
	// Imported/unknown: absent transport is unknown, never RakNet, and
	// nothing is pinned or rewritten.
	policy := BedrockNetworkPolicy("", map[string]string{"server-port": "19132"})
	if policy.TransportState != CapabilityUnknown || policy.UDPState != CapabilityUnknown ||
		policy.PublicIPState != CapabilityUnknown || policy.PlayitSupported {
		t.Fatalf("unknown policy: %+v", policy)
	}
	if !strings.Contains(policy.PlayitNote, "Playit supports Bedrock") {
		t.Fatalf("playit support must not be labelled unsupported: %+v", policy)
	}
	// Direct public with advertised address.
	policy = BedrockNetworkPolicy("1.26.71.1", map[string]string{
		"transport": "nethernet", "server-port": "19132",
		"server-udp-ports": "19132", "server-public-ip": "203.0.113.7",
	})
	if policy.Transport != "nethernet" || policy.UDP != "19132" || policy.PublicIP != "203.0.113.7" ||
		policy.TransportState != CapabilitySupported || policy.Deployment != "advertised" {
		t.Fatalf("advertised policy: %+v", policy)
	}
	// LAN only.
	policy = BedrockNetworkPolicy("1.26.71.1", map[string]string{
		"transport": "nethernet", "enable-lan-visibility": "true",
	})
	if policy.Deployment != "lan" || policy.UDPState != CapabilityUnknown {
		t.Fatalf("lan policy: %+v", policy)
	}
	// Explicit RakNet is preserved as RakNet.
	policy = BedrockNetworkPolicy("1.26.71.1", map[string]string{"transport": "raknet"})
	if policy.Transport != "raknet" || policy.Deployment != "raknet" || !policy.PlayitSupported {
		t.Fatalf("raknet policy: %+v", policy)
	}
	// NetherNet is supported by Playit via WaterdogPE, not by the
	// managed UDP preset, and the note must say so.
	policy = BedrockNetworkPolicy("1.26.71.1", map[string]string{"transport": "nethernet"})
	if policy.PlayitSupported || !strings.Contains(policy.PlayitNote, "WaterdogPE") {
		t.Fatalf("nethernet playit policy: %+v", policy)
	}
}

func TestBedrockUnknownTransportEndpoints(t *testing.T) {
	dir := t.TempDir()
	p, _ := Lookup(Bedrock)
	// Absent transport: reserve both possible listeners on the game
	// port (TCP signaling + UDP gameplay) plus LAN discovery, instead
	// of assuming RakNet UDP/UDPv6 only.
	if err := os.WriteFile(filepath.Join(dir, "server.properties"),
		[]byte("server-port=20000\nserver-portv6=20001\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ports, err := p.Endpoints(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"tcp/20000": true, "udp/20000": true, "udp/7551": true}
	for _, port := range ports {
		delete(want, port.Protocol+"/"+itoa(port.Port))
	}
	if len(want) != 0 {
		t.Fatalf("unknown transport endpoints %+v, missing %v", ports, want)
	}
	// Explicit RakNet keeps the old UDP + UDPv6 + LAN shape.
	if err := os.WriteFile(filepath.Join(dir, "server.properties"),
		[]byte("transport=raknet\nserver-port=20000\nserver-portv6=20001\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ports, err = p.Endpoints(dir)
	if err != nil || len(ports) != 4 || ports[0].Protocol != "udp" {
		t.Fatalf("raknet endpoints: %+v %v", ports, err)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	out := ""
	for n > 0 {
		out = string(rune('0'+n%10)) + out
		n /= 10
	}
	return out
}

func TestBedrockPublicIPEditorValidation(t *testing.T) {
	if err := ValidateEditorProperty(Bedrock, "server-public-ip", "203.0.113.7", true); err != nil {
		t.Errorf("public ip: %v", err)
	}
	if err := ValidateEditorProperty(Bedrock, "server-public-ip", "", true); err != nil {
		t.Errorf("empty public ip (unknown): %v", err)
	}
	if err := ValidateEditorProperty(Bedrock, "server-public-ip", "example.com", true); err == nil {
		t.Error("hostname accepted as public ip")
	}
	if err := ValidateEditorProperty(Bedrock, "server-public-ip", "203.0.113.7", false); err == nil {
		t.Error("non-owner accepted")
	}
}

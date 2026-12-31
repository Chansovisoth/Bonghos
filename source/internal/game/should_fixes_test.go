package game

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEditorRejectsNonFiniteFloat(t *testing.T) {
	for _, value := range []string{"NaN", "+Inf", "-Inf", "Inf"} {
		if err := ValidateEditorProperty(Bedrock, "player-movement-distance-threshold", value, true); err == nil {
			t.Errorf("accepted %s", value)
		}
	}
}

func TestUnknownTransportValueIsNotRakNet(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.properties"),
		[]byte("transport=carrier-pigeon\nserver-port=20000\nserver-portv6=20001\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	p, _ := Lookup(Bedrock)
	if _, err := p.Endpoints(dir); err == nil {
		t.Fatal("unknown transport value silently treated as RakNet")
	}
	policy := BedrockNetworkPolicy("1.26.71.1", map[string]string{"transport": "carrier-pigeon"})
	if policy.TransportState != CapabilityUnknown {
		t.Fatalf("policy state=%s", policy.TransportState)
	}
	caps := MinecraftCapabilities(Bedrock, "1.26.71.1", map[string]string{"transport": "carrier-pigeon"})
	if caps.Transport.State != CapabilityUnknown {
		t.Fatalf("capability state=%s", caps.Transport.State)
	}
}

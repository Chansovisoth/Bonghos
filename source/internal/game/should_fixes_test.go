package game

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEditorRejectsNonFiniteFloat(t *testing.T) {
	for _, value := range []string{"NaN", "nan", "+Inf", "-Inf", "Inf", "Infinity", "0x1p-1", "1_0"} {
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

func TestUnknownTransportEndpointUnion(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.properties"),
		[]byte("server-port=20000\nserver-portv6=20001\nserver-udp-ports=24001-24003\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	p, _ := Lookup(Bedrock)
	ports, err := p.Endpoints(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, e := range ports {
		key := e.Protocol + "/" + itoa(e.Port)
		if e.EndPort > e.Port {
			key += "-" + itoa(e.EndPort)
		}
		if got[key] {
			t.Errorf("duplicate endpoint %s in %+v", key, ports)
		}
		got[key] = true
	}
	for _, want := range []string{"tcp/20000", "udp/20000", "udp/20001", "udp/24001-24003", "udp/19132", "udp/19133", "udp/7551"} {
		if !got[want] {
			t.Errorf("missing %s in %+v", want, ports)
		}
	}
}

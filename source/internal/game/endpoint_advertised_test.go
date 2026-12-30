package game

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBedrockAdvertisedEndpointDistinctFromBind(t *testing.T) {
	dir := t.TempDir()
	props := "transport=nethernet\nserver-ip=192.168.1.10\nserver-port=19140\nserver-udp-ports=19140\nserver-public-ip=play.example.com:31000\n"
	if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte(props), 0o640); err != nil {
		t.Fatal(err)
	}
	profile, _ := Lookup(Bedrock)
	endpoints, err := profile.Endpoints(dir)
	if err != nil {
		t.Fatal(err)
	}
	var bind, discovery int
	for _, ep := range endpoints {
		if ep.Role == "discovery" {
			discovery++
			if ep.AdvertisedAddress != "" {
				t.Errorf("discovery endpoint advertised: %+v", ep)
			}
			continue
		}
		bind++
		if ep.Address != "192.168.1.10" || ep.Port != 19140 {
			t.Errorf("bind side changed: %+v", ep)
		}
		if ep.AdvertisedAddress != "play.example.com" || ep.AdvertisedPort != 31000 {
			t.Errorf("advertised side missing: %+v", ep)
		}
	}
	if bind != 2 || discovery != 1 {
		t.Fatalf("endpoints = %+v", endpoints)
	}
	// Without server-public-ip nothing is invented.
	if err := os.WriteFile(filepath.Join(dir, "server.properties"),
		[]byte("transport=raknet\nserver-port=19132\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	endpoints, err = profile.Endpoints(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, ep := range endpoints {
		if ep.AdvertisedAddress != "" {
			t.Fatalf("advertised invented without server-public-ip: %+v", ep)
		}
	}
}

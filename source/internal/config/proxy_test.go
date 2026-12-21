package config

import "testing"

func TestProxyConfiguration(t *testing.T) {
	home := t.TempDir()
	if err := InitHome(home); err != nil {
		t.Fatal(err)
	}
	c := Default()
	c.PublicOrigin = "https://panel.example:8443"
	c.TrustedProxies = "127.0.0.1,::1"
	c.ClientIPHeader = "CF-Connecting-IP"
	if err := Save(home, c); err != nil {
		t.Fatal(err)
	}
	got, err := Load(home)
	if err != nil || got.PublicOrigin != c.PublicOrigin || got.TrustedProxies != c.TrustedProxies || got.ClientIPHeader != c.ClientIPHeader {
		t.Fatal(err)
	}
	for _, bad := range []string{"http://panel.example", "https://host:70000", "https://user@host", "https://host/path", "https://host?x"} {
		got.PublicOrigin = bad
		if got.ValidateProxy() == nil {
			t.Error(bad)
		}
	}
	c.TrustedProxies = "0.0.0.0/0"
	if c.ValidateProxy() == nil {
		t.Fatal("wildcard trust")
	}
}

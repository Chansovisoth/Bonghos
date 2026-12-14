package app

import (
	"context"
	"net"
	"net/http"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/config"
)

func TestDirectLANAddressUsesRequestSocket(t *testing.T) {
	a := &App{Cfg: config.Default()}
	a.Cfg.BindAddress = "::"
	for _, tc := range []struct{ ip, want string }{
		{"192.168.1.42", "192.168.1.42:8080"},
		{"fd00::42", "[fd00::42]:8080"},
		{"127.0.0.1", ""},
		{"::1", ""},
		{"203.0.113.42", ""},
	} {
		local := &net.TCPAddr{IP: net.ParseIP(tc.ip), Port: a.Cfg.Port}
		ctx := context.WithValue(t.Context(), http.LocalAddrContextKey, local)
		if got := a.directLANAddress(ctx, ""); got != tc.want {
			t.Errorf("local address %s: got %q, want %q", tc.ip, got, tc.want)
		}
	}
}

func TestDirectLANAddressChecksListenerFromLocalhost(t *testing.T) {
	ip := localLANIPv4("")
	if !net.ParseIP(ip).IsPrivate() {
		t.Skip("no private IPv4 interface")
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort(ip, "0"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	a := &App{Cfg: config.Default()}
	a.Cfg.Port = listener.Addr().(*net.TCPAddr).Port
	a.Cfg.LANBindAddress = ip
	if got := a.directLANAddress(t.Context(), ip); got != "" {
		t.Fatalf("reported another listener while the panel was only on loopback: %q", got)
	}
	a.lanListening.Store(true)
	if got := a.directLANAddress(t.Context(), ip); got != listener.Addr().String() {
		t.Fatalf("missing live secondary listener: %q", got)
	}
	a.lanListening.Store(false)
	a.Cfg.BindAddress = "0.0.0.0"
	if got := a.directLANAddress(t.Context(), ip); got != listener.Addr().String() {
		t.Fatalf("missing reachable address for wildcard bind: %q", got)
	}
	listener.Close()
	if got := a.directLANAddress(t.Context(), ip); got != "" {
		t.Fatalf("reported closed listener: %q", got)
	}
}

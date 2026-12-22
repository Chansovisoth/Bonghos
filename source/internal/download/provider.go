package download

import (
	"net"
	"net/http"
	"time"
)

// ProviderTransport bypasses proxy environment variables. Fixed providers do
// not need redirect handling unless their caller explicitly validates hops.
func ProviderTransport(dialer *net.Dialer) *http.Transport {
	return &http.Transport{
		DialContext: dialer.DialContext, ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout: 90 * time.Second, ForceAttemptHTTP2: true,
	}
}

// ProviderClient is for fixed external endpoints. Caller-selected download
// URLs must instead go through ValidateURL and the archive download client.
func ProviderClient(timeout time.Duration, requirePublic bool) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	if requirePublic {
		dialer = safeDialer(DefaultOptions())
	}
	return &http.Client{
		Timeout: timeout, Transport: ProviderTransport(dialer),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func PublicProviderDialer() *net.Dialer {
	return safeDialer(DefaultOptions())
}

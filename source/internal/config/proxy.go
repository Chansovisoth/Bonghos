package config

import (
	"errors"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

func (c *Config) ValidateProxy() error {
	if c.PublicOrigin != "" {
		u, err := url.Parse(c.PublicOrigin)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || c.PublicOrigin != "https://"+u.Host || strings.ContainsAny(u.Host, "%\\\"") || strings.HasSuffix(u.Host, ":") {
			return errors.New("public_origin must be an HTTPS origin without a path")
		}
		if port := u.Port(); port != "" {
			if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
				return errors.New("invalid public_origin port")
			}
		}
	}
	if c.TrustedProxies == "" && c.ClientIPHeader == "" {
		return nil
	}
	if c.PublicOrigin == "" || (c.ClientIPHeader != "CF-Connecting-IP" && c.ClientIPHeader != "X-Forwarded-For") {
		return errors.New("configure public_origin and choose CF-Connecting-IP or X-Forwarded-For for client_ip_header")
	}
	for _, peer := range strings.Split(c.TrustedProxies, ",") {
		addr, err := netip.ParseAddr(strings.TrimSpace(peer))
		if err != nil || addr.Zone() != "" || addr.IsUnspecified() {
			return errors.New("trusted_proxies must contain exact peer IP addresses separated by commas")
		}
	}
	return nil
}

func (c *Config) TrustedPeer(ip netip.Addr) bool {
	for _, peer := range strings.Split(c.TrustedProxies, ",") {
		if addr, err := netip.ParseAddr(strings.TrimSpace(peer)); err == nil && ip.Unmap() == addr.Unmap() {
			return true
		}
	}
	return false
}

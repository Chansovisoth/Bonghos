package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/turnstile"
)

type trustedLANKey struct{}

// Grant the LAN policy only on the configured socket, using the actual peer
// address. Host and forwarding metadata can restrict this policy, never grant it.
func (a *App) restrictTrustedLAN(next http.Handler) http.Handler {
	subnet := a.Cfg.LANTrustedSubnet
	if !subnet.IsValid() {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		local, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
		if !ok || local.AddrPort().Addr().Unmap().String() != a.Cfg.LANBindAddress {
			next.ServeHTTP(w, r)
			return
		}
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		host := net.JoinHostPort(a.Cfg.LANBindAddress, strconv.Itoa(local.Port))
		validHost := r.Host == host || (local.Port == 80 && r.Host == a.Cfg.LANBindAddress)
		if err != nil || !subnet.Contains(peer.Addr().Unmap()) || !validHost || hasForwardingHeaders(r) {
			writeErr(w, http.StatusForbidden, errors.New("this listener is for direct connections from the trusted LAN"))
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), trustedLANKey{}, true)))
	})
}

func hasForwardingHeaders(r *http.Request) bool {
	for header := range r.Header {
		switch name := strings.ToLower(header); name {
		case "forwarded", "via", "x-real-ip", "cf-connecting-ip", "true-client-ip":
			return true
		default:
			if strings.HasPrefix(name, "x-forwarded-") {
				return true
			}
		}
	}
	return false
}

func trustedLAN(r *http.Request) bool {
	return r.Context().Value(trustedLANKey{}) == true
}

func (a *App) handleTurnstilePublic(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if trustedLAN(r) {
		writeJSON(w, http.StatusOK, turnstile.PublicConfig{})
		return
	}
	config, err := a.Turnstile.Store.PublicConfig()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not load login protection"))
		return
	}
	writeJSON(w, http.StatusOK, config)
}

func (a *App) verifyTurnstileLogin(w http.ResponseWriter, r *http.Request, token string) bool {
	if trustedLAN(r) {
		return true
	}
	host := r.Host
	if a.Cfg.PublicOrigin != "" {
		host = strings.TrimPrefix(a.Cfg.PublicOrigin, "https://")
	}
	err := a.Turnstile.VerifyClient(r.Context(), token, host, remoteIP(r))
	if err == nil {
		return true
	}
	status := http.StatusForbidden
	if errors.Is(err, turnstile.ErrUnavailable) {
		status = http.StatusServiceUnavailable
	}
	writeErr(w, status, err)
	return false
}

// The public passkey begin handler accepts only the Turnstile token. The
// existing WebAuthn handler remains focused on creating the assertion flow.
func (a *App) handleTurnstilePasskeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TurnstileToken string `json:"turnstile_token"`
	}
	if err := readJSON(r, &req, 1<<16); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	if !a.verifyTurnstileLogin(w, r, req.TurnstileToken) {
		return
	}
	a.handlePasskeyLoginBegin(w, r)
}

func (a *App) handleTurnstileSettings(w http.ResponseWriter, _ *http.Request) {
	config, err := a.Turnstile.Store.Config()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not load Turnstile settings"))
		return
	}
	writeJSON(w, http.StatusOK, config)
}

func (a *App) handleTurnstileSettingsUpdate(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	var req struct {
		Enabled     bool    `json:"enabled"`
		SiteKey     string  `json:"site_key"`
		SecretKey   *string `json:"secret_key"`
		ClearSecret bool    `json:"clear_secret"`
	}
	if err := readJSON(r, &req, 1<<16); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	config, err := a.Turnstile.Store.Update(turnstile.Update{
		Enabled: req.Enabled, SiteKey: req.SiteKey, SecretKey: req.SecretKey,
		ClearSecret: req.ClearSecret, UpdatedBy: actor.ID,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	a.audit(actor.ID, actor.Username, "turnstile_settings_updated", "login", enabledDetail(config.Enabled), remoteIP(r))
	writeJSON(w, http.StatusOK, config)
}

func enabledDetail(enabled bool) string {
	if enabled {
		return "enabled"
	}
	return "disabled"
}

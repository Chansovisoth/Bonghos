package security

import (
	"path"
	"regexp"
	"sort"
	"strings"
)

// Secret classification is the single policy applied on every surface that
// can expose game-server credentials: configuration APIs, the file manager,
// backups and downloads, logs/console, and exports. A value classified
// secret here is owner-only everywhere; non-owner roles see a mask or a
// refusal, never the value. Classification is deliberately conservative:
// a false positive costs an owner reveal, a false negative leaks a
// credential.

// MaskedSecret replaces a configured secret value in API responses. An
// empty secret stays empty so "not configured" remains distinguishable.
const MaskedSecret = "••••••••"

// IsSecretKey reports whether a configuration key holds a credential.
// Covers Minecraft Java (rcon.password, management-server-secret), Bedrock
// and Terraria (password), Paper/Velocity forwarding secrets, and generic
// password/secret/token keys from plugins and modpacks. Boolean toggles
// that merely mention a secret (enable-rcon, secret_configured) are not
// credentials.
func IsSecretKey(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	if k == "" {
		return false
	}
	switch k {
	case "password", "rcon.password", "management-server-secret",
		"forwarding-secret", "velocity-secret", "secret", "token",
		"discoverytoken", "discovery-token":
		return true
	}
	for _, suffix := range []string{".password", "-password", "_password",
		".secret", "-secret", "_secret", ".token", "-token", "_token"} {
		if strings.HasSuffix(k, suffix) {
			return true
		}
	}
	return false
}

// MaskProperties returns a copy of props with every configured secret
// value masked, plus the sorted list of secret keys that are present.
func MaskProperties(props map[string]string) (map[string]string, []string) {
	if props == nil {
		return nil, nil
	}
	out := make(map[string]string, len(props))
	var keys []string
	for k, v := range props {
		if IsSecretKey(k) {
			keys = append(keys, k)
			if v != "" {
				v = MaskedSecret
			}
		}
		out[k] = v
	}
	sort.Strings(keys)
	return out, keys
}

// IsSecretPath reports whether a slash-separated path relative to a server
// root is secret-bearing: it holds credentials itself or is a directory
// whose contents are credentials (Bedrock keys/). The file manager must
// not become a bypass around configuration masking, so server.properties
// and serverconfig.txt count even though most of their keys are harmless.
func IsSecretPath(rel string) bool {
	rel = strings.Trim(strings.ReplaceAll(rel, "\\", "/"), "/")
	if rel == "" || rel == "." {
		return false
	}
	parts := strings.Split(rel, "/")
	base := strings.ToLower(parts[len(parts)-1])
	// Bedrock identity keys live under keys/ at the server root (any
	// depth in export paths). Conservative: a folder named keys is
	// treated as credential storage.
	for _, part := range parts[:len(parts)-1] {
		if strings.EqualFold(part, "keys") {
			return true
		}
	}
	switch base {
	case "server.properties", "serverconfig.txt", "secrets.json",
		"discoverymodule.json", "forwarding.secret", ".env":
		return true
	}
	if strings.HasPrefix(base, "server.properties.bonghos-backup-") ||
		strings.HasPrefix(base, ".env.") || strings.HasPrefix(base, "id_rsa") ||
		strings.HasPrefix(base, "id_ed25519") {
		return true
	}
	switch path.Ext(base) {
	case ".pem", ".key", ".p12", ".pfx":
		return true
	}
	return false
}

// SecretBearingPaths reports whether an archive scope (top-level included
// paths) may contain secrets. Directories that conventionally hold
// credentials count even when the exact file is nested inside them:
// Bedrock config/ (config/default/secrets.json), Java config/ (plugin
// secrets), and Hytale mods/ (discovery token).
func SecretBearingPaths(paths []string) bool {
	for _, p := range paths {
		if IsSecretPath(p) {
			return true
		}
		switch strings.ToLower(strings.Trim(strings.ReplaceAll(p, "\\", "/"), "/")) {
		case "config", "keys", "mods", "server/mods":
			return true
		}
	}
	return false
}

var (
	// key=value / key: value / "key": "value" for secret-classified keys.
	secretAssignment = regexp.MustCompile(`(?i)(["']?(?:[A-Za-z0-9_.-]*(?:password|secret|token))["']?\s*[:=]\s*)("[^"\r\n]*"|'[^'\r\n]*'|[^\s,;}\]]+)`)
	bearerToken      = regexp.MustCompile(`(?i)(\bbearer\s+)[A-Za-z0-9._~+/=-]+`)
)

// RedactText removes secret values from free text (console lines, log
// lines, audit details, diagnostic evidence, exported config files)
// while keeping the surrounding context readable.
func RedactText(s string) string {
	if s == "" {
		return s
	}
	s = secretAssignment.ReplaceAllStringFunc(s, func(m string) string {
		parts := secretAssignment.FindStringSubmatch(m)
		if len(parts) != 3 {
			return m
		}
		// Only redact when the key itself classifies as secret; the
		// regex also matches toggles like secret_configured=true.
		key := strings.Trim(parts[1], "\"' \t:=")
		if !IsSecretKey(key) {
			return m
		}
		if strings.HasPrefix(parts[2], "\"") {
			return parts[1] + "\"[redacted]\""
		}
		if strings.HasPrefix(parts[2], "'") {
			return parts[1] + "'[redacted]'"
		}
		return parts[1] + "[redacted]"
	})
	return bearerToken.ReplaceAllString(s, "${1}[redacted]")
}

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
// plugin/modpack credentials: api-key, private-key, credential, auth and
// webhook keys in any separator or camelCase spelling. Boolean toggles
// that merely mention a secret (enable-rcon, secret_configured,
// webhook-enabled, password-required) and public keys are not credentials.
func IsSecretKey(key string) bool {
	parts := keyComponents(key)
	if len(parts) == 0 {
		return false
	}
	switch parts[len(parts)-1] {
	case "configured", "enabled", "disabled", "required", "present",
		"exists", "expiry", "expires", "ttl", "timeout", "length":
		return false
	}
	switch parts[0] {
	case "enable", "disable", "has", "is", "require", "allow":
		if len(parts) > 1 {
			return false
		}
	}
	for i, part := range parts {
		switch part {
		case "password", "passwd", "secret", "token", "credential",
			"credentials", "webhook", "auth", "bearer", "apikey",
			"privatekey", "accesskey", "secretkey", "encryptionkey",
			"signingkey", "sessionkey", "masterkey", "licensekey",
			"discoverytoken":
			return true
		case "key":
			if i == 0 && len(parts) == 1 {
				return true
			}
			// <qualifier>-key pairs; public-key is not a credential.
			if i > 0 {
				switch parts[i-1] {
				case "api", "private", "access", "secret", "encryption",
					"signing", "session", "master", "license", "client":
					return true
				}
			}
		}
	}
	return false
}

// keyComponents splits a config key on separators and camelCase humps,
// lowercased: "discord.webhookUrl" -> [discord webhook url].
func keyComponents(key string) []string {
	var parts []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			parts = append(parts, strings.ToLower(string(cur)))
			cur = nil
		}
	}
	prevLower := false
	for _, r := range strings.TrimSpace(key) {
		switch {
		case r == '-' || r == '_' || r == '.' || r == '/' || r == ' ' || r == '\t':
			flush()
			prevLower = false
		case r >= 'A' && r <= 'Z' && prevLower:
			flush()
			cur = append(cur, r)
			prevLower = false
		default:
			cur = append(cur, r)
			prevLower = r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
		}
	}
	flush()
	return parts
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
// root is secret-bearing: it holds credentials itself or is (or is inside)
// a directory whose contents conventionally hold credentials. The directory
// itself counts, not only its children: otherwise a non-owner could
// rename/copy/delete/list the whole keys/, config/ or plugins/ tree and
// read the copy under a name that no longer classifies as secret. The file
// manager must not become a bypass around configuration masking, so
// server.properties and serverconfig.txt count even though most of their
// keys are harmless.
func IsSecretPath(rel string) bool {
	rel = strings.Trim(strings.ReplaceAll(rel, "\\", "/"), "/")
	if rel == "" || rel == "." {
		return false
	}
	parts := strings.Split(rel, "/")
	base := strings.ToLower(parts[len(parts)-1])
	// Bedrock identity keys (keys/), Java/Bedrock plugin and server
	// configuration (config/, plugins/) hold credentials at any depth
	// in export paths. Conservative: a folder with one of these names
	// is treated as credential storage.
	for _, part := range parts {
		switch strings.ToLower(part) {
		case "keys", "config", "plugins":
			return true
		}
	}
	switch base {
	case "server.properties", "serverconfig.txt", "secrets.json",
		"discoverymodule.json", "forwarding.secret", ".env",
		"velocity.toml", "paper-global.yml", "paper-global.yaml",
		"credentials.json", ".git-credentials", ".netrc":
		return true
	}
	if strings.HasPrefix(base, "server.properties.bonghos-backup-") ||
		strings.HasPrefix(base, ".env.") || strings.HasPrefix(base, "id_rsa") ||
		strings.HasPrefix(base, "id_ed25519") || strings.HasPrefix(base, "secrets.") {
		return true
	}
	switch path.Ext(base) {
	case ".pem", ".key", ".p12", ".pfx", ".keystore", ".jks":
		return true
	}
	return false
}

// SecretBearingPaths reports whether an archive scope (top-level included
// paths) may contain secrets. Directories that conventionally hold
// credentials count even when the exact file is nested inside them:
// Bedrock config/ (config/default/secrets.json), Java config/ and
// plugins/ (plugin secrets), defaultconfigs/ (templates for config/),
// and Hytale mods/ (discovery token).
func SecretBearingPaths(paths []string) bool {
	for _, p := range paths {
		if IsSecretPath(p) {
			return true
		}
		for _, part := range strings.Split(strings.Trim(strings.ReplaceAll(p, "\\", "/"), "/"), "/") {
			switch strings.ToLower(part) {
			case "mods", "defaultconfigs":
				return true
			}
		}
	}
	return false
}

var (
	// key=value / key: value / "key": "value" for secret-classified keys.
	// An unquoted value runs to end of line (or a structural delimiter):
	// secrets may contain spaces, and redacting only the first word
	// leaks the tail.
	secretAssignment = regexp.MustCompile(`(?i)(["']?[A-Za-z0-9_.-]*?(?:password|passwd|secret|token|api[-_]?key|private[-_]?key|access[-_]?key|credential|webhook|auth)[A-Za-z0-9_.-]*["']?\s*[:=]\s*)("[^"\r\n]*"|'[^'\r\n]*'|[^\r\n,;}\]]+)`)
	bearerToken      = regexp.MustCompile(`(?i)(\bbearer\s+)[A-Za-z0-9._~+/=-]+`)
	secretHeader     = regexp.MustCompile(`(?i)\b(authorization|cookie|x-api-key)(\s*[:=]\s*)[^\r\n]+`)
	webhookURL       = regexp.MustCompile(`(?i)https?://[^\s"']*/webhooks/[^\s"']+`)
	urlCredentials   = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)[^/\s:@]+:[^/\s@]+@`)
	privateKeyBlock  = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`)
)

// RedactText removes secret values from free text (console lines, log
// lines, audit details, diagnostic evidence, exported config files)
// while keeping the surrounding context readable.
func RedactText(s string) string {
	if s == "" {
		return s
	}
	s = privateKeyBlock.ReplaceAllString(s, "[redacted private key]")
	s = webhookURL.ReplaceAllString(s, "[redacted]")
	s = urlCredentials.ReplaceAllString(s, "${1}[redacted]@")
	s = secretHeader.ReplaceAllString(s, "${1}${2}[redacted]")
	s = secretAssignment.ReplaceAllStringFunc(s, func(m string) string {
		parts := secretAssignment.FindStringSubmatch(m)
		if len(parts) != 3 {
			return m
		}
		// Only redact when the key itself classifies as secret; the
		// regex also matches toggles like secret_configured=true and
		// non-secrets like author=someone.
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

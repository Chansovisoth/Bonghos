package security

import (
	"path"
	"path/filepath"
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

// canonicalSecretRel normalizes a supplied path the way the file
// manager normalizes it before I/O (surrounding whitespace and leading
// slashes trimmed, dot segments cleaned), so classification sees the
// path that will actually be opened, not the raw spelling. Interior
// component whitespace is preserved: the manager preserves it, and a
// guard that trimmed it would authorize a different path than the one
// opened (a symlink under a directory named "x ").
func canonicalSecretRel(rel string) string {
	rel = strings.Trim(strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/")), "/")
	if rel == "" {
		return ""
	}
	if cleaned := path.Clean(rel); cleaned != "." {
		return cleaned
	}
	return ""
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
	// Protected ancestors on the raw components first: cleaning a
	// spelling like config/..\notes.txt (literal backslash on
	// Linux) must not drop the config ancestor. Staging dirs
	// (.bonghos-copy-*) and the Hytale discovery module directory
	// protect everything beneath them, not only their own names.
	for _, part := range strings.FieldsFunc(rel, func(r rune) bool {
		return r == '/' || r == '\\'
	}) {
		lower := strings.ToLower(strings.TrimSpace(part))
		if lower == "keys" || lower == "config" || lower == "plugins" ||
			lower == "hytale_discoverymodule" || strings.HasPrefix(lower, ".bonghos-") {
			return true
		}
	}
	if isSecretCanonical(canonicalSecretRel(rel)) {
		return true
	}
	// Conservative union: a component-whitespace variant (" config /x")
	// also classifies, even though the manager would open the literal
	// spaced name. This only ever adds refusals.
	parts := strings.Split(canonicalSecretRel(rel), "/")
	for i, part := range parts {
		parts[i] = strings.TrimSpace(part)
	}
	return isSecretCanonical(strings.Join(parts, "/"))
}

func isSecretCanonical(rel string) bool {
	if rel == "" {
		return false
	}
	parts := strings.Split(rel, "/")
	base := strings.ToLower(parts[len(parts)-1])
	// Bedrock identity keys (keys/), Java/Bedrock plugin and server
	// configuration (config/, plugins/) hold credentials at any depth
	// in export paths. Conservative: a folder with one of these names
	// is treated as credential storage.
	for _, part := range parts {
		switch strings.ToLower(strings.TrimSpace(part)) {
		case "keys", "config", "plugins":
			return true
		}
	}
	switch base {
	case "server.properties", "serverconfig.txt", "secrets.json",
		"discoverymodule.json", "forwarding.secret", ".env",
		"velocity.toml", "paper-global.yml", "paper-global.yaml",
		"credentials.json", ".git-credentials", ".netrc",
		// Hytale identity/downloader credentials, the same names
		// the duplicate workflow excludes from clones.
		"auth.enc", "auth.key", ".hytale-downloader-credentials.json",
		"hytale_discoverymodule",
		// The durable console log: older supervisors wrote Hytale
		// device-code lines into it, so existing copies are
		// operator-only even though new supervisors keep them out.
		"bonghos-console.log":
		return true
	}
	if strings.HasPrefix(base, "server.properties.bonghos-backup-") ||
		strings.Contains(base, ".bonghos-backup-") ||
		strings.HasPrefix(base, ".env.") || strings.HasPrefix(base, "id_rsa") ||
		strings.HasPrefix(base, "id_ed25519") || strings.HasPrefix(base, "secrets.") ||
		strings.HasPrefix(base, "bonghos-console.log.") ||
		strings.HasPrefix(base, "auth.enc.") || strings.HasPrefix(base, "auth.key.") ||
		strings.HasPrefix(base, "discoverymodule.json.") ||
		// Bonghos staging/temp names (.bonghos-upload-*, -copy-*,
		// -props-*, -restore, ...): an in-flight upload or copy of
		// a secret file carries its bytes under these names before
		// the final rename, so they are owner-only too.
		strings.HasPrefix(base, ".bonghos-") {
		return true
	}
	switch path.Ext(base) {
	case ".pem", ".key", ".p12", ".pfx", ".keystore", ".jks":
		return true
	}
	return false
}

// ResolvedSecretPath is IsSecretPath at the filesystem boundary: the
// canonical path plus, when it exists (or its parent does), the
// symlink-resolved target classified relative to root. An in-root
// symlink alias to a secret file or directory therefore classifies by
// its target, and a not-yet-existing child of a symlinked secret
// directory classifies by the resolved parent. Anything resolving
// outside root fails closed.
func ResolvedSecretPath(root, rel string) bool {
	if IsSecretPath(rel) {
		return true
	}
	// The exact native path the file manager opens: whole-string
	// trim, leading slash trim, native Clean. Interior whitespace
	// and (on Linux) backslashes are literal name characters.
	exact := filepath.Clean(strings.TrimPrefix(strings.TrimSpace(rel), "/"))
	if exact == "." || root == "" {
		return false
	}
	if exact == ".." || strings.HasPrefix(exact, ".."+string(filepath.Separator)) {
		return true
	}
	rootAbs, err := filepath.EvalSymlinks(root)
	if err != nil {
		if rootAbs, err = filepath.Abs(root); err != nil {
			return true
		}
	}
	target := filepath.Join(rootAbs, exact)
	// Resolve the longest existing ancestor; the remainder does not
	// exist yet (a create/mkdir destination) and rides along.
	ancestor, remainder := target, []string{}
	for {
		if resolved, err := filepath.EvalSymlinks(ancestor); err == nil {
			ancestor = resolved
			break
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			return true
		}
		remainder = append([]string{filepath.Base(ancestor)}, remainder...)
		ancestor = parent
	}
	resolved := ancestor
	for _, part := range remainder {
		resolved = filepath.Join(resolved, part)
	}
	relToRoot, err := filepath.Rel(rootAbs, resolved)
	if err != nil || relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(filepath.Separator)) {
		return true
	}
	return IsSecretPath(filepath.ToSlash(relToRoot))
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
		for _, part := range strings.Split(canonicalSecretRel(p), "/") {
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
	secretAssignment = regexp.MustCompile(`(?i)(["']?[A-Za-z0-9_.\-/ ]*?(?:password|passwd|secret|token|credential|webhook|auth|bearer|key)[A-Za-z0-9_.\-/ ]*["']?\s*[:=]\s*)("(?:[^"\\\r\n]|\\.)*"|'(?:[^'\r\n]|'')*'|[^\r\n,;}\]]+)`)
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
	// Block scalars first: the header pass would replace an
	// x-api-key block marker and orphan its indented body.
	s = redactBlockScalars(s)
	s = secretHeader.ReplaceAllString(s, "${1}${2}[redacted]")
	s = redactAssignments(s)
	return bearerToken.ReplaceAllString(s, "${1}[redacted]")
}

// redactAssignments redacts key=value / key: value pairs whose key
// classifies via IsSecretKey. The regex only finds candidates (any key
// mentioning a secret word, including bare/qualified key forms like
// license-key, client-key and key); IsSecretKey is the single
// vocabulary, so toggles (secret_configured) and non-secrets (author,
// monkey, public-key) pass through. A non-secret candidate advances
// the scan only past its key, so it cannot swallow a later secret
// assignment on the same line.
func redactAssignments(s string) string {
	var out strings.Builder
	for {
		loc := secretAssignment.FindStringSubmatchIndex(s)
		if loc == nil {
			out.WriteString(s)
			return out.String()
		}
		prefix, value := s[loc[2]:loc[3]], s[loc[4]:loc[5]]
		key := strings.Trim(prefix, "\"' \t:=")
		out.WriteString(s[:loc[0]])
		if !isSecretAssignmentKey(key) {
			out.WriteString(prefix)
			s = s[loc[0]+len(prefix):]
			continue
		}
		out.WriteString(prefix)
		switch {
		case strings.HasPrefix(value, "\""):
			out.WriteString("\"[redacted]\"")
		case strings.HasPrefix(value, "'"):
			out.WriteString("'[redacted]'")
		default:
			out.WriteString("[redacted]")
		}
		s = s[loc[1]:]
	}
}

// isSecretAssignmentKey classifies an assignment key, tolerating
// leading prose the matcher may have captured ("has password=..."):
// any suffix of the space-separated key may be the real key.
func isSecretAssignmentKey(key string) bool {
	if IsSecretKey(key) {
		return true
	}
	parts := strings.Fields(key)
	for i := 1; i < len(parts); i++ {
		if IsSecretKey(strings.Join(parts[i:], " ")) {
			return true
		}
	}
	return false
}

// redactBlockScalars handles YAML block scalars for secret keys:
//
//	api-key: |
//	  the-secret
//
// The assignment pass alone would redact only the "|" marker and
// leave the indented value. Body lines (indented past the key, or
// blank) are replaced until the block dedents.
func redactBlockScalars(s string) string {
	if !strings.Contains(s, "\n") {
		return s
	}
	lines := strings.Split(s, "\n")
	out := lines[:0]
	blockIndent := -1
	for _, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		indent := len(line) - len(trimmed)
		if blockIndent >= 0 {
			if strings.TrimSpace(line) == "" || indent > blockIndent {
				continue // block body: dropped, header already redacted
			}
			blockIndent = -1
		}
		loc := secretAssignment.FindStringSubmatchIndex(line)
		if loc != nil {
			prefix := line[loc[2]:loc[3]]
			value := strings.TrimSpace(line[loc[4]:loc[5]])
			key := strings.Trim(prefix, "\"' \t:=")
			if isSecretAssignmentKey(key) && isBlockScalarHeader(value) {
				// Replace the whole block with one valid scalar;
				// the key column (past any "- " sequence marker)
				// is the indent siblings dedent to.
				blockIndent = loc[0]
				for blockIndent < len(line) &&
					(line[blockIndent] == ' ' || line[blockIndent] == '\t' || line[blockIndent] == '-') {
					blockIndent++
				}
				out = append(out, line[:loc[0]]+prefix+"redacted")
				continue
			}
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// isBlockScalarHeader reports whether a YAML value is a block scalar
// header: | or >, optional chomping (+/-) and indentation (1-9)
// indicators in either order, optional trailing comment.
func isBlockScalarHeader(value string) bool {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return false
	}
	header := fields[0]
	if len(header) < 1 || len(header) > 3 || (header[0] != '|' && header[0] != '>') {
		return false
	}
	for _, r := range header[1:] {
		if r != '+' && r != '-' && (r < '1' || r > '9') {
			return false
		}
	}
	return len(fields) == 1 || strings.HasPrefix(fields[1], "#")
}

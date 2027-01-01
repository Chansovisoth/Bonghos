package minecraft

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

// BedrockPermission is one permissions.json entry: an XUID and its
// permission level (visitor, member or operator).
type BedrockPermission struct {
	XUID       string `json:"xuid"`
	Permission string `json:"permission"`
}

// ValidBedrockXUID reports whether value looks like an Xbox user ID.
func ValidBedrockXUID(value string) bool {
	if value == "" || len(value) > 20 {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func validBedrockPermissionLevel(level string) bool {
	return level == "visitor" || level == "member" || level == "operator"
}

// readBedrockJSONList reads a JSON-array file preserving raw entries. A
// missing file reads as empty; a malformed file is an error so callers
// refuse instead of replacing it.
func readBedrockJSONList(dir, name string) ([]json.RawMessage, error) {
	const maxListBytes = 8 << 20
	info, err := os.Lstat(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	data, err := security.ReadRegular(dir, name, maxListBytes)
	if err != nil {
		return nil, err
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(data, &entries); err != nil || entries == nil {
		return nil, fmt.Errorf("%s must contain a JSON array", name)
	}
	return entries, nil
}

func writeBedrockJSONList(dir, name string, entries []json.RawMessage) error {
	if entries == nil {
		entries = []json.RawMessage{}
	}
	output, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return (&files.Manager{Root: dir, MaxEditBytes: 8 << 20}).WriteText(name, string(output)+"\n")
}

// ReadBedrockPermissions lists permissions.json entries. Missing or
// malformed files read as empty for display; writes refuse malformed.
func ReadBedrockPermissions(dir string) []BedrockPermission {
	entries, err := readBedrockJSONList(dir, "permissions.json")
	if err != nil {
		return []BedrockPermission{}
	}
	out := []BedrockPermission{}
	seen := map[string]int{}
	for _, raw := range entries {
		var entry BedrockPermission
		if json.Unmarshal(raw, &entry) != nil {
			continue
		}
		entry.XUID = strings.TrimSpace(entry.XUID)
		if entry.XUID == "" {
			continue
		}
		// Duplicate rows for one XUID are one player (last wins);
		// counting both would bypass the last-operator guard.
		if i, ok := seen[entry.XUID]; ok {
			out[i] = entry
			continue
		}
		seen[entry.XUID] = len(out)
		out = append(out, entry)
	}
	return out
}

// BedrockPermissionLockout reports whether setting xuid to level
// would leave the server with no operator: the target is the only
// operator and the default player permission is not operator.
func BedrockPermissionLockout(dir, xuid, level string) bool {
	if level == "operator" {
		return false
	}
	props, _ := ReadPropertiesEdition(dir, EditionBedrock)
	if strings.EqualFold(strings.TrimSpace(props["default-player-permission-level"]), "operator") {
		return false
	}
	operators := 0
	targetIsOperator := false
	for _, perm := range ReadBedrockPermissions(dir) {
		if perm.Permission == "operator" {
			operators++
			if perm.XUID == strings.TrimSpace(xuid) {
				targetIsOperator = true
			}
		}
	}
	return targetIsOperator && operators == 1
}

// SaveBedrockPermission sets (level visitor/member/operator) or removes
// (level "") one XUID in permissions.json, preserving unrelated entries
// and fields. While the server runs the caller sends "permission
// reload" afterwards; while stopped it applies on next start.
func SaveBedrockPermission(dir, xuid, level string) error {
	return SaveBedrockPermissionConfirmed(dir, xuid, level, false)
}

// SaveBedrockPermissionConfirmed adds the last-operator guard:
// demoting or removing the only operator needs confirm=true.
func SaveBedrockPermissionConfirmed(dir, xuid, level string, confirm bool) error {
	if !confirm && BedrockPermissionLockout(dir, xuid, level) {
		return fmt.Errorf("%w: that is the last operator; demoting or removing them leaves nobody able to run operator commands in game. Promote another player first, set the default player permission to operator, or confirm the lockout", ErrBedrockLockout)
	}
	xuid = strings.TrimSpace(xuid)
	if !ValidBedrockXUID(xuid) {
		return errors.New("enter a valid Bedrock XUID (digits only)")
	}
	if level != "" && !validBedrockPermissionLevel(level) {
		return errors.New("permission must be visitor, member or operator")
	}
	entries, err := readBedrockJSONList(dir, "permissions.json")
	if err != nil {
		return err
	}
	updated := make([]json.RawMessage, 0, len(entries)+1)
	found := false
	for _, raw := range entries {
		var entry BedrockPermission
		if err := json.Unmarshal(raw, &entry); err != nil || entry.XUID == "" {
			return errors.New("permissions.json contains an invalid entry")
		}
		if strings.TrimSpace(entry.XUID) == xuid {
			found = true
			if level == "" {
				continue
			}
			// Preserve unrelated fields on the entry being updated.
			var fields map[string]json.RawMessage
			if json.Unmarshal(raw, &fields) != nil {
				return errors.New("permissions.json contains an invalid entry")
			}
			encoded, _ := json.Marshal(level)
			fields["permission"] = encoded
			merged, err := json.Marshal(fields)
			if err != nil {
				return err
			}
			updated = append(updated, merged)
			continue
		}
		updated = append(updated, raw)
	}
	if level != "" && !found {
		encoded, err := json.Marshal(BedrockPermission{XUID: xuid, Permission: level})
		if err != nil {
			return err
		}
		updated = append(updated, encoded)
	}
	return writeBedrockJSONList(dir, "permissions.json", updated)
}

// SetBedrockAllowlistIgnoresLimit flips ignoresPlayerLimit on an
// existing allowlist entry, preserving its XUID and other fields.
func SetBedrockAllowlistIgnoresLimit(dir, name string, ignores bool) error {
	name = strings.TrimSpace(name)
	if !validBedrockGamertag(name) {
		return errors.New("enter a valid Bedrock gamertag")
	}
	entries, err := readBedrockJSONList(dir, "allowlist.json")
	if err != nil {
		return err
	}
	updated := make([]json.RawMessage, 0, len(entries))
	found := false
	for _, raw := range entries {
		var entry bedrockAllowlistEntry
		if err := json.Unmarshal(raw, &entry); err != nil || strings.TrimSpace(entry.Name) == "" {
			return errors.New("allowlist.json contains an invalid player entry")
		}
		if strings.EqualFold(strings.TrimSpace(entry.Name), name) {
			found = true
			var fields map[string]json.RawMessage
			if json.Unmarshal(raw, &fields) != nil {
				return errors.New("allowlist.json contains an invalid player entry")
			}
			encoded, _ := json.Marshal(ignores)
			fields["ignoresPlayerLimit"] = encoded
			merged, err := json.Marshal(fields)
			if err != nil {
				return err
			}
			updated = append(updated, merged)
			continue
		}
		updated = append(updated, raw)
	}
	if !found {
		return errors.New("that player is not on the allowlist yet")
	}
	return writeBedrockJSONList(dir, "allowlist.json", updated)
}

// BedrockAllowlistIgnoresCommand builds the running-server command that
// sets ignoresPlayerLimit for a gamertag.
func BedrockAllowlistIgnoresCommand(name string, ignores bool) (string, error) {
	name = strings.TrimSpace(name)
	if !validBedrockGamertag(name) {
		return "", errors.New("enter a valid Bedrock gamertag")
	}
	return fmt.Sprintf("allowlist add %q %t", name, ignores), nil
}

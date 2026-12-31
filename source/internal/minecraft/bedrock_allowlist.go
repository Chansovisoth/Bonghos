package minecraft

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

// BedrockAllowlistState is the panel view of a Bedrock server's
// allow-list setting and allowlist.json entries. EmptyWarning is the
// lockout case: the allowlist is on but nobody is on it, so no player
// can join until the first gamertag is added from the panel.
type BedrockAllowlistState struct {
	Enabled      bool                    `json:"enabled"`
	Count        int                     `json:"count"`
	Names        []string                `json:"names,omitempty"`
	Entries      []BedrockAllowlistEntry `json:"entries,omitempty"`
	EmptyWarning bool                    `json:"empty_warning"`
	Warning      string                  `json:"warning,omitempty"`
}

// BedrockAllowlistEntry is one allowlist.json row as shown in Players.
type BedrockAllowlistEntry struct {
	Name               string `json:"name"`
	XUID               string `json:"xuid,omitempty"`
	IgnoresPlayerLimit bool   `json:"ignores_player_limit"`
}

const bedrockAllowlistEmptyWarning = "Allowlist is on but empty: nobody can join yet. Add the first player from Players → Manage player."

// validBedrockGamertag accepts Xbox gamertags as typed in the panel:
// letters, digits, spaces and a few separators. Quotes, slashes and
// control characters are refused so a name can never break out of the
// quoted console command.
func validBedrockGamertag(name string) bool {
	if name == "" || utf8.RuneCountInString(name) > 64 || name != strings.TrimSpace(name) {
		return false
	}
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" _-.#", r) {
			continue
		}
		return false
	}
	return true
}

// BedrockAllowlistCommand builds the BDS console command for the two
// allowlist actions the panel exposes. The gamertag is quoted because
// gamertags may contain spaces.
func BedrockAllowlistCommand(action, name string) (string, error) {
	name = strings.TrimSpace(name)
	if !validBedrockGamertag(name) {
		return "", errors.New("enter a valid Bedrock gamertag")
	}
	switch action {
	case "whitelist_add":
		return fmt.Sprintf("allowlist add %q", name), nil
	case "whitelist_remove":
		return fmt.Sprintf("allowlist remove %q", name), nil
	}
	return "", errors.New("Bedrock supports allowlist add and remove from the panel")
}

type bedrockAllowlistEntry struct {
	Name               string `json:"name"`
	XUID               string `json:"xuid,omitempty"`
	IgnoresPlayerLimit bool   `json:"ignoresPlayerLimit"`
}

// ReadBedrockAllowlist reports the allow-list property and the names in
// allowlist.json. Missing or malformed files read as empty; the empty
// lockout warning only fires when the allowlist is actually enabled.
func ReadBedrockAllowlist(dir string) BedrockAllowlistState {
	props, _ := ReadPropertiesEdition(dir, EditionBedrock)
	state := BedrockAllowlistState{Enabled: strings.EqualFold(props["allow-list"], "true")}
	var entries []bedrockAllowlistEntry
	readJSON(dir, "allowlist.json", &entries)
	seen := map[string]bool{}
	for _, entry := range entries {
		name := strings.TrimSpace(entry.Name)
		// Duplicate rows (case/whitespace variants of one gamertag)
		// are one player. Counting them twice would let removing
		// the last real player bypass the lockout guard.
		if name == "" || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		state.Names = append(state.Names, name)
		state.Entries = append(state.Entries, BedrockAllowlistEntry{
			Name: name, XUID: entry.XUID,
			IgnoresPlayerLimit: entry.IgnoresPlayerLimit})
	}
	state.Count = len(state.Names)
	if state.Enabled && state.Count == 0 {
		state.EmptyWarning = true
		state.Warning = bedrockAllowlistEmptyWarning
	}
	return state
}

// ErrBedrockLockout marks a change that would lock everyone (or the
// last operator) out. The panel asks for explicit confirmation and
// retries with confirm=true; it is never applied silently.
var ErrBedrockLockout = errors.New("bedrock lockout guard")

// BedrockAllowlistLockout reports whether removing name would empty
// an enabled allowlist. Used for the running-server console path too.
func BedrockAllowlistLockout(dir, name string) bool {
	state := ReadBedrockAllowlist(dir)
	if !state.Enabled || state.Count != 1 {
		return false
	}
	return strings.EqualFold(state.Names[0], strings.TrimSpace(name))
}

// SaveBedrockAllowlist edits allowlist.json while the server is stopped,
// preserving unrelated entries and fields. A malformed file is refused
// rather than replaced.
func SaveBedrockAllowlist(dir, action, name string) error {
	return SaveBedrockAllowlistConfirmed(dir, action, name, false)
}

// SaveBedrockAllowlistConfirmed is SaveBedrockAllowlist with the
// lockout guard: removing the last entry of an enabled allowlist
// needs confirm=true (the owner is never locked out by accident).
func SaveBedrockAllowlistConfirmed(dir, action, name string, confirm bool) error {
	if action == "whitelist_remove" && !confirm && BedrockAllowlistLockout(dir, name) {
		return fmt.Errorf("%w: %s is the last player on the enabled allowlist; removing them locks everyone out. Add another player first, turn the allowlist off, or confirm the lockout", ErrBedrockLockout, strings.TrimSpace(name))
	}
	name = strings.TrimSpace(name)
	if !validBedrockGamertag(name) {
		return errors.New("enter a valid Bedrock gamertag")
	}
	if action != "whitelist_add" && action != "whitelist_remove" {
		return errors.New("Bedrock supports allowlist add and remove from the panel")
	}
	const maxListBytes = 8 << 20
	var entries []json.RawMessage
	info, err := os.Lstat(filepath.Join(dir, "allowlist.json"))
	if err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("allowlist.json is not a regular file")
		}
		data, err := security.ReadRegular(dir, "allowlist.json", maxListBytes)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &entries); err != nil || entries == nil {
			return errors.New("allowlist.json must contain a JSON array")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	updated := make([]json.RawMessage, 0, len(entries)+1)
	found := false
	for _, existing := range entries {
		var entry bedrockAllowlistEntry
		if err := json.Unmarshal(existing, &entry); err != nil || strings.TrimSpace(entry.Name) == "" {
			return errors.New("allowlist.json contains an invalid player entry")
		}
		if strings.EqualFold(strings.TrimSpace(entry.Name), name) {
			found = true
			if action == "whitelist_remove" {
				continue
			}
		}
		updated = append(updated, existing)
	}
	if action == "whitelist_add" && !found {
		encoded, err := json.Marshal(bedrockAllowlistEntry{Name: name})
		if err != nil {
			return err
		}
		updated = append(updated, encoded)
	}
	output, err := json.MarshalIndent(updated, "", "  ")
	if err != nil {
		return err
	}
	return (&files.Manager{Root: dir, MaxEditBytes: maxListBytes}).WriteText("allowlist.json", string(output)+"\n")
}

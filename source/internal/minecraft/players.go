package minecraft

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Chansovisoth/Bonghos/internal/security"
)

// ----- console log parsing ---------------------------------------------------

var (
	// [12:34:56] [Server thread/INFO]: Alice joined the game
	reJoined = regexp.MustCompile(`^([A-Za-z0-9_]{1,16}) joined the game$`)
	reLeft   = regexp.MustCompile(`^([A-Za-z0-9_]{1,16}) left the game$`)
	// UUID of player Alice is 5d5c...
	reUUID = regexp.MustCompile(`UUID of player ([A-Za-z0-9_]{1,16}) is ([0-9a-fA-F-]{32,36})`)
	// There are 3 of a max of 20 players online: Alice, Bob, Carol
	reListHeader = regexp.MustCompile(`^There are (\d+) of a max(?: of)? (\d+) players online:?\s*(.*)$`)
	reDone       = regexp.MustCompile(`^Done \(([\d.]+)s\)!`)
)

// JavaServerMessage recognizes console messages emitted by the game thread,
// including prefixes used by vanilla, Forge and Fabric.
var javaServerPrefix = regexp.MustCompile(`^(?:\[(?:\d{2}[A-Za-z]{3}\d{4} )?[0-9:.]+\] \[Server thread/INFO\](?: \[[^\r\n\]]+\])?:|\[(?:\d{2}[A-Za-z]{3}\d{4} )?[0-9:.]+\] \[Server thread/INFO\] \[[^\r\n\]]+\]/:) +`)

func JavaServerMessage(line string) string {
	i := javaServerPrefix.FindStringIndex(line)
	if i == nil {
		return ""
	}
	return strings.TrimSpace(line[i[1]:])
}

// LogEvent is a parsed console event.
type LogEvent struct {
	Kind     string // joined | left | uuid | list | done
	Player   string
	UUID     string
	Online   []string
	Count    int
	Max      int
	StartSec float64
}

// ParseLogLine extracts a known event from one console line. Unknown formats
// return nil and must never crash player tracking.
func ParseLogLine(line string) *LogEvent {
	defer func() { recover() }() // absolute safety on hostile log content
	body := JavaServerMessage(line)
	if m := reJoined.FindStringSubmatch(body); m != nil {
		return &LogEvent{Kind: "joined", Player: m[1]}
	}
	if m := reLeft.FindStringSubmatch(body); m != nil {
		return &LogEvent{Kind: "left", Player: m[1]}
	}
	if m := reUUID.FindStringSubmatch(line); m != nil {
		return &LogEvent{Kind: "uuid", Player: m[1], UUID: strings.ToLower(m[2])}
	}
	// Minecraft 26.x prefixes command feedback with "System chat: ",
	// including the `list` reply idle auto-stop depends on. Strip it
	// for the list match only, so system messages cannot forge join,
	// leave or Done events.
	if m := reListHeader.FindStringSubmatch(strings.TrimPrefix(body, "System chat: ")); m != nil {
		ev := &LogEvent{Kind: "list"}
		var err error
		if ev.Count, err = strconv.Atoi(m[1]); err != nil {
			return nil
		}
		if ev.Max, err = strconv.Atoi(m[2]); err != nil || ev.Max < ev.Count {
			return nil
		}
		if strings.TrimSpace(m[3]) != "" {
			for _, name := range strings.Split(m[3], ",") {
				name = strings.TrimSpace(name)
				if !validPlayerName(name) {
					return nil
				}
				ev.Online = append(ev.Online, name)
			}
		}
		if len(ev.Online) != ev.Count {
			return nil
		}
		return ev
	}
	if m := reDone.FindStringSubmatch(body); m != nil {
		ev := &LogEvent{Kind: "done"}
		fmt.Sscanf(m[1], "%f", &ev.StartSec)
		return ev
	}
	return nil
}

// Bedrock Dedicated Server answers `list` as:
// [2026-12-31 06:00:00:000 INFO] There are 1/10 players online: Steve
// The prefix is the full BDS timestamp, not any bracketed INFO tag:
// a looser match would let other log sources forge a known zero.
var reBedrockList = regexp.MustCompile(`^\[\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}:\d{3} INFO\] There are (\d+)/(\d+) players online:?\s*(.*)$`)

var reBedrockPlayerEvent = regexp.MustCompile(`^\[\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}:\d{3} INFO\] Player (connected|disconnected): (.+), xuid: \d+$`)

// BedrockPlayerEvent parses a BDS join/leave line. Idle auto-stop
// depends on it: without a recorded join, a player connecting while
// a claimed stop queues for the server lock never invalidates the
// claim. Chat cannot forge it (chat lines carry <name> after the
// prefix, never the Player connected form).
func BedrockPlayerEvent(line string) (name string, joined bool, ok bool) {
	m := reBedrockPlayerEvent.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return "", false, false
	}
	name = strings.TrimSpace(m[2])
	if name == "" || len(name) > 64 || strings.ContainsAny(name, "<>[]") {
		return "", false, false
	}
	return name, m[1] == "connected", true
}

// ParsePlayerList parses a `list` reply from Java or Bedrock and returns
// the authoritative online count plus best-effort names. ok=false means
// the player state is unknown; callers (idle auto-stop) must never treat
// unknown as zero. Chat lines cannot forge a reply: Java requires the
// server-thread prefix, Bedrock the timestamped INFO prefix.
func ParsePlayerList(line string) (count int, names []string, ok bool) {
	if ev := ParseLogLine(line); ev != nil && ev.Kind == "list" {
		return ev.Count, ev.Online, true
	}
	m := reBedrockList.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return 0, nil, false
	}
	// Strict: an overflowing or inconsistent count is unknown,
	// never a known zero. The name list must match the count
	// exactly, so "0/10 players online: Steve" cannot read as
	// an empty server.
	var err error
	if count, err = strconv.Atoi(m[1]); err != nil {
		return 0, nil, false
	}
	max, err := strconv.Atoi(m[2])
	if err != nil || max < count {
		return 0, nil, false
	}
	rest := strings.TrimSpace(m[3])
	if rest != "" {
		for _, name := range strings.Split(rest, ",") {
			if name = strings.TrimSpace(name); name == "" {
				return 0, nil, false
			}
			names = append(names, name)
		}
	}
	if len(names) != count {
		return 0, nil, false
	}
	return count, names, true
}

// ----- fixed command templates -----------------------------------------------

var playerNameRE = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)

func validPlayerName(name string) bool { return playerNameRE.MatchString(name) }

var ipRE = regexp.MustCompile(`^[0-9a-fA-F.:]{3,45}$`)

// sanitizeReason strips characters that could break out of a Minecraft command.
func sanitizeReason(reason string) string {
	reason = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r < 0x20 {
			return -1
		}
		return r
	}, reason)
	if len(reason) > 200 {
		reason = reason[:200]
	}
	return strings.TrimSpace(reason)
}

// PlayerCommand builds a Minecraft console command from a fixed template.
// Player-supplied data is validated; Linux shell strings are never involved.
func PlayerCommand(action, player, extra string) (string, error) {
	switch action {
	case "send_message":
		if !validPlayerName(player) {
			return "", errors.New("invalid player name")
		}
		msg := sanitizeReason(extra)
		if msg == "" {
			return "", errors.New("empty message")
		}
		return fmt.Sprintf("tell %s %s", player, msg), nil
	case "kick", "ban", "pardon", "whitelist_add", "whitelist_remove", "op", "deop":
		if !validPlayerName(player) {
			return "", errors.New("invalid player name")
		}
		switch action {
		case "kick":
			if r := sanitizeReason(extra); r != "" {
				return fmt.Sprintf("kick %s %s", player, r), nil
			}
			return "kick " + player, nil
		case "ban":
			if r := sanitizeReason(extra); r != "" {
				return fmt.Sprintf("ban %s %s", player, r), nil
			}
			return "ban " + player, nil
		case "pardon":
			return "pardon " + player, nil
		case "whitelist_add":
			return "whitelist add " + player, nil
		case "whitelist_remove":
			return "whitelist remove " + player, nil
		case "op":
			return "op " + player, nil
		case "deop":
			return "deop " + player, nil
		}
	case "ban_ip", "pardon_ip":
		if !ipRE.MatchString(player) {
			return "", errors.New("invalid IP address")
		}
		if action == "ban_ip" {
			if r := sanitizeReason(extra); r != "" {
				return fmt.Sprintf("ban-ip %s %s", player, r), nil
			}
			return "ban-ip " + player, nil
		}
		return "pardon-ip " + player, nil
	}
	return "", fmt.Errorf("unknown player action %q", action)
}

// ----- player administration files -------------------------------------------

type WhitelistEntry struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

type OpEntry struct {
	UUID  string `json:"uuid"`
	Name  string `json:"name"`
	Level int    `json:"level"`
}

type BanEntry struct {
	UUID    string `json:"uuid,omitempty"`
	IP      string `json:"ip,omitempty"`
	Name    string `json:"name,omitempty"`
	Created string `json:"created,omitempty"`
	Source  string `json:"source,omitempty"`
	Expires string `json:"expires,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// AdminFiles reads standard Minecraft player administration JSON files.
// Missing files return empty slices, never errors.
type AdminFiles struct {
	Whitelist []WhitelistEntry `json:"whitelist"`
	Ops       []OpEntry        `json:"ops"`
	Banned    []BanEntry       `json:"banned_players"`
	BannedIPs []BanEntry       `json:"banned_ips"`
}

func ReadAdminFiles(serverDir string) *AdminFiles {
	a := &AdminFiles{Whitelist: []WhitelistEntry{}, Ops: []OpEntry{}, Banned: []BanEntry{}, BannedIPs: []BanEntry{}}
	readJSON(serverDir, "whitelist.json", &a.Whitelist)
	readJSON(serverDir, "ops.json", &a.Ops)
	readJSON(serverDir, "banned-players.json", &a.Banned)
	readJSON(serverDir, "banned-ips.json", &a.BannedIPs)
	// A file containing JSON null must not turn a list back into null.
	if a.Whitelist == nil {
		a.Whitelist = []WhitelistEntry{}
	}
	if a.Ops == nil {
		a.Ops = []OpEntry{}
	}
	if a.Banned == nil {
		a.Banned = []BanEntry{}
	}
	if a.BannedIPs == nil {
		a.BannedIPs = []BanEntry{}
	}
	return a
}

func readJSON(root, name string, out any) {
	data, err := security.ReadRegular(root, name, 8<<20)
	if err != nil {
		return
	}
	json.Unmarshal(data, out) // tolerate malformed files silently
}

// ----- server.properties -----------------------------------------------------

// ReadProperties parses server.properties with Java semantics.
func ReadProperties(serverDir string) (map[string]string, error) {
	return ReadPropertiesEdition(serverDir, EditionJava)
}

// ReadPropertiesEdition parses server.properties in the edition's own
// dialect (see properties.go): Bedrock values are literal, Java values
// use java.util.Properties escapes and continuation.
func ReadPropertiesEdition(serverDir string, edition Edition) (map[string]string, error) {
	data, err := security.ReadRegular(serverDir, "server.properties", 2<<20)
	if err != nil {
		return nil, err
	}
	return ParseProperties(data, edition).Map(), nil
}

// WriteProperty updates one key in server.properties preserving order,
// comments, duplicates and unrelated formatting; writes atomically.
func WriteProperty(serverDir, key, value string) error {
	return WritePropertyEdition(serverDir, EditionJava, key, value)
}

// WritePropertyEdition is WriteProperty in the edition's dialect, so a
// Bedrock value containing a backslash is never escape-processed and a
// Java MOTD is encoded so the game reads back the same text.
func WritePropertyEdition(serverDir string, edition Edition, key, value string) error {
	return writePropertyFile(serverDir, "server.properties", edition, key, value)
}

var propertyName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$")

// WritePropertyFile updates a property in a file at the server root
// using Java semantics (Hytale network properties).
func WritePropertyFile(serverDir, filename, key, value string) error {
	return writePropertyFile(serverDir, filename, EditionJava, key, value)
}

// WritePropertiesEdition updates several keys in one atomic write, so
// a preset never lands half-applied. Keys are applied in sorted order
// for a deterministic file.
func WritePropertiesEdition(serverDir string, edition Edition, values map[string]string) error {
	return writePropertiesFile(serverDir, "server.properties", edition, values)
}

func writePropertyFile(serverDir, filename string, edition Edition, key, value string) error {
	return writePropertiesFile(serverDir, filename, edition, map[string]string{key: value})
}

// DeletePropertyEdition removes a key entirely (all occurrences)
// instead of writing an empty value, whose semantics the game may
// not treat as unset. Used when the owner selects unknown transport.
func DeletePropertyEdition(serverDir string, edition Edition, key string) error {
	return writePropertiesFileDelete(serverDir, "server.properties", edition, nil, []string{key})
}

func writePropertiesFile(serverDir, filename string, edition Edition, values map[string]string) error {
	return writePropertiesFileDelete(serverDir, filename, edition, values, nil)
}

func writePropertiesFileDelete(serverDir, filename string, edition Edition, values map[string]string, deletes []string) error {
	keys := make([]string, 0, len(values))
	for key, value := range values {
		if !propertyName.MatchString(key) || !utf8.ValidString(value) || strings.IndexFunc(value, func(r rune) bool { return unicode.IsControl(r) && r != 9 }) >= 0 || strings.ContainsAny(value, "\u2028\u2029") {
			return errors.New("expected a property name and a single-line value")
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	path := filepath.Join(serverDir, filename)
	data, err := security.ReadRegular(serverDir, filename, 2<<20)
	if err != nil {
		return err
	}
	file := ParseProperties(data, edition)
	for _, key := range deletes {
		if !propertyName.MatchString(key) {
			return errors.New("expected a property name")
		}
		file.Delete(key)
	}
	for _, key := range keys {
		if err := file.Set(key, values[key]); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(serverDir, ".bonghos-props-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(file.Bytes()); err != nil {
		tmp.Close()
		return err
	}
	// Never downgrade permissions: server.properties can hold rcon and
	// management secrets and is created 0640. Preserve a tighter existing
	// mode, and cap any wider one at 0640.
	mode := os.FileMode(0o640)
	if info, err := os.Stat(path); err == nil {
		// Bitwise intersection, never a numeric comparison: 0700 is
		// numerically wider than 0640 yet must not gain group read.
		mode = info.Mode().Perm() &^ 0o027 & 0o640
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// WorldDir resolves the world directory from server.properties (level-name),
// defaulting to "world".
func WorldDir(serverDir string) string {
	props, err := ReadProperties(serverDir)
	if err != nil {
		return "world"
	}
	if lv := props["level-name"]; lv != "" && !strings.Contains(lv, "..") && !filepath.IsAbs(lv) {
		return lv
	}
	return "world"
}

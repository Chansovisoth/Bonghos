package game

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

var hytaleID = regexp.MustCompile(`(?i)^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var hytaleUsername = regexp.MustCompile(`^[a-zA-Z0-9_]{1,32}$`)

func HytaleUUID(value string) bool     { return hytaleID.MatchString(value) }
func HytaleUsername(value string) bool { return hytaleUsername.MatchString(value) }

func HytalePlayerCommand(action, target, reason string) (string, error) {
	if !HytaleUUID(target) && !HytaleUsername(target) {
		return "", errors.New("enter a Hytale username or player UUID")
	}
	verb := map[string]string{"kick": "kick", "ban": "ban", "pardon": "unban", "op": "op add", "deop": "op remove", "whitelist_add": "whitelist add", "whitelist_remove": "whitelist remove"}[action]
	if verb == "" {
		return "", errors.New("unsupported Hytale player action")
	}
	cmd := verb + " " + target
	if action == "ban" && reason != "" {
		if strings.IndexFunc(reason, unicode.IsControl) >= 0 || len(reason) > 512 {
			return "", errors.New("enter a single-line ban reason up to 512 bytes")
		}
		cmd += " " + strings.TrimSpace(reason)
	}
	return cmd, nil
}

type HytaleAccess struct {
	OP          bool `json:"op,omitempty"`
	Whitelisted bool `json:"whitelisted,omitempty"`
	Banned      bool `json:"banned,omitempty"`
}

const (
	adminGroup = "hytale:Admin"
	joinGrant  = "hytale.server.join"
)

// The stock provider stores explicit join grants separately from admin group membership.
type accessDocument map[string]any

func readAccess(root, path string) (accessDocument, error) {
	data, err := security.ReadRegular(root, path, 8<<20)
	doc := accessDocument{}
	if errors.Is(err, os.ErrNotExist) {
		return doc, nil
	}
	if err != nil || !json.Valid(data) {
		return nil, fmt.Errorf("cannot read Hytale %s", filepath.Base(path))
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if dec.Decode(&doc) != nil || doc == nil {
		return nil, fmt.Errorf("invalid Hytale %s", filepath.Base(path))
	}
	return doc, nil
}

func hytaleRuntimePath(root string) string {
	p, _ := Lookup(Hytale)
	return filepath.Dir(p.ConfigurationPath(root))
}

func hytaleBanPath(root, dir string) (string, error) {
	cfg, err := readAccess(root, filepath.Join(dir, "config.json"))
	if err != nil {
		return "", err
	}
	if storage, ok := cfg["BanStorage"]; ok {
		settings, _ := storage.(map[string]any)
		if settings["Type"] != "Disk" || (settings["Path"] != nil && settings["Path"] != "bans.json") {
			return "", errors.New("this server uses custom ban storage; manage bans through the running Hytale server")
		}
	}
	return filepath.Join(dir, "bans.json"), nil
}

func stringList(obj map[string]any, key string) ([]any, error) {
	if _, ok := obj[key]; !ok {
		return []any{}, nil
	}
	values, ok := obj[key].([]any)
	if ok {
		for _, v := range values {
			if _, ok := v.(string); !ok {
				return nil, errors.New("invalid Hytale permission entry")
			}
		}
		return values, nil
	}
	return nil, errors.New("invalid Hytale permission list")
}

func activeBan(entry map[string]any) bool {
	if expiry, ok := entry["ExpiresOn"].(string); ok {
		until, err := time.Parse(time.RFC3339, expiry)
		return err != nil || time.Now().Before(until)
	}
	return true
}

// HytaleAccessList reads only direct assignments. A plugin can provide additional
// effective permissions that are not represented in these files.
func HytaleAccessList(root string) (map[string]HytaleAccess, error) {
	dir := hytaleRuntimePath(root)
	out := map[string]HytaleAccess{}
	perms, permErr := readAccess(root, filepath.Join(dir, "permissions.json"))
	users, _ := perms["users"].(map[string]any)
	for id, v := range users {
		user, _ := v.(map[string]any)
		groups, e1 := stringList(user, "groups")
		grants, e2 := stringList(user, "permissions")
		if e1 != nil || e2 != nil || !HytaleUUID(id) {
			continue
		}
		flags := HytaleAccess{OP: slices.Contains(groups, any(adminGroup)) || slices.Contains(groups, any("OP")), Whitelisted: slices.Contains(grants, any(joinGrant))}
		if flags.OP || flags.Whitelisted {
			out[strings.ToLower(id)] = flags
		}
	}
	path, err := hytaleBanPath(root, dir)
	if err != nil {
		return out, err
	}
	doc, err := readAccess(root, path)
	if err != nil {
		return out, err
	}
	bans, _ := doc["Bans"].([]any)
	for _, v := range bans {
		ban, _ := v.(map[string]any)
		id, _ := ban["Target"].(string)
		if !HytaleUUID(id) || !activeBan(ban) {
			continue
		}
		id = strings.ToLower(id)
		flags := out[id]
		flags.Banned = true
		out[id] = flags
	}
	return out, permErr
}

// SaveHytaleAccess runs under the server's offline lock. Preserve unrelated
// grants, plugin fields and timed bans when changing a single UUID.
func SaveHytaleAccess(root, action, id, reason string) error {
	if !HytaleUUID(id) {
		return errors.New("enter the player's UUID or use a player previously seen on this server")
	}
	if _, err := HytalePlayerCommand(action, id, reason); err != nil {
		return err
	}
	id = strings.ToLower(id)
	dir := hytaleRuntimePath(root)
	path := filepath.Join(dir, "permissions.json")
	bans := action == "ban" || action == "pardon"
	if bans {
		var err error
		path, err = hytaleBanPath(root, dir)
		if err != nil {
			return err
		}
	}
	doc, err := readAccess(root, path)
	if err != nil {
		return err
	}
	if bans {
		entries, ok := doc["Bans"].([]any)
		if len(doc) > 0 && (!ok || doc["Version"] != json.Number("1")) {
			return errors.New("unsupported Hytale bans.json format")
		}
		kept := make([]any, 0, len(entries)+1)
		for _, v := range entries {
			entry, _ := v.(map[string]any)
			target, _ := entry["Target"].(string)
			if !strings.EqualFold(target, id) || !activeBan(entry) {
				kept = append(kept, v)
				continue
			}
			if action == "ban" {
				return nil
			}
		}
		if action == "ban" {
			if reason == "" {
				reason = "No reason."
			}
			kept = append(kept, map[string]any{"Target": id, "By": "00000000-0000-0000-0000-000000000000", "Timestamp": time.Now().UTC().Format(time.RFC3339), "Reason": reason})
		}
		doc["Version"], doc["Bans"] = 1, kept
	} else {
		key, value := "permissions", joinGrant
		switch action {
		case "op", "deop":
			key, value = "groups", adminGroup
		case "whitelist_add", "whitelist_remove":
		default:
			return errors.New("start the server to kick a player")
		}
		if _, ok := doc["users"]; !ok {
			doc["users"] = map[string]any{}
		}
		users, ok := doc["users"].(map[string]any)
		if !ok {
			return errors.New("invalid Hytale users in permissions.json")
		}
		for existing := range users {
			if strings.EqualFold(existing, id) {
				id = existing
				break
			}
		}
		if _, ok := users[id]; !ok {
			users[id] = map[string]any{}
		}
		user, ok := users[id].(map[string]any)
		if !ok {
			return errors.New("invalid Hytale user in permissions.json")
		}
		entries, err := stringList(user, key)
		if err != nil {
			return err
		}
		entries = slices.DeleteFunc(entries, func(v any) bool { return v == value || (key == "groups" && v == "OP") })
		if action == "op" || action == "whitelist_add" {
			entries = append(entries, value)
		}
		if len(entries) == 0 {
			delete(user, key)
		} else {
			user[key] = entries
		}
		if len(user) == 0 {
			delete(users, id)
		}
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	dest, err := security.EvalWithinRoot(root, filepath.Join(root, path))
	if err != nil {
		return err
	}
	return config.AtomicWrite(dest, append(data, '\n'), 0600)
}

package minecraft

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/security"

	"github.com/Chansovisoth/Bonghos/internal/download"
)

// SaveOfflinePlayerAction updates the Java server's access lists. The caller
// must hold the server lock and prevent the game from starting while it writes.
func SaveOfflinePlayerAction(ctx context.Context, dir, action, name, reason string) error {
	if !validPlayerName(name) {
		return errors.New("invalid player name")
	}
	props, err := ReadProperties(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read server properties: %w", err)
	}
	profile, err := playerAdminProfile(ctx, name, !strings.EqualFold(props["online-mode"], "false"))
	if err != nil {
		return err
	}

	var filename string
	var entry any
	switch action {
	case "ban":
		filename = "banned-players.json"
		reason = sanitizeReason(reason)
		if reason == "" {
			reason = "Banned by an operator."
		}
		entry = BanEntry{UUID: profile.UUID, Name: profile.Name, Created: time.Now().Format("2006-01-02 15:04:05 -0700"),
			Source: "Bonghos", Expires: "forever", Reason: reason}
	case "whitelist_add":
		filename, entry = "whitelist.json", profile
	case "op":
		filename = "ops.json"
		level, err := strconv.Atoi(props["op-permission-level"])
		if err != nil || level < 1 || level > 4 {
			level = 4
		}
		entry = struct {
			OpEntry
			BypassesPlayerLimit bool `json:"bypassesPlayerLimit"`
		}{OpEntry: OpEntry{UUID: profile.UUID, Name: profile.Name, Level: level}}
	default:
		return errors.New("unsupported offline player action")
	}

	// Preserve unrelated entries and fields, and refuse to replace malformed
	// files instead of treating them as empty.
	const maxListBytes = 8 << 20
	var entries []json.RawMessage
	info, err := os.Lstat(filepath.Join(dir, filename))
	if err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", filename)
		}
		data, err := security.ReadRegular(dir, filename, maxListBytes)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &entries); err != nil || entries == nil {
			return fmt.Errorf("%s must contain a JSON array", filename)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	encoded, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	updated := make([]json.RawMessage, 0, len(entries)+1)
	for _, existing := range entries {
		var identity WhitelistEntry
		if err := json.Unmarshal(existing, &identity); err != nil || identity.UUID == "" {
			return fmt.Errorf("%s contains an invalid player entry", filename)
		}
		if strings.EqualFold(identity.UUID, profile.UUID) {
			if action != "ban" {
				return nil
			}
			// Replace any previous ban, which may have expired.
			continue
		}
		updated = append(updated, existing)
	}
	updated = append(updated, encoded)
	output, err := json.MarshalIndent(updated, "", "  ")
	if err != nil {
		return err
	}
	return (&files.Manager{Root: dir, MaxEditBytes: maxListBytes}).WriteText(filename, string(output)+"\n")
}

var minecraftProfileClient = download.ProviderClient(5*time.Second, true)

func playerAdminProfile(ctx context.Context, name string, onlineMode bool) (WhitelistEntry, error) {
	if !onlineMode {
		// Minecraft Java's name-based UUID for standalone offline-mode servers.
		sum := md5.Sum([]byte("OfflinePlayer:" + name))
		sum[6] = sum[6]&0x0f | 0x30
		sum[8] = sum[8]&0x3f | 0x80
		return WhitelistEntry{UUID: dashedPlayerUUID(hex.EncodeToString(sum[:])), Name: name}, nil
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.minecraftservices.com/minecraft/profile/lookup/name/"+name, nil)
	if err != nil {
		return WhitelistEntry{}, err
	}
	resp, err := minecraftProfileClient.Do(req)
	if err != nil {
		return WhitelistEntry{}, errors.New("could not reach Minecraft's username lookup")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound, http.StatusNoContent:
		return WhitelistEntry{}, errors.New("Minecraft Java username not found")
	case http.StatusOK:
	default:
		return WhitelistEntry{}, fmt.Errorf("Minecraft's username lookup returned HTTP %d", resp.StatusCode)
	}

	var profile struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&profile); err != nil {
		return WhitelistEntry{}, errors.New("invalid Minecraft profile response")
	}
	if raw, err := hex.DecodeString(profile.ID); err != nil || len(raw) != 16 ||
		!validPlayerName(profile.Name) || !strings.EqualFold(profile.Name, name) {
		return WhitelistEntry{}, errors.New("invalid Minecraft profile response")
	}
	return WhitelistEntry{UUID: dashedPlayerUUID(strings.ToLower(profile.ID)), Name: profile.Name}, nil
}

func dashedPlayerUUID(hexID string) string {
	return hexID[:8] + "-" + hexID[8:12] + "-" + hexID[12:16] + "-" + hexID[16:20] + "-" + hexID[20:]
}

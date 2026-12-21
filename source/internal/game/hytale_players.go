package game

import (
	"regexp"
	"strings"
)

// Hytale logs a world join only after the player has entered the world.
// Changing worlds also produces this line, so the runner tracks the UUID
// until the universe removes the player from the server.
const (
	hytaleLogInfo    = `^\[\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}(?:\.\d+)?\s+INFO\]\s+`
	hytalePlayerName = `'([^'\x00-\x1f]{1,64})'`
	hytalePlayerID   = ` \(([[:xdigit:]]{8}-[[:xdigit:]]{4}-[[:xdigit:]]{4}-[[:xdigit:]]{4}-[[:xdigit:]]{12})\)$`
)

var (
	hytaleWorldJoin     = regexp.MustCompile(hytaleLogInfo + `\[World\|[^\]\r\n]+\] Player ` + hytalePlayerName + ` joined world '.+' at location .+` + hytalePlayerID)
	hytaleUniverseLeave = regexp.MustCompile(hytaleLogInfo + `\[Universe(?:\|P)?\] Removing player ` + hytalePlayerName + hytalePlayerID)
)

func HytalePlayerEvent(line string) (name, uuid string, joined bool) {
	line = strings.TrimSpace(line)
	var match []string
	switch {
	case strings.Contains(line, " joined world "):
		match = hytaleWorldJoin.FindStringSubmatch(line)
		joined = true
	case strings.Contains(line, "Removing player '"):
		match = hytaleUniverseLeave.FindStringSubmatch(line)
	}
	if match == nil {
		return "", "", false
	}
	return match[1], strings.ToLower(match[2]), joined
}

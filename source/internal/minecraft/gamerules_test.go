package minecraft

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func nbtString(buf *bytes.Buffer, name, value string) {
	buf.WriteByte(8)
	_ = binary.Write(buf, binary.BigEndian, uint16(len(name)))
	buf.WriteString(name)
	_ = binary.Write(buf, binary.BigEndian, uint16(len(value)))
	buf.WriteString(value)
}

func writeLevelDat(t *testing.T, root string, rules map[string]string) {
	t.Helper()
	var body bytes.Buffer
	body.WriteByte(10) // root compound
	_ = binary.Write(&body, binary.BigEndian, uint16(0))
	body.WriteByte(10) // Data
	_ = binary.Write(&body, binary.BigEndian, uint16(4))
	body.WriteString("Data")
	body.WriteByte(10) // GameRules
	_ = binary.Write(&body, binary.BigEndian, uint16(9))
	body.WriteString("GameRules")
	for name, value := range rules {
		nbtString(&body, name, value)
	}
	body.WriteByte(0) // end GameRules
	body.WriteByte(0) // end Data
	body.WriteByte(0) // end root
	world := filepath.Join(root, "world")
	if err := os.MkdirAll(world, 0o755); err != nil {
		t.Fatal(err)
	}
	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	if _, err := w.Write(body.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "server.properties"), []byte("level-name=world\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(world, "level.dat"), gz.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestActualGameRulesFromImportedWorld(t *testing.T) {
	root := t.TempDir()
	writeLevelDat(t, root, map[string]string{"keepInventory": "true", "randomTickSpeed": "0"})
	actual := ActualGameRules(root)
	rule, _ := LookupGameRule("keep_inventory")
	if value, ok := ActualGameRuleValue(actual, rule); !ok || value != "true" {
		t.Fatalf("actual keep_inventory = %q %v (%v)", value, ok, actual)
	}
	// Reading actual must never modify the imported world.
	before, _ := os.ReadFile(filepath.Join(root, "world", "level.dat"))
	_ = ActualGameRules(root)
	after, _ := os.ReadFile(filepath.Join(root, "world", "level.dat"))
	if !bytes.Equal(before, after) {
		t.Fatal("reading actual gamerules modified level.dat")
	}
	if got := ActualGameRules(t.TempDir()); len(got) != 0 {
		t.Fatalf("missing world actual = %v, want unknown empty", got)
	}
}

func TestGameRuleNamesByVersion(t *testing.T) {
	keep, _ := LookupGameRule("keep_inventory")
	cases := []struct {
		edition Edition
		version string
		want    string
	}{
		{EditionJava, "1.20.1", "keepInventory"},
		{EditionJava, "1.21.10", "keepInventory"},
		{EditionJava, "1.21.11", "keep_inventory"},
		{EditionJava, "26.1", "keep_inventory"},
		{EditionJava, "", ""}, // unknown: never guess
		{EditionBedrock, "1.26.51", "keepinventory"},
	}
	for _, c := range cases {
		if got := GameRuleName(keep, c.edition, c.version); got != c.want {
			t.Errorf("%s %s = %q, want %q", c.edition, c.version, got, c.want)
		}
	}
	pvp, _ := LookupGameRule("pvp")
	if got := GameRuleName(pvp, EditionJava, "1.21.8"); got != "" {
		t.Errorf("pvp gamerule before 1.21.9 = %q, want unsupported", got)
	}
	if cmd, err := GameRuleCommand(pvp, EditionJava, "1.21.9", "false"); err != nil || cmd != "gamerule pvp false" {
		t.Errorf("pvp command = %q, %v", cmd, err)
	}
	if _, err := GameRuleCommand(keep, EditionJava, "", "true"); err == nil {
		t.Error("unknown version command must be refused")
	}
	if _, err := GameRuleCommand(keep, EditionJava, "1.21.11", "yes; stop"); err == nil {
		t.Error("invalid bool must be refused")
	}
	sleep, _ := LookupGameRule("players_sleeping_percentage")
	if err := ValidateGameRuleValue(sleep, "101"); err == nil {
		t.Error("out-of-range int must be refused")
	}
}

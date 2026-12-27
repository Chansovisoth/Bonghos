package game

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseTerrariaAppearances(t *testing.T) {
	data := []byte(`{"version":1,"updated_at":"2026-12-28T01:00:00Z","players":[
		{"name":"Guide","updated_at":"2026-12-28T01:02:03Z","appearance":{
			"hair":42,"hair_dye":3,"skin_variant":5,"male":true,
			"colors":{"hair":"#D75A37","skin":"#ff7d5a","eye":"red","shirt":"#afa58c"},
			"armor":[735,736,737,-1,999999],"dye":[0,1],"misc_equip":[5130],
			"hide_visual":[true,false],"hide_misc":[true]}},
		{"name":"guide","updated_at":"2026-12-28T00:00:00Z","appearance":{"hair":1}},
		{"name":"Bad<Name>","appearance":{"hair":2}},
		{"name":"  ","appearance":{}},
		{"name":"NoTime","appearance":{"hair":9999,"skin_variant":-4}}
	]}`)
	entries, err := ParseTerrariaAppearances(data, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries %+v", entries)
	}
	guide := entries[0]
	if guide.Name != "Guide" || guide.Appearance.Hair != 42 ||
		guide.UpdatedAt.Format(time.RFC3339) != "2026-12-28T01:02:03Z" {
		t.Fatalf("newest duplicate must win: %+v", guide)
	}
	if guide.Appearance.Colors.Hair != "#d75a37" || guide.Appearance.Colors.Eye != "" {
		t.Fatalf("colors not normalized: %+v", guide.Appearance.Colors)
	}
	if len(guide.Appearance.Armor) != 5 || guide.Appearance.Armor[3] != 0 ||
		guide.Appearance.Armor[4] != maxTerrariaItemID {
		t.Fatalf("armor not clamped: %v", guide.Appearance.Armor)
	}
	noTime := entries[1]
	if noTime.Appearance.Hair != 999 || noTime.Appearance.SkinVariant != 0 ||
		noTime.UpdatedAt.Format(time.RFC3339) != "2026-12-28T01:00:00Z" {
		t.Fatalf("clamp/file-time fallback: %+v", noTime)
	}
	if _, err := ParseTerrariaAppearances([]byte(`{"version":2,"players":[]}`), time.Time{}); err == nil {
		t.Fatal("future version accepted")
	}
	if _, err := ParseTerrariaAppearances([]byte(`not json`), time.Time{}); err == nil {
		t.Fatal("invalid JSON accepted")
	}
}

func TestReadTerrariaAppearancesMissingAndPresent(t *testing.T) {
	dir := t.TempDir()
	entries, err := ReadTerrariaAppearances(dir)
	if err != nil || entries != nil {
		t.Fatalf("missing file: %v %v", entries, err)
	}
	body := `{"version":1,"players":[{"name":"Guide","appearance":{"hair":7}}]}`
	if err := os.WriteFile(filepath.Join(dir, TerrariaAppearanceFile), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	entries, err = ReadTerrariaAppearances(dir)
	if err != nil || len(entries) != 1 || entries[0].Appearance.Hair != 7 || entries[0].UpdatedAt.IsZero() {
		t.Fatalf("present file (mtime fallback): %+v %v", entries, err)
	}
}

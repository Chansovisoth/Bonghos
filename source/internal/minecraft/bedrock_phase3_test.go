package minecraft

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePhase3(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o640); err != nil {
		t.Fatal(err)
	}
}

func bedrockFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writePhase3(t, dir, "server.properties", "server-name=Probe\nlevel-name=Bedrock level\nallow-list=true\nonline-mode=true\ndefault-player-permission-level=member\nview-distance=32\ntick-distance=4\nmax-players=10\ncompression-threshold=1\ncompression-algorithm=zlib\n")
	writePhase3(t, dir, "allowlist.json", `[{"name":"Owner One","xuid":"111","ignoresPlayerLimit":true}]`)
	writePhase3(t, dir, "permissions.json", `[{"permission":"operator","xuid":"111"}]`)
	writePhase3(t, dir, "worlds/Bedrock level/level.dat", "level")
	writePhase3(t, dir, "behavior_packs/vanilla_1.21.62/manifest.json", `{"format_version":2,"header":{"name":"Vanilla","uuid":"aaaaaaaa-0000-0000-0000-000000000001","version":[1,21,62]},"modules":[{"type":"data","uuid":"aaaaaaaa-0000-0000-0000-000000000002","version":[1,0,0]}]}`)
	writePhase3(t, dir, "behavior_packs/cool_behaviour/manifest.json", `{"format_version":2,"header":{"name":"Cool Behaviour","description":"Does things","uuid":"bbbbbbbb-0000-0000-0000-000000000001","version":[1,2,3]},"modules":[{"type":"data","uuid":"bbbbbbbb-0000-0000-0000-000000000002","version":[1,0,0]}],"dependencies":[{"uuid":"cccccccc-0000-0000-0000-000000000001","version":[1,0,0]}]}`)
	writePhase3(t, dir, "resource_packs/cool_textures/manifest.json", `{"format_version":2,"header":{"name":"Cool Textures","uuid":"cccccccc-0000-0000-0000-000000000001","version":[1,0,0]},"modules":[{"type":"resources","uuid":"cccccccc-0000-0000-0000-000000000002","version":[1,0,0]}]}`)
	writePhase3(t, dir, "development_resource_packs/dev_textures/manifest.json", `{"format_version":2,"header":{"name":"Dev Textures","uuid":"dddddddd-0000-0000-0000-000000000001","version":"2.0.0"},"modules":[{"type":"resources","uuid":"dddddddd-0000-0000-0000-000000000002","version":[2,0,0]}]}`)
	writePhase3(t, dir, "behavior_packs/broken/manifest.json", `{nope`)
	return dir
}

func TestBedrockPacksScanActivateDeactivate(t *testing.T) {
	dir := bedrockFixture(t)
	state := ReadBedrockPacks(dir)
	if state.LevelName != "Bedrock level" || !state.WorldExists {
		t.Fatalf("state = %+v", state)
	}
	if state.SystemCount != 1 {
		t.Errorf("system packs = %d, want vanilla counted separately", state.SystemCount)
	}
	var behaviour, textures, dev, broken *BedrockPack
	for i := range state.Packs {
		p := &state.Packs[i]
		switch p.Name {
		case "Cool Behaviour":
			behaviour = p
		case "Cool Textures":
			textures = p
		case "Dev Textures":
			dev = p
		default:
			if strings.Contains(p.Path, "broken") {
				broken = p
			}
		}
		if p.System {
			t.Errorf("system pack listed as toggleable: %+v", p)
		}
	}
	if behaviour == nil || textures == nil || dev == nil || broken == nil {
		t.Fatalf("packs = %+v", state.Packs)
	}
	if behaviour.Active || len(behaviour.MissingDependencies) != 0 {
		t.Errorf("behaviour before activation = %+v (dependency is present as a pack)", behaviour)
	}
	if broken.Error == "" {
		t.Errorf("broken manifest must surface an error: %+v", broken)
	}
	if dev.Source != "development" || dev.Version != "2.0.0" {
		t.Errorf("dev pack = %+v", dev)
	}
	// Activate resource then behaviour; activation JSONs are per kind.
	if err := SetBedrockPackActive(dir, textures.Path, true); err != nil {
		t.Fatal(err)
	}
	if err := SetBedrockPackActive(dir, behaviour.Path, true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "worlds/Bedrock level/world_behavior_packs.json"))
	if err != nil || !strings.Contains(string(data), "bbbbbbbb-0000-0000-0000-000000000001") || !strings.Contains(string(data), "1") {
		t.Fatalf("world_behavior_packs.json = %s err=%v", data, err)
	}
	state = ReadBedrockPacks(dir)
	active := map[string]bool{}
	for _, p := range state.Packs {
		active[p.Name] = p.Active
	}
	if !active["Cool Behaviour"] || !active["Cool Textures"] || active["Dev Textures"] {
		t.Errorf("active map = %v", active)
	}
	// Deactivate behaviour only; resource stays.
	if err := SetBedrockPackActive(dir, behaviour.Path, false); err != nil {
		t.Fatal(err)
	}
	state = ReadBedrockPacks(dir)
	for _, p := range state.Packs {
		if p.Name == "Cool Behaviour" && p.Active {
			t.Error("behaviour still active after deactivate")
		}
		if p.Name == "Cool Textures" && !p.Active {
			t.Error("textures deactivated with behaviour")
		}
	}
	// Broken and system packs refuse toggling.
	if err := SetBedrockPackActive(dir, broken.Path, true); err == nil {
		t.Error("broken pack activated")
	}
	if err := SetBedrockPackActive(dir, "behavior_packs/vanilla_1.21.62", true); err == nil {
		t.Error("system pack activated")
	}
	if err := SetBedrockPackActive(dir, "../outside", true); err == nil {
		t.Error("traversal pack path accepted")
	}
}

func TestBedrockPackMissingDependencyAndReorder(t *testing.T) {
	dir := bedrockFixture(t)
	writePhase3(t, dir, "behavior_packs/needy/manifest.json", `{"format_version":2,"header":{"name":"Needy","uuid":"eeeeeeee-0000-0000-0000-000000000001","version":[1,0,0]},"modules":[{"type":"data","uuid":"eeeeeeee-0000-0000-0000-000000000002","version":[1,0,0]}],"dependencies":[{"uuid":"ffffffff-0000-0000-0000-000000000099","version":[1,0,0]}]}`)
	state := ReadBedrockPacks(dir)
	var needy *BedrockPack
	for i := range state.Packs {
		if state.Packs[i].Name == "Needy" {
			needy = &state.Packs[i]
		}
	}
	if needy == nil || len(needy.MissingDependencies) != 1 {
		t.Fatalf("needy = %+v", needy)
	}
	if err := SetBedrockPackActive(dir, needy.Path, true); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("missing dependency activation err = %v", err)
	}
	// Reorder: activate two resource packs, move second up.
	if err := SetBedrockPackActive(dir, "resource_packs/cool_textures", true); err != nil {
		t.Fatal(err)
	}
	if err := SetBedrockPackActive(dir, "development_resource_packs/dev_textures", true); err != nil {
		t.Fatal(err)
	}
	if err := MoveBedrockPack(dir, "development_resource_packs/dev_textures", -1); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "worlds/Bedrock level/world_resource_packs.json"))
	if strings.Index(string(data), "dddddddd") > strings.Index(string(data), "cccccccc") {
		t.Errorf("reorder did not move dev pack first: %s", data)
	}
	// Malformed activation file is refused, never replaced.
	writePhase3(t, dir, "worlds/Bedrock level/world_behavior_packs.json", "{nope")
	if err := SetBedrockPackActive(dir, "behavior_packs/cool_behaviour", true); err == nil {
		t.Error("malformed activation JSON replaced")
	}
	data, _ = os.ReadFile(filepath.Join(dir, "worlds/Bedrock level/world_behavior_packs.json"))
	if string(data) != "{nope" {
		t.Errorf("malformed activation file changed: %s", data)
	}
}

func TestParseSaveQueryAndTruncatedCopy(t *testing.T) {
	lines := []string{
		"[2026-12-31 06:11:36:253 INFO] Saving...",
		"[2026-12-31 06:11:37:133 INFO] Data saved. Files are now ready to be copied.",
		"Bedrock level/db/MANIFEST-000002:50, Bedrock level/db/000003.log:0, Bedrock level/level.dat:5, Bedrock level/levelname.txt:13",
	}
	files, ready, err := ParseSaveQueryLines(lines)
	if err != nil || !ready || len(files) != 4 {
		t.Fatalf("files=%+v ready=%v err=%v", files, ready, err)
	}
	if files[2].Path != "Bedrock level/level.dat" || files[2].Length != 5 {
		t.Errorf("level.dat entry = %+v", files[2])
	}
	if _, ready, err := ParseSaveQueryLines([]string{"[t INFO] A previous save has not been completed."}); err != nil || ready {
		t.Errorf("not-completed: ready=%v err=%v", ready, err)
	}
	for _, bad := range []string{
		"../escape:10", "/abs/path:10", "Bedrock level/db/x.log:-1", "Bedrock level/db/x.log:abc", "nocolon",
	} {
		badLines := []string{"Data saved. Files are now ready to be copied.", bad}
		if _, _, err := ParseSaveQueryLines(badLines); err == nil {
			t.Errorf("bad save list %q accepted", bad)
		}
	}

	dir := bedrockFixture(t)
	// Live file has grown past the snapshot length: copy must truncate.
	writePhase3(t, dir, "worlds/Bedrock level/db/000003.log", "snapshot-bytes-plus-live-growth")
	writePhase3(t, dir, "worlds/Bedrock level/levelname.txt", "Bedrock level")
	writePhase3(t, dir, "worlds/Bedrock level/db/MANIFEST-000002", strings.Repeat("m", 60))
	dest := t.TempDir()
	snapshot := []SaveHoldFile{
		{Path: "Bedrock level/db/MANIFEST-000002", Length: 50},
		{Path: "Bedrock level/db/000003.log", Length: 14},
		{Path: "Bedrock level/level.dat", Length: 5},
		{Path: "Bedrock level/levelname.txt", Length: 13},
	}
	if err := CopySaveHoldSnapshot(dir, dest, "Bedrock level", snapshot); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "worlds/Bedrock level/db/000003.log"))
	if err != nil || string(got) != "snapshot-bytes" {
		t.Errorf("truncated copy = %q err=%v", got, err)
	}
	info, _ := os.Stat(filepath.Join(dest, "worlds/Bedrock level/db/MANIFEST-000002"))
	if info == nil || info.Size() != 50 {
		t.Errorf("manifest snapshot size = %v", info)
	}
	// Truncated-copy detection: source shorter than listed length fails.
	short := []SaveHoldFile{{Path: "Bedrock level/level.dat", Length: 9999}}
	if err := CopySaveHoldSnapshot(dir, t.TempDir(), "Bedrock level", short); err == nil || !strings.Contains(err.Error(), "truncated") {
		t.Errorf("short source err = %v", err)
	}
	// Files from another level are refused.
	other := []SaveHoldFile{{Path: "Other level/level.dat", Length: 5}}
	if err := CopySaveHoldSnapshot(dir, t.TempDir(), "Bedrock level", other); err == nil {
		t.Error("other-level file copied")
	}
}

func TestBedrockScalePresets(t *testing.T) {
	presets := BedrockScalePresets()
	if len(presets) != 3 {
		t.Fatalf("presets = %+v", presets)
	}
	byID := map[string]BedrockScalePreset{}
	for _, p := range presets {
		byID[p.ID] = p
		for _, key := range []string{"view-distance", "tick-distance", "max-players", "compression-threshold", "compression-algorithm"} {
			if p.Properties[key] == "" {
				t.Errorf("preset %s missing %s", p.ID, key)
			}
		}
	}
	if byID["small"].Properties["view-distance"] != "10" || byID["friends"].Properties["view-distance"] != "12" || byID["large"].Properties["view-distance"] != "16" {
		t.Errorf("preset view distances = %+v", byID)
	}
	dir := bedrockFixture(t)
	if got := CurrentBedrockScalePreset(dir); got != "" {
		t.Errorf("default fixture preset = %q, want none (view 32)", got)
	}
	if _, err := ApplyBedrockScalePreset(dir, "friends"); err != nil {
		t.Fatal(err)
	}
	props, _ := ReadPropertiesEdition(dir, EditionBedrock)
	if props["view-distance"] != "12" || props["max-players"] != "20" || props["server-name"] != "Probe" {
		t.Errorf("props after preset = %v", props)
	}
	if got := CurrentBedrockScalePreset(dir); got != "friends" {
		t.Errorf("current preset = %q", got)
	}
	if _, err := ApplyBedrockScalePreset(dir, "nope"); err == nil {
		t.Error("unknown preset accepted")
	}
}

func TestBedrockOwnerLockoutGuards(t *testing.T) {
	dir := bedrockFixture(t)
	// Removing the last allowlist entry while enabled locks everyone out.
	if err := SaveBedrockAllowlist(dir, "whitelist_remove", "Owner One"); err == nil || !strings.Contains(err.Error(), "last") {
		t.Errorf("last-entry removal err = %v", err)
	}
	if state := ReadBedrockAllowlist(dir); state.Count != 1 {
		t.Errorf("allowlist after refused removal = %+v", state)
	}
	// Explicit confirmation overrides (intentional lockout / reset).
	if err := SaveBedrockAllowlistConfirmed(dir, "whitelist_remove", "Owner One", true); err != nil {
		t.Fatal(err)
	}
	// Last operator demotion/removal is guarded the same way.
	if err := SaveBedrockPermission(dir, "111", "member"); err == nil || !strings.Contains(err.Error(), "last operator") {
		t.Errorf("last operator demotion err = %v", err)
	}
	if err := SaveBedrockPermission(dir, "111", ""); err == nil {
		t.Error("last operator removal accepted")
	}
	if err := SaveBedrockPermissionConfirmed(dir, "111", "member", true); err != nil {
		t.Fatal(err)
	}
	// With another operator present, demotion is fine unconfirmed.
	if err := SaveBedrockPermission(dir, "222", "operator"); err != nil {
		t.Fatal(err)
	}
	if err := SaveBedrockPermission(dir, "333", "operator"); err != nil {
		t.Fatal(err)
	}
	if err := SaveBedrockPermission(dir, "222", "member"); err != nil {
		t.Errorf("demotion with another operator refused: %v", err)
	}
	// Default operator level means no operator lockout.
	writePhase3(t, dir, "server.properties", "level-name=Bedrock level\nallow-list=true\nonline-mode=true\ndefault-player-permission-level=operator\n")
	if err := SaveBedrockPermission(dir, "333", "member"); err != nil {
		t.Errorf("demotion with default operator refused: %v", err)
	}
}

package app

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
)

func TestOfficialCreationWorldOptions(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "server.properties"), nil, 0o640); err != nil {
		t.Fatal(err)
	}
	setup := officialSetup{DisplayName: "Flat", ServerType: game.VanillaJava, Version: "1.21.8",
		World: "world", Mode: "survival", Difficulty: "easy", Port: 25565, MaxPlayers: 20,
		Seed: "12345", LevelType: "flat", GeneratorSettings: `{"layers":[]}`, AcceptEULA: true}
	if err := setup.defaults(); err != nil {
		t.Fatal(err)
	}
	if err := writeOfficialSettings(root, setup); err != nil {
		t.Fatal(err)
	}
	props, err := minecraft.ReadProperties(root)
	if err != nil {
		t.Fatal(err)
	}
	if props["level-seed"] != "12345" || props["level-type"] != "minecraft:flat" ||
		props["generator-settings"] != `{"layers":[]}` {
		t.Fatalf("Java creation properties = %v", props)
	}
	// Legacy version maps to the legacy level-type spelling.
	legacy := setup
	legacy.Version = "1.16.5"
	legacy.GeneratorSettings = ""
	if err := legacy.defaults(); err != nil {
		t.Fatal(err)
	}
	root2 := t.TempDir()
	if err := writeOfficialSettings(root2, legacy); err != nil {
		t.Fatal(err)
	}
	props, _ = minecraft.ReadProperties(root2)
	if props["level-type"] != "FLAT" {
		t.Fatalf("legacy level-type = %q", props["level-type"])
	}
	// Hardcore forces hard difficulty and survival.
	hc := officialSetup{DisplayName: "HC", ServerType: game.VanillaJava, Version: "1.21.8",
		World: "world", Mode: "creative", Difficulty: "peaceful", Hardcore: true, AcceptEULA: true}
	if err := hc.defaults(); err == nil {
		t.Fatal("hardcore creative accepted")
	}
	hc.Mode = "survival"
	if err := hc.defaults(); err != nil {
		t.Fatal(err)
	}
	root3 := t.TempDir()
	if err := writeOfficialSettings(root3, hc); err != nil {
		t.Fatal(err)
	}
	props, _ = minecraft.ReadProperties(root3)
	if props["hardcore"] != "true" || props["difficulty"] != "hard" {
		t.Fatalf("hardcore properties = %v", props)
	}
	// Bedrock-appropriate options; Java-only options rejected.
	bed := officialSetup{DisplayName: "Bed", ServerType: game.Bedrock, Version: "1.21.0.3",
		World: "Bedrock level", Mode: "survival", Difficulty: "normal", Seed: "999",
		AllowCheats: &[]bool{true}[0], DefaultPermission: "member", AcceptEULA: true}
	if err := bed.defaults(); err != nil {
		t.Fatal(err)
	}
	root4 := t.TempDir()
	if err := os.WriteFile(filepath.Join(root4, "server.properties"),
		[]byte("server-name=Original\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := writeOfficialSettings(root4, bed); err != nil {
		t.Fatal(err)
	}
	props, _ = minecraft.ReadPropertiesEdition(root4, minecraft.EditionBedrock)
	if props["level-seed"] != "999" || props["allow-cheats"] != "true" ||
		props["default-player-permission-level"] != "member" {
		t.Fatalf("Bedrock creation properties = %v", props)
	}
	bad := bed
	bad.Hardcore = true
	if err := bad.defaults(); err == nil {
		t.Fatal("Bedrock hardcore accepted")
	}
	bad = bed
	bad.DefaultPermission = "admin"
	if err := bad.defaults(); err == nil {
		t.Fatal("Bedrock invalid default permission accepted")
	}
	badJava := setup
	badJava.LevelType = "banana"
	if err := badJava.defaults(); err == nil {
		t.Fatal("invalid level type accepted")
	}
	badJava = setup
	badJava.GeneratorSettings = "not json"
	if err := badJava.defaults(); err == nil {
		t.Fatal("invalid generator settings accepted")
	}
}

func TestAdmissionConcurrentStartsCannotBothPass(t *testing.T) {
	e := newTestEnv(t)
	e.app.Cfg.AdmissionWarnPercent = 85
	e.app.Cfg.AdmissionConfirmPercent = 100
	const gib = int64(1) << 30
	host := 10 * gib
	mk := func(slug, xmx string) *instance.Instance {
		inst := &instance.Instance{Slug: slug, DisplayName: slug, ServerType: game.VanillaJava,
			SourceType: "existing-directory", ServerDirectory: instance.RelativeDirFor(slug),
			JVMXms: "512M", JVMXmx: xmx}
		if err := e.app.Instances.Create(inst); err != nil {
			t.Fatal(err)
		}
		root := inst.AbsoluteDir(e.app.Home)
		if err := os.MkdirAll(root, 0o750); err != nil {
			t.Fatal(err)
		}
		return inst
	}
	// Two 6 GiB servers on a 10 GiB host: each alone is 60%, together
	// 120% — exactly one unconfirmed reservation may pass.
	a, b := mk("adm-a", "6G"), mk("adm-b", "6G")
	var wg sync.WaitGroup
	results := make([]error, 2)
	releases := make([]func(), 2)
	for i, inst := range []*instance.Instance{a, b} {
		wg.Add(1)
		go func(i int, inst *instance.Instance) {
			defer wg.Done()
			releases[i], _, results[i] = e.app.reserveAdmission(inst, false, host)
		}(i, inst)
	}
	wg.Wait()
	passed := 0
	for i, err := range results {
		if err == nil {
			passed++
			defer releases[i]()
		} else if !isAdmissionConfirmError(err) {
			t.Errorf("unexpected admission error: %v", err)
		}
	}
	if passed != 1 {
		t.Fatalf("concurrent reservations passed = %d, want exactly 1", passed)
	}
	// Confirmed start may exceed, and the warning band is reported.
	other := a
	if results[0] == nil {
		other = b
	}
	release, decision, err := e.app.reserveAdmission(other, true, host)
	if err != nil {
		t.Fatalf("confirmed reservation: %v", err)
	}
	defer release()
	if !decision.OverConfirm || decision.Percent < 100 {
		t.Fatalf("decision = %+v", decision)
	}
}

func TestAdmissionModdedHeapRedetected(t *testing.T) {
	e := newTestEnv(t)
	inst := &instance.Instance{Slug: "adm-modded", DisplayName: "adm-modded",
		ServerType: game.ModdedJava, SourceType: "existing-directory",
		ServerDirectory: instance.RelativeDirFor("adm-modded"),
		StartupScript:   "run.sh", JVMXms: "512M", JVMXmx: "2G"} // stale DB value
	if err := e.app.Instances.Create(inst); err != nil {
		t.Fatal(err)
	}
	root := inst.AbsoluteDir(e.app.Home)
	if err := os.MkdirAll(root, 0o750); err != nil {
		t.Fatal(err)
	}
	// The pack now asks for 8G; admission must see 8G, not the stale 2G.
	if err := os.WriteFile(filepath.Join(root, "user_jvm_args.txt"), []byte("-Xms4G\n-Xmx8G\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "run.sh"),
		[]byte("#!/bin/bash\njava @user_jvm_args.txt nogui\n"), 0o750); err != nil {
		t.Fatal(err)
	}
	estimate := e.app.admissionEstimate(inst)
	if estimate.Bytes != 8<<30 || !strings.Contains(estimate.Source, "re-detected") {
		t.Fatalf("estimate = %+v, want re-detected 8 GiB", estimate)
	}
	// Native presets differ per game.
	bed := &instance.Instance{ServerType: game.Bedrock}
	ter := &instance.Instance{ServerType: game.Terraria}
	if e.app.admissionEstimate(bed).Bytes == e.app.admissionEstimate(ter).Bytes {
		t.Fatal("native presets should differ per game")
	}
}

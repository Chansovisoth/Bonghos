package game

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEditorCatalogCuratedJavaAndBedrock(t *testing.T) {
	java := EditorFields(VanillaJava, "1.21.8", map[string]string{})
	if len(java) < 25 {
		t.Fatalf("Java editor fields = %d, want at least 25", len(java))
	}
	bedrock := EditorFields(Bedrock, "1.21.0.3", map[string]string{})
	if len(bedrock) < 30 {
		t.Fatalf("Bedrock editor fields = %d, want gaps filled (>=30)", len(bedrock))
	}
	seen := map[string]bool{}
	for _, f := range java {
		if seen[f.Key] {
			t.Fatalf("duplicate Java field %s", f.Key)
		}
		seen[f.Key] = true
	}
	for _, key := range []string{"level-seed", "level-type", "generator-settings", "hardcore", "spawn-protection", "enforce-whitelist", "allow-flight", "op-permission-level"} {
		if !seen[key] {
			t.Errorf("Java editor missing %s", key)
		}
	}
}

func TestEditorFieldRoundTripAndInvalidRejected(t *testing.T) {
	valid := []struct{ id, key, value, version string }{
		{VanillaJava, "level-seed", "12345", "1.21.8"},
		{VanillaJava, "level-type", "minecraft:flat", "1.21.8"},
		{VanillaJava, "level-type", "FLAT", "1.16.5"},
		{VanillaJava, "generator-settings", `{"layers":[]}`, "1.21.8"},
		{VanillaJava, "hardcore", "true", "1.21.8"},
		{VanillaJava, "spawn-protection", "16", "1.21.8"},
		{VanillaJava, "max-world-size", "29999984", "1.21.8"},
		{VanillaJava, "network-compression-threshold", "-1", "1.21.8"},
		{VanillaJava, "accepts-transfers", "true", "1.21.8"},
		{VanillaJava, "region-file-compression", "lz4", "1.21.8"},
		{Bedrock, "compression-threshold", "1", "1.21.0.3"},
		{Bedrock, "compression-algorithm", "snappy", "1.21.0.3"},
		{Bedrock, "server-authoritative-movement", "server-auth-with-rewind", "1.21.0.3"},
		{Bedrock, "player-movement-distance-threshold", "0.3", "1.21.0.3"},
		{Bedrock, "chat-restriction", "dropped", "1.21.0.3"},
		{Bedrock, "disable-persona", "true", "1.21.0.3"},
	}
	for _, c := range valid {
		if err := ValidateEditorPropertyForVersion(c.id, c.key, c.value, true, c.version, map[string]string{}); err != nil {
			t.Errorf("valid %s %s=%s rejected: %v", c.id, c.key, c.value, err)
		}
	}
	invalid := []struct{ id, key, value, version string }{
		{VanillaJava, "level-type", "minecraft:flat", "1.16.5"},
		{VanillaJava, "level-type", "FLAT", "1.21.8"},
		{VanillaJava, "level-type", "banana", "1.21.8"},
		{VanillaJava, "generator-settings", "not json", "1.21.8"},
		{VanillaJava, "hardcore", "yes", "1.21.8"},
		{VanillaJava, "spawn-protection", "-1", "1.21.8"},
		{VanillaJava, "max-world-size", "0", "1.21.8"},
		{VanillaJava, "op-permission-level", "5", "1.21.8"},
		{VanillaJava, "accepts-transfers", "true", "1.20.1"},
		{VanillaJava, "region-file-compression", "lz4", "1.20.1"},
		{VanillaJava, "level-type", "minecraft:flat", ""},
		{Bedrock, "hardcore", "true", "1.21.0.3"},
		{Bedrock, "compression-algorithm", "gzip", "1.21.0.3"},
		{Bedrock, "player-movement-distance-threshold", "-1", "1.21.0.3"},
		{Bedrock, "chat-restriction", "banana", "1.21.0.3"},
		{VanillaJava, "compression-threshold", "1", "1.21.8"},
	}
	for _, c := range invalid {
		if err := ValidateEditorPropertyForVersion(c.id, c.key, c.value, true, c.version, map[string]string{}); err == nil {
			t.Errorf("invalid %s %s=%s (%s) accepted", c.id, c.key, c.value, c.version)
		}
	}
	// A key already present in the shipped file is evidence of support
	// even when the version is unknown.
	if err := ValidateEditorPropertyForVersion(VanillaJava, "accepts-transfers", "false", true, "",
		map[string]string{"accepts-transfers": "true"}); err != nil {
		t.Errorf("present key with unknown version rejected: %v", err)
	}
}

func TestWorldExistsAndLockedKeys(t *testing.T) {
	dir := t.TempDir()
	if WorldExists(dir, VanillaJava, map[string]string{"level-name": "world"}) {
		t.Fatal("world reported before creation")
	}
	if err := os.MkdirAll(filepath.Join(dir, "world"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "world", "level.dat"), []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	if !WorldExists(dir, VanillaJava, map[string]string{"level-name": "world"}) {
		t.Fatal("Java world not detected")
	}
	bed := t.TempDir()
	if err := os.MkdirAll(filepath.Join(bed, "worlds", "Bedrock level"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bed, "worlds", "Bedrock level", "level.dat"), []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	if !WorldExists(bed, Bedrock, map[string]string{"level-name": "Bedrock level"}) {
		t.Fatal("Bedrock world not detected")
	}
	for _, key := range []string{"level-name", "level-seed", "level-type", "generator-settings", "hardcore"} {
		found := false
		for _, locked := range LockedEditorKeys(VanillaJava) {
			found = found || locked == key
		}
		if !found {
			t.Errorf("Java locked keys missing %s", key)
		}
	}
}

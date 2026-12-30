package minecraft

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func writeJar(t *testing.T, root string, files map[string]string) {
	t.Helper()
	out, err := os.Create(filepath.Join(root, "server.jar"))
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDetectVanillaVersionImported(t *testing.T) {
	root := t.TempDir()
	if got := DetectVanillaVersion(root); got.Confidence != ConfidenceUnknown {
		t.Fatalf("missing jar = %+v", got)
	}
	writeJar(t, root, map[string]string{"version.json": `{"id":"1.21.8"}`})
	got := DetectVanillaVersion(root)
	if got.Version != "1.21.8" || got.Confidence != ConfidenceConfirmed {
		t.Fatalf("version.json = %+v", got)
	}
	root2 := t.TempDir()
	writeJar(t, root2, map[string]string{"META-INF/versions.list": "hash\t26.1\tserver.jar\n"})
	if got := DetectVanillaVersion(root2); got.Version != "26.1" || got.Confidence != ConfidenceConfirmed {
		t.Fatalf("versions.list = %+v", got)
	}
}

func TestDetectBedrockVersionImported(t *testing.T) {
	root := t.TempDir()
	if got := DetectBedrockVersion(root); got.Confidence != ConfidenceUnknown {
		t.Fatalf("empty = %+v", got)
	}
	for _, dir := range []string{"behavior_packs/vanilla", "behavior_packs/vanilla_1.21.80", "behavior_packs/vanilla_1.26.51", "behavior_packs/custom_9.9.9"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got := DetectBedrockVersion(root)
	if got.Version != "1.26.51" || got.Confidence != ConfidenceInferred {
		t.Fatalf("pack layer = %+v (must stay inferred, never confirmed)", got)
	}
	root2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root2, "behavior_packs/vanilla"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"header":{"min_engine_version":[1,21,80]}}`
	if err := os.WriteFile(filepath.Join(root2, "behavior_packs/vanilla/manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := DetectBedrockVersion(root2); got.Version != "1.21.80" || got.Confidence != ConfidenceInferred {
		t.Fatalf("manifest floor = %+v", got)
	}
}

func TestModpackConfidenceTriState(t *testing.T) {
	root := t.TempDir()
	// No evidence: unknown, never guessed.
	if pack := DetectModpackMetadata(root, "run.sh", "forge"); pack.Confidence != ConfidenceUnknown || pack.MinecraftVersion != "" {
		t.Fatalf("empty pack = %+v", pack)
	}
	// Literal assignment: confirmed.
	if err := os.WriteFile(filepath.Join(root, "variables.txt"), []byte("MINECRAFT_VERSION=1.20.1\nFORGE_VERSION=47.2.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if pack := DetectModpackMetadata(root, "run.sh", "forge"); pack.MinecraftVersion != "1.20.1" || pack.Confidence != ConfidenceConfirmed {
		t.Fatalf("variables pack = %+v", pack)
	}
	// NeoForge-derived Minecraft version: inferred only.
	root2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(root2, "variables.txt"), []byte("NEOFORGE_VERSION=21.1.228\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if pack := DetectModpackMetadata(root2, "run.sh", "neoforge"); pack.MinecraftVersion != "1.21.1" || pack.Confidence != ConfidenceInferred {
		t.Fatalf("neoforge-derived = %+v", pack)
	}
}

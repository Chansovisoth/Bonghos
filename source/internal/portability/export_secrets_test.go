package portability

import (
	"archive/tar"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func exportEntries(t *testing.T, archive string) (map[string]string, Manifest) {
	t.Helper()
	f, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := zstd.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	entries := map[string]string{}
	var manifest Manifest
	tr := tar.NewReader(zr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		entries[hdr.Name] = string(data)
		if hdr.Name == "bonghos-manifest.json" {
			if err := json.Unmarshal(data, &manifest); err != nil {
				t.Fatal(err)
			}
		}
	}
	return entries, manifest
}

// B4: a default (no-secrets) export must not embed backup archives
// verbatim while claiming includes_secrets=false. Backups enter an
// export only with the explicit secrets opt-in.
func TestExportBackupsRequireSecretsOptIn(t *testing.T) {
	home := t.TempDir()
	for path, body := range map[string]string{
		"backups/scope/world.tar.zst":               "archive-with-fixture-secret",
		"backups/scope/metadata/world.tar.zst.json": `{"secret_bearing":true}`,
		"servers/scope/world/level.dat":             "overworld",
		"system/config/bonghos.toml":                "name = \"fixture\"\n",
	} {
		full := filepath.Join(home, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(t.TempDir(), "export.tar.zst")
	if _, err := Export(home, ExportOptions{Scope: ScopeComplete, Output: out, Version: "test"}); err != nil {
		t.Fatal(err)
	}
	entries, manifest := exportEntries(t, out)
	if manifest.IncludesSecrets {
		t.Error("default export claims includes_secrets")
	}
	if manifest.IncludesBackups {
		t.Error("default export claims includes_backups while backups are withheld")
	}
	for name, body := range entries {
		if strings.HasPrefix(name, "bonghos/backups/") {
			t.Errorf("default export embeds backup entry %s", name)
		}
		if strings.Contains(body, "archive-with-fixture-secret") {
			t.Errorf("default export embeds backup archive content in %s", name)
		}
	}
	if _, ok := entries["bonghos/servers/scope/world/level.dat"]; !ok {
		t.Error("default complete export lost the server world")
	}

	out2 := filepath.Join(t.TempDir(), "export-secrets.tar.zst")
	if _, err := Export(home, ExportOptions{Scope: ScopeComplete, IncludeSecrets: true,
		Output: out2, Version: "test"}); err != nil {
		t.Fatal(err)
	}
	entries, manifest = exportEntries(t, out2)
	if !manifest.IncludesSecrets || !manifest.IncludesBackups {
		t.Errorf("secrets export manifest = %+v, want secrets+backups", manifest)
	}
	if _, ok := entries["bonghos/backups/scope/world.tar.zst"]; !ok {
		t.Error("secrets export should embed backups")
	}
}

// A previous secret-inclusive export saved under a custom name inside
// the home is an opaque tar archive: a later default export must not
// embed it. A backups-only export without the opt-in is an error.
func TestExportOmitsPriorArchiveAndBackupsScopeNeedsOptIn(t *testing.T) {
	home := t.TempDir()
	for path, body := range map[string]string{
		"my-move.tar.zst":               "prior-export-fixture-secret",
		"servers/scope/world/level.dat": "overworld",
		"system/config/bonghos.toml":    "name = \"fixture\"\n",
	} {
		full := filepath.Join(home, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(t.TempDir(), "export.tar.zst")
	if _, err := Export(home, ExportOptions{Scope: ScopeComplete, Output: out, Version: "test"}); err != nil {
		t.Fatal(err)
	}
	entries, _ := exportEntries(t, out)
	for name, body := range entries {
		if strings.Contains(body, "prior-export-fixture-secret") {
			t.Errorf("default export embeds prior archive in %s", name)
		}
	}
	if _, err := Export(home, ExportOptions{Scope: ScopeBackups,
		Output: filepath.Join(t.TempDir(), "b.tar.zst"), Version: "test"}); err == nil {
		t.Error("backups-only export without secrets opt-in should fail")
	}
}

// A prior export saved with no archive suffix is still zstd data and
// must not be embedded in a default export.
func TestExportOmitsRenamedPriorExport(t *testing.T) {
	home := t.TempDir()
	prior := filepath.Join(home, "move-bundle")
	if err := os.MkdirAll(filepath.Join(home, "system", "config"), 0o750); err != nil {
		t.Fatal(err)
	}
	// Real zstd magic followed by payload.
	data := append([]byte{0x28, 0xb5, 0x2f, 0xfd}, []byte("renamed-export-fixture-secret")...)
	if err := os.WriteFile(prior, data, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "system", "config", "bonghos.toml"),
		[]byte("name = \"fixture\"\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "export.tar.zst")
	if _, err := Export(home, ExportOptions{Scope: ScopeComplete, Output: out, Version: "test"}); err != nil {
		t.Fatal(err)
	}
	entries, _ := exportEntries(t, out)
	for name, body := range entries {
		if strings.Contains(body, "renamed-export-fixture-secret") {
			t.Errorf("default export embeds renamed prior export in %s", name)
		}
	}
}

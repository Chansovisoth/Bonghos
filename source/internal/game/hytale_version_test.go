package game

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestHytaleVersion(t *testing.T) {
	for _, path := range []string{"HytaleServer.jar", "Server/HytaleServer.jar"} {
		t.Run(path, func(t *testing.T) {
			root := t.TempDir()
			if got := HytaleVersion(root); got != "" {
				t.Fatalf("missing JAR: %q", got)
			}
			jarPath := filepath.Join(root, path)
			if err := os.MkdirAll(filepath.Dir(jarPath), 0o700); err != nil {
				t.Fatal(err)
			}
			file, err := os.Create(jarPath)
			if err != nil {
				t.Fatal(err)
			}
			jar := zip.NewWriter(file)
			manifest, err := jar.Create("META-INF/MANIFEST.MF")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(manifest, "Manifest-Version: 1.0\r\nImplementation-Version: 0.7.7\r\n\r\n"); err != nil {
				t.Fatal(err)
			}
			if err := jar.Close(); err != nil {
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
			if got := HytaleVersion(root); got != "0.7.7" {
				t.Fatalf("version = %q", got)
			}
			if err := os.WriteFile(jarPath, []byte("not a jar"), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := HytaleVersion(root); got != "" {
				t.Fatalf("invalid JAR: %q", got)
			}
		})
	}
}

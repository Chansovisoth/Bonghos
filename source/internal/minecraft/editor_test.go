package minecraft

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMemoryBoundary(t *testing.T) {
	for _, v := range []string{"", "0M", "10", "+1g", " 1G", "1G ", "1.5G", "1\n2M", "2\rM", "1\"G", "2$G", "1T", "8589934592G", "999999999999999999999999M"} {
		if ValidateMemory(v, "8G", 0) == nil || ValidateMemory("1M", v, 0) == nil {
			t.Errorf("accepted %q", v)
		}
		if v == "" {
			continue
		}
		for _, in := range []string{"-Xms1G\n-Xmx4G\n", "JAVA_ARGS=\"-Xms1G -Xmx4G\"\n"} {
			if UpdateJVMArgFile(in, v, "6G") != in || UpdateJVMArgFile(in, "1G", v) != in {
				t.Errorf("changed %q", in)
			}
		}
	}
	for _, v := range []string{"1K", "8m", "2g", "8589934591G"} {
		if err := ValidateMemory(v, v, 0); err != nil {
			t.Fatal(err)
		}
	}
}
func TestPropertyLines(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "server.properties")
	if err := os.WriteFile(path, []byte("motd=original\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"bad\nline", "bad\r", "bad\x00"} {
		if WriteProperty(root, "motd", s) == nil || WriteProperty(root, s, "x") == nil {
			t.Fatal(s)
		}
	}
	for _, key := range []string{"", "bad=name", "bad name", "bad:name", "#comment"} {
		if WriteProperty(root, key, "x") == nil {
			t.Fatal(key)
		}
	}
	for _, value := range []string{"A=B", "bad\t", "bad\\"} {
		if err := WriteProperty(root, "motd", value); err != nil {
			t.Fatal(err)
		}
		props, err := ReadProperties(root)
		if err != nil || props["motd"] != value {
			t.Fatalf("motd %q read back as %q (%v)", value, props["motd"], err)
		}
	}
}

package minecraft

import (
	"math/rand"
	"strings"
	"testing"
)

func TestPropertiesJavaLosslessRoundTrip(t *testing.T) {
	input := "#Minecraft server properties\n" +
		"motd=Hello \\u00a7aWorld \\= fun\\: yes\n" +
		"server-port=25565\n" +
		"server-port=25566\n" +
		"level-name: my world\n" +
		"continued=first \\\n    second part\n" +
		"! bang comment\n" +
		"empty=\n" +
		"spaced   value with spaces\n"
	f := ParseProperties([]byte(input), EditionJava)
	if got := string(f.Bytes()); got != input {
		t.Fatalf("round trip changed bytes:\n%q\n%q", got, input)
	}
	m := f.Map()
	if m["motd"] != "Hello §aWorld = fun: yes" {
		t.Errorf("motd = %q", m["motd"])
	}
	if m["server-port"] != "25566" {
		t.Errorf("duplicate last-wins: %q", m["server-port"])
	}
	if m["level-name"] != "my world" || m["continued"] != "first second part" || m["spaced"] != "value with spaces" {
		t.Errorf("map = %v", m)
	}
	// Set touches only the effective duplicate; comments/MOTD preserved.
	if err := f.Set("server-port", "25570"); err != nil {
		t.Fatal(err)
	}
	out := string(f.Bytes())
	if !strings.Contains(out, "server-port=25565\nserver-port=25570\n") {
		t.Errorf("duplicates not preserved:\n%s", out)
	}
	if !strings.Contains(out, "#Minecraft server properties") || !strings.Contains(out, `motd=Hello \u00a7aWorld`) {
		t.Errorf("comment/MOTD changed:\n%s", out)
	}
	if err := f.Set("motd", "§cRed = fun: #tag \\ path"); err != nil {
		t.Fatal(err)
	}
	reparsed := ParseProperties(f.Bytes(), EditionJava)
	if v, _ := reparsed.Get("motd"); v != "§cRed = fun: #tag \\ path" {
		t.Errorf("encoded MOTD reparsed as %q", v)
	}
}

func TestPropertiesBedrockLiteralValues(t *testing.T) {
	// Differential: the same bytes mean different things per edition.
	input := "# Bedrock\nserver-name=C:\\servers\\bedrock\\\ntransport=nethernet\nmotd=Line\\nNotNewline\n"
	bedrock := ParseProperties([]byte(input), EditionBedrock)
	if got := string(bedrock.Bytes()); got != input {
		t.Fatalf("bedrock round trip changed bytes:\n%q", got)
	}
	if v, _ := bedrock.Get("server-name"); v != `C:\servers\bedrock\` {
		t.Errorf("bedrock trailing backslash must stay literal, got %q", v)
	}
	if v, _ := bedrock.Get("motd"); v != `Line\nNotNewline` {
		t.Errorf("bedrock escapes must stay literal, got %q", v)
	}
	java := ParseProperties([]byte(input), EditionJava)
	if v, _ := java.Get("motd"); v != "Line\nNotNewline" {
		t.Errorf("java escape decoding = %q", v)
	}
	if err := bedrock.Set("server-name", "Friends \\ Server"); err != nil {
		t.Fatal(err)
	}
	if v, _ := ParseProperties(bedrock.Bytes(), EditionBedrock).Get("server-name"); v != "Friends \\ Server" {
		t.Errorf("bedrock set/reparse = %q", v)
	}
	if err := bedrock.Set("server-name", "two\nlines"); err == nil {
		t.Error("bedrock newline value must be rejected")
	}
}

func TestPropertiesCRLFAndAppend(t *testing.T) {
	input := "a=1\r\n# note\r\nb=2"
	f := ParseProperties([]byte(input), EditionJava)
	if got := string(f.Bytes()); got != input {
		t.Fatalf("CRLF round trip: %q", got)
	}
	if err := f.Set("c", "3"); err != nil {
		t.Fatal(err)
	}
	if got := string(f.Bytes()); got != "a=1\r\n# note\r\nb=2\nc=3\n" {
		t.Fatalf("append = %q", got)
	}
}

// Fuzz-ish differential: random values survive Set+reparse in both
// editions, and untouched random files round-trip byte-for-byte.
func TestPropertiesFuzzishRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewSource(20261231))
	alphabet := []rune("abcXYZ019 =:#!\\§\t.-_/'\"")
	for i := 0; i < 500; i++ {
		var value strings.Builder
		for j := 0; j < rng.Intn(24); j++ {
			value.WriteRune(alphabet[rng.Intn(len(alphabet))])
		}
		v := strings.TrimSpace(value.String())
		for _, edition := range []Edition{EditionJava, EditionBedrock} {
			f := ParseProperties([]byte("# seed\nkey=old\nother=keep\n"), edition)
			if err := f.Set("key", v); err != nil {
				t.Fatalf("%s set %q: %v", edition, v, err)
			}
			got, ok := ParseProperties(f.Bytes(), edition).Get("key")
			want := v
			if edition == EditionBedrock {
				want = strings.TrimSpace(v)
			}
			if !ok || got != want {
				t.Fatalf("%s value %q reparsed as %q", edition, v, got)
			}
			if other, _ := ParseProperties(f.Bytes(), edition).Get("other"); other != "keep" {
				t.Fatalf("%s disturbed other key", edition)
			}
		}
	}
	for i := 0; i < 200; i++ {
		var file strings.Builder
		for j := 0; j < rng.Intn(12); j++ {
			switch rng.Intn(4) {
			case 0:
				file.WriteString("# comment " + strings.Repeat("x", rng.Intn(8)) + "\n")
			case 1:
				file.WriteString("\n")
			default:
				file.WriteString("key" + string(rune('a'+rng.Intn(4))) + "=value" + strings.Repeat("y", rng.Intn(6)) + "\n")
			}
		}
		for _, edition := range []Edition{EditionJava, EditionBedrock} {
			if got := string(ParseProperties([]byte(file.String()), edition).Bytes()); got != file.String() {
				t.Fatalf("%s random round trip changed bytes:\n%q\n%q", edition, file.String(), got)
			}
		}
	}
}

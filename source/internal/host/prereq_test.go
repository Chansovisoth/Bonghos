package host

import (
	"strings"
	"testing"
)

func TestEvaluatePrerequisites(t *testing.T) {
	exists := func(p string) bool { return strings.HasSuffix(p, "msvcr100.dll") }
	missing := EvaluatePrerequisites("terraria-vanilla", `C:\Windows`, exists)
	if len(missing) != 3 {
		t.Fatalf("missing = %+v", missing)
	}
	joined := ""
	for _, m := range missing {
		joined += m.Name + " " + m.Hint + "\n"
	}
	for _, want := range []string{"DirectX", "XNA", "microsoft.com"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %s", want, joined)
		}
	}
	if got := EvaluatePrerequisites("minecraft-bedrock-vanilla", `C:\Windows`, func(string) bool { return true }); len(got) != 0 {
		t.Fatalf("bedrock with runtime flagged: %+v", got)
	}
	if got := EvaluatePrerequisites("minecraft-bedrock-vanilla", `C:\Windows`, func(string) bool { return false }); len(got) != 1 ||
		!strings.Contains(got[0].Hint, "aka.ms/vs/17/release/vc_redist.x64.exe") {
		t.Fatalf("bedrock missing = %+v", got)
	}
}

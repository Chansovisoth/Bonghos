package host

import "path/filepath"

// Prerequisite is a missing Windows runtime a game server needs.
type Prerequisite struct {
	Name string
	Hint string
}

// EvaluatePrerequisites checks runtime files under the Windows directory.
// exists is injected so the rules are testable off Windows.
func EvaluatePrerequisites(profileID, windowsDir string, exists func(string) bool) []Prerequisite {
	var out []Prerequisite
	missing := func(name, hint string, paths ...string) {
		for _, p := range paths {
			if !exists(filepath.Join(windowsDir, p)) {
				out = append(out, Prerequisite{name, hint})
				return
			}
		}
	}
	switch profileID {
	case "terraria-vanilla":
		missing("Visual C++ 2010 SP1 Redistributable (x86)",
			"install from https://www.microsoft.com/en-us/download/details.aspx?id=26999",
			"SysWOW64/msvcr100.dll", "SysWOW64/msvcp100.dll")
		missing("DirectX End-User Runtimes (June 2010)",
			"install from https://www.microsoft.com/en-us/download/details.aspx?id=8109",
			"SysWOW64/d3dx9_41.dll", "SysWOW64/X3DAudio1_7.dll")
		missing("Microsoft XNA Framework Redistributable 4.0 Refresh",
			"install from https://www.microsoft.com/en-us/download/details.aspx?id=27598",
			"Microsoft.NET/assembly/GAC_32/Microsoft.Xna.Framework")
	case "minecraft-bedrock-vanilla":
		missing("Visual C++ Redistributable (x64)",
			"install from https://aka.ms/vs/17/release/vc_redist.x64.exe",
			"System32/vcruntime140.dll", "System32/msvcp140.dll")
	}
	return out
}

// Package game describes the differences between the dedicated servers Bonghos runs.
package game

import (
	"archive/zip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

const (
	ModdedJava  = "minecraft-java-modded"
	VanillaJava = "minecraft-java-vanilla"
	PaperJava   = "minecraft-java-paper"
	Bedrock     = "minecraft-bedrock-vanilla"
	Terraria    = "terraria-vanilla"
	Hytale      = "hytale"
)

type Profile struct {
	ID, Name                    string
	Java, MinecraftJava         bool
	Stop, Save, List, Broadcast string
}

func Profiles() []Profile {
	return []Profile{
		{ModdedJava, "Modded Minecraft Java", true, true, "stop", "save-all flush", "list", "say"},
		{VanillaJava, "Vanilla Minecraft Java", true, true, "stop", "save-all flush", "list", "say"},
		{PaperJava, "Paper Minecraft Java", true, true, "stop", "save-all flush", "list", "say"},
		{Bedrock, "Minecraft Bedrock", false, false, "stop", "", "list", "say"},
		{Terraria, "Terraria", false, false, "exit", "save", "playing", "say"},
		{Hytale, "Hytale", true, false, "stop", "world save --all --confirm", "", "say"},
	}
}

// Edition returns the server.properties dialect for this profile.
func (p Profile) Edition() minecraft.Edition {
	if p.ID == Bedrock {
		return minecraft.EditionBedrock
	}
	return minecraft.EditionJava
}

func Lookup(id string) (Profile, error) {
	if id == "" {
		id = ModdedJava
	}
	for _, p := range Profiles() {
		if p.ID == id {
			return p, nil
		}
	}
	return Profile{}, fmt.Errorf("unsupported server type %q", id)
}

func (p Profile) Ready(line string) bool {
	line = strings.ToLower(line)
	switch p.ID {
	case Bedrock:
		return strings.Contains(line, "server started.")
	case Terraria:
		return terrariaReady.MatchString(strings.TrimSpace(line))
	case Hytale:
		return strings.Contains(line, "hytale server booted")
	default:
		return strings.Contains(line, "done (") && strings.Contains(line, ")!")
	}
}

var discoveryLink = regexp.MustCompile(`(?i)(\bdiscovery\s+link\s+)\S+`)

// RedactConsoleLine removes credentials from echoed Hytale commands, even
// for operators. The server still receives the original command.
func (p Profile) RedactConsoleLine(line string) string {
	if p.ID == Terraria && strings.HasPrefix(strings.ToLower(strings.TrimPrefix(line, ": ")), "password:") {
		return "Password: [redacted]"
	}
	if p.ID == Hytale && discoveryLink.MatchString(line) {
		line = discoveryLink.ReplaceAllString(line, "${1}[redacted]")
	}
	// Every game: secret-classified key=value pairs never reach console
	// viewers, history, or logs.
	return security.RedactText(line)
}

// OperatorConsoleLine reports provider authorization material that should
// be visible only to operators who can authenticate the game.
func (p Profile) OperatorConsoleLine(line string) bool {
	if p.ID != Hytale {
		return false
	}
	line = strings.ToLower(line)
	if strings.Contains(line, "enter code:") {
		return true
	}
	return strings.Contains(line, "user_code=") &&
		(strings.Contains(line, "accounts.hytale.com/device") ||
			strings.Contains(line, "oauth.accounts.hytale.com/oauth2/device/verify"))
}

func (p Profile) Root(staging string) string {
	if p.ID == ModdedJava {
		return staging
	}
	entries, err := os.ReadDir(staging)
	if err != nil {
		return staging
	}
	if p.hasFiles(staging) {
		return staging
	}
	for _, entry := range entries {
		path := filepath.Join(staging, entry.Name())
		if entry.IsDir() && p.hasFiles(path) {
			return path
		}
	}
	return staging
}

func regular(dir, name string) (string, error) {
	return regularPath(dir, filepath.Join(dir, name))
}

func regularPath(dir, path string) (string, error) {
	full, err := security.EvalWithinRoot(dir, path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(full)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("expected a regular server file")
	}
	return full, nil
}

func hytaleJar(dir string) (string, error) {
	for _, name := range []string{"HytaleServer.jar", "Server/HytaleServer.jar"} {
		jar, err := regular(dir, name)
		if err == nil {
			return jar, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("cannot read %s: %w", name, err)
		}
	}
	return "", errors.New("HytaleServer.jar is missing. Use a complete Hytale server pack with Server/HytaleServer.jar and Assets.zip")
}

func hytaleFiles(dir string) (jar, assets string, err error) {
	jar, err = hytaleJar(dir)
	if err != nil {
		return "", "", err
	}
	assets, err = regular(dir, "Assets.zip")
	if errors.Is(err, os.ErrNotExist) {
		return "", "", errors.New("Assets.zip is missing. Use the Assets.zip from the same Hytale release as the server JAR")
	}
	if err != nil {
		return "", "", fmt.Errorf("cannot read Assets.zip: %w", err)
	}
	return jar, assets, nil
}

// ValidateHytaleInstall checks that the pack can be published or linked without
// creating state in the source directory.
func ValidateHytaleInstall(dir string) error {
	_, _, err := hytaleFiles(dir)
	return err
}

// RuntimeDirectory resolves the directory in which the game keeps writable
// state. An existing flat Hytale world or configuration keeps its location
// when upgrading a project started by an earlier Bonghos release.
func (p Profile) RuntimeDirectory(root string) string {
	if p.ID != Hytale {
		return root
	}
	jar, err := hytaleJar(root)
	if err != nil {
		return root
	}
	for _, name := range []string{"universe", "config.json", "auth.enc", "auth.key"} {
		if _, err := os.Lstat(filepath.Join(root, name)); err == nil {
			return root
		}
	}
	return filepath.Dir(jar)
}

// HytaleUniverseDirectory finds the active world and player saves in either
// the current nested pack or a legacy flat installation.
func HytaleUniverseDirectory(root string) (string, error) {
	profile := Profile{ID: Hytale}
	world := filepath.Join(profile.RuntimeDirectory(root), "universe")
	resolved, err := filepath.EvalSymlinks(world)
	if err != nil || resolved != world || !security.WithinRoot(root, world) {
		return "", errors.New("Hytale universe is missing or uses a symbolic link")
	}
	info, err := os.Lstat(world)
	if err != nil || !info.IsDir() {
		return "", errors.New("Hytale universe is not a directory")
	}
	return world, nil
}

func (p Profile) ConfigurationPath(root string) string {
	switch p.ID {
	case Terraria:
		return "serverconfig.txt"
	case Hytale:
		rel, _ := filepath.Rel(root, p.RuntimeDirectory(root))
		return filepath.ToSlash(filepath.Join(rel, "config.json"))
	default:
		return "server.properties"
	}
}

func (p Profile) hasFiles(dir string) bool {
	switch p.ID {
	case VanillaJava, PaperJava:
		_, err := regular(dir, "server.jar")
		return err == nil
	case Bedrock:
		_, err := regular(dir, BedrockBinary())
		return err == nil && checkPlatformFiles(p.ID, dir, runtime.GOOS) == nil
	case Terraria:
		_, err := terrariaExecutable(dir)
		return err == nil && checkPlatformFiles(p.ID, dir, runtime.GOOS) == nil
	case Hytale:
		return ValidateHytaleInstall(dir) == nil
	}
	return false
}

func terrariaExecutable(dir string) (string, error) {
	for _, name := range []string{TerrariaBinary(), DistributionFolder() + "/" + TerrariaBinary()} {
		if full, err := regular(dir, name); err == nil {
			return full, nil
		}
	}
	return "", errors.New("the Terraria dedicated server binary is missing")
}

type Launch struct {
	TerrariaConfig string `json:"-"`
	Dir            string
	Args           []string
	Env            []string
	Endpoints      []Endpoint
}

// StartupScript applies the same file-type rule as modpack discovery at
// selection and again at launch, including after a restore or project move.
func StartupScript(dir, name string) (string, error) {
	if !filepath.IsLocal(name) || !minecraft.StartupName(name) {
		return "", errors.New("select a compatible startup script inside the project")
	}
	path, err := filepath.EvalSymlinks(filepath.Join(dir, name))
	if err != nil {
		return "", err
	}
	if !minecraft.StartupName(path) {
		return "", errors.New("the startup script must resolve to a compatible script")
	}
	return regularPath(dir, path)
}

const runtimePath = "/usr/local/bin:/usr/bin:/bin"

// Environment starts clean so panel credentials and interpreter startup
// variables do not pass to a game. Env contains only profile-built overrides.
func (l Launch) Environment() []string {
	if runtime.GOOS == "windows" {
		env := []string{"PATH=" + filepath.Join(os.Getenv("SystemRoot"), "System32")}
		for _, key := range []string{"SystemRoot", "TEMP", "TMP", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "ProgramFiles", "COMSPEC", "PATHEXT"} {
			if value := os.Getenv(key); value != "" {
				env = append(env, key+"="+value)
			}
		}
		return append(env, l.Env...)
	}
	env := []string{"PATH=" + runtimePath, "TERM=xterm-256color", "LANG=C.UTF-8"}
	if home := os.Getenv("HOME"); filepath.IsAbs(home) {
		env = append(env, "HOME="+home)
	}
	return append(env, l.Env...)
}

// ConsoleCommand validates before trimming so controls cannot become valid
// input through normalization. The terminal adds its own single newline.
func ConsoleCommand(raw string) (string, error) {
	if len(raw) > 1024 || !utf8.ValidString(raw) || strings.IndexFunc(raw, unicode.IsControl) >= 0 ||
		strings.ContainsAny(raw, "\u2028\u2029") {
		return "", errors.New("command must be one line of at most 1024 bytes")
	}
	cmd := strings.TrimSpace(raw)
	if cmd == "" {
		return "", errors.New("empty command")
	}
	return cmd, nil
}

// CheckPrerequisites reports Windows runtimes the server needs at launch.
// It is separate from Launch, which only builds and validates the command:
// constructing a launch (imports, updates, tests) must not require runtimes
// that only matter when the server actually starts.
func (p Profile) CheckPrerequisites() error {
	missing := host.WindowsPrerequisites(p.ID)
	if len(missing) == 0 {
		return nil
	}
	parts := make([]string, len(missing))
	for i, m := range missing {
		parts[i] = m.Name + " (" + m.Hint + ")"
	}
	return fmt.Errorf("missing Windows runtime prerequisites: %s", strings.Join(parts, "; "))
}

// hytaleRequiredJava reads the class-file version of the installed server
// jar: Java 25 is class version 69, Java 27 is 71. The floor is 25, the
// current release requirement; unreadable jars keep that floor.
func hytaleRequiredJava(jar string) int {
	required := 25
	reader, err := zip.OpenReader(jar)
	if err != nil {
		return required
	}
	defer reader.Close()
	checked := 0
	for _, entry := range reader.File {
		if checked >= 512 {
			break
		}
		if !strings.HasSuffix(entry.Name, ".class") || strings.HasPrefix(entry.Name, "META-INF/") {
			continue
		}
		checked++
		rc, err := entry.Open()
		if err != nil {
			continue
		}
		var header [8]byte
		_, readErr := io.ReadFull(rc, header[:])
		rc.Close()
		if readErr != nil || binary.BigEndian.Uint32(header[:4]) != 0xCAFEBABE {
			continue
		}
		if major := int(binary.BigEndian.Uint16(header[6:8])) - 44; major > required {
			required = major
		}
	}
	return required
}

// hytaleEarlyPlugins reports whether earlyplugins/ holds any plugin file.
// Early plugins run before the server proper and are refused unless the
// launch accepts them explicitly, so only opt in when one is present.
func hytaleEarlyPlugins(runtimeDir string) bool {
	entries, err := os.ReadDir(filepath.Join(runtimeDir, "earlyplugins"))
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() && !strings.HasPrefix(entry.Name(), ".") {
			return true
		}
	}
	return false
}

func (p Profile) Launch(dir, script, java, min, max string) (Launch, error) {
	return p.LaunchForVersion(dir, script, java, min, max, "")
}

// LaunchForVersion additionally knows the detected/confirmed Minecraft
// version. For modded servers on Automatic Java, a known version maps
// to its exact required Java major (Forge 1.20.1 -> Java 17 even when
// Java 25 is also installed); an unknown version prompts for a manual
// selection instead of guessing the newest install. An explicit or
// imported Java selection is always preserved as-is.
func (p Profile) LaunchForVersion(dir, script, java, min, max, minecraftVersion string) (Launch, error) {
	if err := checkPlatformFiles(p.ID, dir, runtime.GOOS); err != nil {
		return Launch{}, err
	}
	var hytaleBinary, hytaleAssets string
	if p.ID == Hytale {
		var err error
		hytaleBinary, hytaleAssets, err = hytaleFiles(dir)
		if err != nil {
			return Launch{}, err
		}
	}
	javaPath := ""
	if p.Java {
		var err error
		if (p.ID == ModdedJava || p.ID == PaperJava) && (java == "" || java == "auto") {
			javaPath, err = minecraft.ResolveJavaForMinecraft(minecraftVersion)
		} else if p.ID == Hytale && (java == "" || java == "auto") {
			// Current builds need Java 25; Update 9 needs Java 27. Detect
			// the requirement from the installed jar instead of pinning a
			// version that a future build will outgrow.
			javaPath, err = minecraft.ResolveJavaAtLeast(hytaleRequiredJava(hytaleBinary))
		} else {
			javaPath, err = minecraft.ResolveJava(java)
			if err == nil && p.ID == Hytale {
				if major, known := minecraft.JavaInstallVersion(javaPath); known {
					if required := hytaleRequiredJava(hytaleBinary); major < required {
						err = fmt.Errorf("this Hytale build needs Java %d or newer; the selected runtime is Java %d", required, major)
					}
				}
			}
		}
		if err != nil {
			return Launch{}, err
		}
	}
	switch p.ID {
	case ModdedJava:
		if script == "" {
			return Launch{}, errors.New("no startup script selected for this project")
		}
		path, err := StartupScript(dir, script)
		if err != nil {
			return Launch{}, fmt.Errorf("startup script: %w", err)
		}
		if runtime.GOOS == "windows" {
			// cmd.exe receives only a checked pack filename in its own directory.
			base := filepath.Base(path)
			if strings.ContainsAny(base, "%!^&|<>()\x22\r\n") {
				return Launch{}, errors.New("rename the pack launcher to a simple filename")
			}
			system := filepath.Join(os.Getenv("SystemRoot"), "System32")
			return Launch{Dir: filepath.Dir(path), Args: []string{filepath.Join(system, "cmd.exe"), "/d", "/s", "/c", base}, Env: []string{"JAVA=" + javaPath, "JAVA_HOME=" + filepath.Dir(filepath.Dir(javaPath)), "PATH=" + filepath.Dir(javaPath) + ";" + system}}, nil
		}
		return Launch{Args: []string{"/bin/bash", "--noprofile", "--norc", "--", path}, Env: []string{
			"JAVA=" + javaPath, "JAVA_HOME=" + filepath.Dir(filepath.Dir(javaPath)),
			"PATH=" + filepath.Dir(javaPath) + ":" + runtimePath,
		}}, nil
	case VanillaJava, PaperJava, Hytale:
		jar := hytaleBinary
		if p.ID == VanillaJava || p.ID == PaperJava {
			var err error
			jar, err = regular(dir, "server.jar")
			if err != nil {
				return Launch{}, fmt.Errorf("server.jar: %w", err)
			}
		}
		args := []string{javaPath}
		if min != "" {
			args = append(args, "-Xms"+min)
		}
		if max != "" {
			args = append(args, "-Xmx"+max)
		}
		if p.ID == Hytale {
			// Official launch uses the shipped AOT cache for faster boot.
			if aot, err := regularPath(dir, filepath.Join(filepath.Dir(jar), "HytaleServer.aot")); err == nil {
				args = append(args, "-XX:AOTCache="+aot)
			}
		}
		args = append(args, "-jar", jar)
		var endpoints []Endpoint
		if p.ID == VanillaJava || p.ID == PaperJava {
			args = append(args, "nogui")
		} else {
			var err error
			endpoints, err = p.Endpoints(dir)
			if err != nil {
				return Launch{}, err
			}
			bind := net.JoinHostPort(endpoints[0].Address, strconv.Itoa(endpoints[0].Port))
			args = append(args, "--assets", hytaleAssets, "--bind", bind)
			if hytaleEarlyPlugins(p.RuntimeDirectory(dir)) {
				args = append(args, "--accept-early-plugins")
			}
		}
		return Launch{Dir: p.RuntimeDirectory(dir), Args: args, Endpoints: endpoints}, nil
	case Bedrock:
		if runtime.GOARCH != "amd64" {
			return Launch{}, errors.New("the supported Bedrock distribution requires x86-64")
		}
		bin, err := regular(dir, BedrockBinary())
		if err != nil {
			return Launch{}, err
		}
		if runtime.GOOS == "windows" {
			return Launch{Args: []string{bin}}, nil
		}
		return Launch{Args: []string{bin}, Env: []string{"LD_LIBRARY_PATH=" + dir}}, nil
	case Terraria:
		if runtime.GOARCH != "amd64" {
			return Launch{}, errors.New("the supported Terraria distribution requires x86-64")
		}
		return p.terrariaLaunch(dir)
	}
	return Launch{}, errors.New("unsupported launch type")
}

func ReadSettings(dir string, p Profile) (map[string]string, error) {
	name := "serverconfig.txt"
	switch p.ID {
	case Terraria:
	case Hytale:
		name = "hytale-network.properties"
	default:
		return minecraft.ReadPropertiesEdition(dir, p.Edition())
	}
	data, err := security.ReadRegular(dir, name, 2<<20)
	out := map[string]string{}
	if err != nil {
		return out, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		key, value, ok := strings.Cut(line, "=")
		if ok && !strings.HasPrefix(line, "#") {
			if p.ID == Terraria {
				key = strings.ToLower(strings.TrimPrefix(key, "\ufeff"))
			}
			out[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	return out, nil
}

// Endpoint is one listener. Address/Port are the bind side players
// ultimately reach through forwarding; AdvertisedAddress/AdvertisedPort
// are what clients are told to connect to (Bedrock server-public-ip),
// which differs behind NAT. Role is bind, advertised or discovery.
// Advertised values are never used for local conflict checks.
type Endpoint struct {
	Protocol          string `json:"protocol"`
	Address           string `json:"address"`
	Port              int    `json:"port"`
	EndPort           int    `json:"end_port,omitempty"`
	Role              string `json:"role,omitempty"`
	AdvertisedAddress string `json:"advertised_address,omitempty"`
	AdvertisedPort    int    `json:"advertised_port,omitempty"`
}

func (p Profile) Endpoints(dir string) ([]Endpoint, error) {
	props, err := ReadSettings(dir, p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return p.EndpointsFromSettings(props)
}

// EndpointsFromSettings validates endpoints from an already-read settings
// snapshot, so launch decisions and endpoint checks cannot disagree if
// the file changes or becomes unreadable between reads.
func (p Profile) EndpointsFromSettings(props map[string]string) ([]Endpoint, error) {
	var err error
	var result []Endpoint
	add := func(protocol, address, key string, fallback int) error {
		port := fallback
		if val := props[key]; val != "" {
			port, err = strconv.Atoi(val)
			if err != nil || port < 1 || port > 65535 {
				return fmt.Errorf("%s must be a port between 1 and 65535", key)
			}
		}
		if address != "" && net.ParseIP(address) == nil {
			return fmt.Errorf("invalid bind address %q", address)
		}
		result = append(result, Endpoint{Protocol: protocol, Address: address, Port: port})
		return nil
	}
	switch p.ID {
	case Bedrock:
		transport := strings.ToLower(strings.TrimSpace(props["transport"]))
		lanVisible := !strings.EqualFold(props["enable-lan-visibility"], "false")
		if transport == "nethernet" {
			bind := props["server-ip"]
			if err := add("tcp", bind, "server-port", 19132); err != nil {
				return nil, err
			}
			if setting := strings.TrimSpace(props["server-udp-ports"]); setting != "" {
				low, high, err := netherNetPorts(setting)
				if err != nil {
					return nil, fmt.Errorf("server-udp-ports: %w", err)
				}
				udp := Endpoint{Protocol: "udp", Address: bind, Port: low}
				if high > low {
					udp.EndPort = high
				}
				result = append(result, udp)
			}
			// Unset server-udp-ports stays unknown (version-dependent
			// default); it is not pinned or invented here.
			if lanVisible {
				result = append(result, Endpoint{Protocol: "udp", Address: "0.0.0.0", Port: 7551})
			}
			return applyAdvertised(props, result)
		}
		if transport == "" {
			// Unknown transport is not assumed to be RakNet. Reserve
			// the deduplicated union of both possible listener sets
			// (NetherNet TCP signaling + UDP range, RakNet UDP/UDPv6
			// + LAN defaults, discovery) so port conflicts are caught
			// either way without rewriting config.
			bind := props["server-ip"]
			seen := map[string]bool{}
			addOnce := func(protocol, address, key string, fallback int) error {
				before := len(result)
				if err := add(protocol, address, key, fallback); err != nil {
					return err
				}
				e := result[before]
				id := e.Protocol + "/" + e.Address + "/" + strconv.Itoa(e.Port)
				if seen[id] {
					result = result[:before]
				} else {
					seen[id] = true
				}
				return nil
			}
			if err := addOnce("tcp", bind, "server-port", 19132); err != nil {
				return nil, err
			}
			if err := addOnce("udp", bind, "server-port", 19132); err != nil {
				return nil, err
			}
			if err := addOnce("udp", "::", "server-portv6", 19133); err != nil {
				return nil, err
			}
			if setting := strings.TrimSpace(props["server-udp-ports"]); setting != "" {
				low, high, err := netherNetPorts(setting)
				if err != nil {
					return nil, fmt.Errorf("server-udp-ports: %w", err)
				}
				udp := Endpoint{Protocol: "udp", Address: bind, Port: low}
				if high > low {
					udp.EndPort = high
				}
				id := "udp/" + bind + "/" + strconv.Itoa(low) + "-" + strconv.Itoa(high)
				if !seen[id] {
					seen[id] = true
					result = append(result, udp)
				}
			}
			if lanVisible {
				for _, e := range []Endpoint{
					{Protocol: "udp", Address: "0.0.0.0", Port: 19132},
					{Protocol: "udp", Address: "::", Port: 19133},
					{Protocol: "udp", Address: "0.0.0.0", Port: 7551},
				} {
					id := e.Protocol + "/" + e.Address + "/" + strconv.Itoa(e.Port)
					if !seen[id] {
						seen[id] = true
						result = append(result, e)
					}
				}
			}
			return applyAdvertised(props, result)
		}
		if transport != "raknet" {
			// An unrecognised transport value is unknown, never
			// silently RakNet: guessing the listener set would
			// reserve the wrong ports and misreport reachability.
			return nil, fmt.Errorf("unknown Bedrock transport %q in server.properties; set transport to nethernet or raknet, or remove it to preserve the server default", transport)
		}
		// Explicit RakNet.
		if err = add("udp", "0.0.0.0", "server-port", 19132); err != nil {
			return nil, err
		}
		if err = add("udp", "::", "server-portv6", 19133); err != nil {
			return nil, err
		}
		if lanVisible {
			if result[0].Port != 19132 {
				result = append(result, Endpoint{Protocol: "udp", Address: "0.0.0.0", Port: 19132})
			}
			if result[1].Port != 19133 {
				result = append(result, Endpoint{Protocol: "udp", Address: "::", Port: 19133})
			}
		}
	case Terraria:
		err = add("tcp", props["ip"], "port", 7777)
	case Hytale:
		err = add("udp", props["bind-address"], "port", 5520)
	default:
		if err = add("tcp", props["server-ip"], "server-port", 25565); err != nil {
			return nil, err
		}
		if props["enable-query"] == "true" {
			if err = add("udp", props["server-ip"], "query.port", 25565); err != nil {
				return nil, err
			}
		}
		if props["enable-rcon"] == "true" {
			err = add("tcp", props["server-ip"], "rcon.port", 25575)
		}
	}
	if p.ID == Bedrock && err == nil {
		return applyAdvertised(props, result)
	}
	return result, err
}

// applyAdvertised fills the advertised side of Bedrock endpoints from
// server-public-ip. Bind fields are untouched; discovery (7551) is
// never advertised.
func applyAdvertised(props map[string]string, result []Endpoint) ([]Endpoint, error) {
	advertised := strings.TrimSpace(props["server-public-ip"])
	if advertised == "" {
		return result, nil
	}
	host, port := advertised, 0
	if h, portText, splitErr := net.SplitHostPort(advertised); splitErr == nil {
		host = h
		parsed, err := strconv.Atoi(portText)
		if err != nil || parsed < 1 || parsed > 65535 {
			return nil, fmt.Errorf("server-public-ip port must be between 1 and 65535")
		}
		port = parsed
	}
	for i := range result {
		if result[i].Port == 7551 && result[i].Protocol == "udp" {
			result[i].Role = "discovery"
			continue
		}
		result[i].Role = "bind"
		result[i].AdvertisedAddress = host
		if port != 0 {
			result[i].AdvertisedPort = port
		} else {
			result[i].AdvertisedPort = result[i].Port
		}
	}
	return result, nil
}

// Prepare checks installed artifacts and enables execution of known native
// binaries. The game runs later under the supervisor.
// ValidateInstall checks that dir holds this profile's server files
// without writing anything, so staged imports can be rejected before
// they are published into a project.
func (p Profile) ValidateInstall(dir string) error {
	// Name a wrong-platform package explicitly. hasFiles folds this into
	// a plain "missing" result, which sent copy/move imports hunting for
	// files that were present but built for the other OS.
	if err := checkPlatformFiles(p.ID, dir, runtime.GOOS); err != nil {
		return err
	}
	if p.ID == Hytale {
		return ValidateHytaleInstall(dir)
	}
	if p.ID == ModdedJava {
		return nil
	}
	if !p.hasFiles(dir) {
		if root := p.Root(dir); root != dir {
			return fmt.Errorf("%s server files are in the %q subfolder; import that folder instead",
				p.Name, filepath.Base(root))
		}
		return fmt.Errorf("%s server files are missing from the import", p.Name)
	}
	return nil
}

func (p Profile) Prepare(dir string) error {
	if err := p.ValidateInstall(dir); err != nil {
		return err
	}
	var executable string
	var err error
	switch p.ID {
	case Terraria:
		if err := prepareTerraria(dir); err != nil {
			return err
		}
		executable, err = terrariaExecutable(dir)
	case Bedrock:
		executable, err = regular(dir, BedrockBinary())
	case Hytale:
		if err := os.MkdirAll(filepath.Join(p.RuntimeDirectory(dir), "mods"), 0o750); err != nil {
			return fmt.Errorf("create Hytale mods directory: %w", err)
		}
		path := filepath.Join(dir, "hytale-network.properties")
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
		if errors.Is(err, os.ErrExist) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = file.WriteString("port=5520\nbind-address=0.0.0.0\n")
		return errors.Join(err, file.Close())
	case PaperJava:
		// Plugins are plain jars in plugins/; Paper YAML config is
		// edited through Files, not a bespoke YAML editor.
		if err := os.MkdirAll(filepath.Join(dir, "plugins"), 0o750); err != nil {
			return fmt.Errorf("create Paper plugins directory: %w", err)
		}
		return nil
	default:
		return nil
	}
	if err != nil {
		return err
	}
	return os.Chmod(executable, 0o750)
}

func (e Endpoint) LastPort() int {
	if e.EndPort > e.Port {
		return e.EndPort
	}
	return e.Port
}

func netherNetPorts(setting string) (int, int, error) {
	invalid := errors.New("expected a UDP port or range, optionally with a public-to-local mapping")
	if strings.HasPrefix(setting, "[") {
		address, tail, ok := strings.Cut(setting, "]:")
		if !ok || net.ParseIP(address[1:]) == nil || !strings.Contains(tail, ":") {
			return 0, 0, invalid
		}
		setting = tail
	}
	parts := strings.Split(setting, ":")
	if len(parts) == 3 && net.ParseIP(parts[0]) != nil {
		parts = parts[1:]
	}
	if len(parts) > 2 {
		return 0, 0, invalid
	}
	parse := func(value string) (int, int, error) {
		low, high, ranged := strings.Cut(value, "-")
		first, err := strconv.Atoi(low)
		if err != nil || first < 1 || first > 65535 {
			return 0, 0, invalid
		}
		if !ranged {
			return first, first, nil
		}
		last, err := strconv.Atoi(high)
		if err != nil || last < first || last > 65535 {
			return 0, 0, invalid
		}
		return first, last, nil
	}
	start, end, err := parse(parts[len(parts)-1])
	if err != nil {
		return 0, 0, err
	}
	if len(parts) == 2 {
		publicStart, publicEnd, err := parse(parts[0])
		if err != nil || publicEnd-publicStart != end-start {
			return 0, 0, invalid
		}
	}
	return start, end, nil
}

func (p Profile) SupportsNotification(event string) bool {
	switch event {
	case "server_started", "server_stopped":
		return true
	case "player_joined", "player_left":
		return p.MinecraftJava || p.ID == Hytale || p.ID == Terraria
	default:
		return false
	}
}

func (p Profile) NotificationEvents() []string {
	events := make([]string, 0, 4)
	for _, event := range []string{"server_started", "server_stopped", "player_joined", "player_left"} {
		if p.SupportsNotification(event) {
			events = append(events, event)
		}
	}
	return events
}

func BedrockBinary() string {
	if runtime.GOOS == "windows" {
		return "bedrock_server.exe"
	}
	return "bedrock_server"
}
func TerrariaBinary() string {
	if runtime.GOOS == "windows" {
		return "TerrariaServer.exe"
	}
	return "TerrariaServer.bin.x86_64"
}
func DistributionFolder() string {
	if runtime.GOOS == "windows" {
		return "Windows"
	}
	return "Linux"
}

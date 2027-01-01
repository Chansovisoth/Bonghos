package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/playit"
	"github.com/Chansovisoth/Bonghos/internal/security"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

var errStorageUnavailable = errors.New("server storage unavailable")

func (a *App) checkStorage(inst *instance.Instance) error { return CheckStorage(a.Home, inst) }

// protectInternalStorage rejects both protected paths and ancestors that
// would absorb private panel state or backups into a managed game directory.
func protectInternalStorage(home, path string) error {
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	for _, relative := range []string{config.DirSystem, config.DirBackups, "installer"} {
		protected, err := canonicalPathAllowMissing(filepath.Join(home, relative))
		if err != nil {
			return err
		}
		if security.WithinRoot(protected, path) || security.WithinRoot(path, protected) {
			return errors.New("directory overlaps private Bonghos storage")
		}
	}
	return nil
}

// validateCustomServerDirectory accepts a new, absolute server directory on
// the host. Its parent must already exist; the destination itself must not.
// Canonicalizing the parent prevents symlinks from bypassing storage and
// server-overlap checks.
func (a *App) validateCustomServerDirectory(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", nil
	}
	if len(path) > 4096 || strings.ContainsAny(path, "\x00\r\n") || !filepath.IsAbs(path) {
		return "", errors.New("enter an absolute server path on the Bonghos host")
	}
	path = filepath.Clean(path)
	parent, name := filepath.Dir(path), filepath.Base(path)
	if name == "." || name == string(filepath.Separator) || parent == path {
		return "", errors.New("choose a server folder inside an existing parent directory")
	}
	resolvedParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", errors.New("the parent folder must already exist on the Bonghos host")
	}
	info, err := os.Stat(resolvedParent)
	if err != nil || !info.IsDir() {
		return "", errors.New("the parent path must be a folder on the Bonghos host")
	}
	destination := filepath.Join(resolvedParent, name)
	if _, err := os.Lstat(destination); err == nil {
		return "", errors.New("the server path already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	for _, relative := range []string{config.DirSystem, config.DirBackups, "installer"} {
		protected, err := canonicalPathAllowMissing(filepath.Join(a.Home, relative))
		if err != nil {
			return "", err
		}
		if security.WithinRoot(protected, destination) || security.WithinRoot(destination, protected) {
			return "", errors.New("server path overlaps private Bonghos storage")
		}
	}

	rows, err := a.DB.Query(`SELECT server_directory, external_directory FROM instances`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var registered string
		var external int
		if err := rows.Scan(&registered, &external); err != nil {
			return "", err
		}
		if external == 0 {
			registered = filepath.Join(a.Home, registered)
		}
		registered, err = canonicalPathAllowMissing(registered)
		if err != nil {
			return "", err
		}
		if security.WithinRoot(registered, destination) || security.WithinRoot(destination, registered) {
			return "", errors.New("server path overlaps another registered server")
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return destination, nil
}

// canonicalPathAllowMissing resolves existing symlinks in the longest
// existing prefix, then appends any missing components unchanged.
func canonicalPathAllowMissing(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	current := abs
	var missing []string
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			for i := len(missing) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, missing[i])
			}
			return filepath.Clean(resolved), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", err
		}
		missing = append(missing, filepath.Base(current))
		current = parent
	}
}

// lockOffline excludes a supervisor startup or an automatic game restart.
// It also registers the caller as an active offline workflow, so
// panel lifecycle admission (restart/shutdown) can see backup,
// restore, reset and every other offline holder instead of exiting
// mid-work, and new offline work is refused once a transition is
// pending.
func (a *App) lockOffline(id int64) (func(), error) {
	workflow, err := a.registerWorkflow()
	if err != nil {
		return nil, err
	}
	release, err := operations.RuntimeLock(a.Home, id, ".supervisor.lock")
	if err != nil {
		workflow()
		return nil, fmt.Errorf("server must be stopped for this operation: %w", err)
	}
	if a.RunnerFor(id).Online() {
		release()
		workflow()
		return nil, errors.New("server must be stopped for this operation")
	}
	return func() {
		release()
		workflow()
	}, nil
}

// lockOfflineRecovery is lockOffline for startup journal recovery:
// see registerWorkflowRecovery for why a busy lifecycle lease (the
// Windows updater health-checking this candidate) must not block it.
func (a *App) lockOfflineRecovery(id int64) (func(), error) {
	workflow, err := a.registerWorkflowRecovery()
	if err != nil {
		return nil, err
	}
	release, err := operations.RuntimeLock(a.Home, id, ".supervisor.lock")
	if err != nil {
		workflow()
		return nil, fmt.Errorf("server must be stopped for this operation: %w", err)
	}
	if a.RunnerFor(id).Online() {
		release()
		workflow()
		return nil, errors.New("server must be stopped for this operation")
	}
	return func() {
		release()
		workflow()
	}, nil
}

func (a *App) lockImportSource(dir, mode string) (func(), error) {
	if err := protectInternalStorage(a.Home, dir); err != nil {
		return nil, err
	}
	servers, err := a.Instances.List()
	if err != nil {
		return nil, err
	}
	var locks []func()
	release := func() {
		for _, unlock := range locks {
			unlock()
		}
	}
	for _, server := range servers {
		registered, err := filepath.EvalSymlinks(server.AbsoluteDir(a.Home))
		if err != nil || !(security.WithinRoot(registered, dir) || security.WithinRoot(dir, registered)) {
			continue
		}
		if mode != "copy" {
			release()
			return nil, fmt.Errorf("directory overlaps an existing server (ID %d)", server.ID)
		}
		unlock, err := operations.WaitServerLock(context.Background(), a.Home, server.ID)
		if err != nil {
			release()
			return nil, err
		}
		locks = append(locks, unlock)
		offline, err := a.lockOffline(server.ID)
		if err != nil {
			release()
			return nil, fmt.Errorf("cannot copy server %d: %w", server.ID, err)
		}
		locks = append(locks, offline)
	}
	return release, nil
}

func CheckStorage(home string, inst *instance.Instance) error {
	dir := inst.AbsoluteDir(home)
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		return fmt.Errorf("%w: %s", errStorageUnavailable, dir)
	}
	if err := protectInternalStorage(home, dir); err != nil {
		return err
	}
	if !inst.ExternalDirectory {
		return nil
	}
	path := config.ServerRuntimePath(home, inst.ID, ".mount")
	expected, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	current, err := mountFor(dir)
	if err != nil {
		return err
	}
	if len(expected) > 0 && string(expected) != current {
		return fmt.Errorf("%w: %s is waiting for its linked filesystem", errStorageUnavailable, dir)
	}
	return nil
}

func (a *App) recordMount(inst *instance.Instance) error {
	if !inst.ExternalDirectory {
		return nil
	}
	value, err := mountFor(inst.AbsoluteDir(a.Home))
	if err != nil {
		return err
	}
	return config.AtomicWrite(config.ServerRuntimePath(a.Home, inst.ID, ".mount"), []byte(value), 0o600)
}

var mountPathDecoder = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, "\\")

// mountFor identifies the mount covering dir, including bind mounts. A late
// mount leaves the directory on a different mount even if the path exists.
func mountFor(dir string) (string, error) {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		f, err := os.Open(dir)
		if err != nil {
			return "", err
		}
		defer f.Close()
		vol, _, err := host.FileID(f)
		return fmt.Sprintf("%x", vol), err
	}
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return "", err
	}
	var best, identity string
	for _, row := range strings.Split(string(data), "\n") {
		before, after, ok := strings.Cut(row, " - ")
		if !ok {
			continue
		}
		fields, fs := strings.Fields(before), strings.Fields(after)
		if len(fields) < 6 || len(fs) < 2 {
			continue
		}
		mount := mountPathDecoder.Replace(fields[4])
		if len(mount) >= len(best) && security.WithinRoot(mount, dir) {
			best = mount
			identity = strings.Join([]string{mount, mountPathDecoder.Replace(fields[3]), fs[0], mountPathDecoder.Replace(fs[1])}, "\n")
		}
	}
	if best == "" {
		return "", fmt.Errorf("%w: mount for %s was not found", errStorageUnavailable, dir)
	}
	return identity, nil
}

func (a *App) checkDirectoryOwnership(inst *instance.Instance) error {
	dir, err := filepath.EvalSymlinks(inst.AbsoluteDir(a.Home))
	if err != nil {
		return err
	}
	all, err := a.Instances.List()
	if err != nil {
		return err
	}
	own, err := os.Stat(dir)
	if err != nil {
		return err
	}
	for _, other := range all {
		if other.ID == inst.ID {
			continue
		}
		otherDir, err := filepath.EvalSymlinks(other.AbsoluteDir(a.Home))
		if err != nil {
			continue
		}
		otherInfo, err := os.Stat(otherDir)
		if security.WithinRoot(dir, otherDir) || security.WithinRoot(otherDir, dir) ||
			(err == nil && os.SameFile(own, otherInfo)) {
			return fmt.Errorf("server directory overlaps server %s (ID %d)", other.DisplayName, other.ID)
		}
	}
	return nil
}

func endpointConflict(a, b game.Endpoint) bool {
	if a.Protocol != b.Protocol || a.Port > b.LastPort() || b.Port > a.LastPort() {
		return false
	}
	wildcard := func(ip string) bool { return ip == "" || ip == "0.0.0.0" || ip == "::" }
	if a.Address != "" && b.Address != "" &&
		(strings.Contains(a.Address, ":") != strings.Contains(b.Address, ":")) {
		return false
	}
	return wildcard(a.Address) || wildcard(b.Address) || a.Address == b.Address
}

// insertHytaleBackupArgs enables Hytale's own automatic backups the way the
// official wrapper does (--backup --backup-dir <dir> --backup-frequency 30);
// --backup-dir alone is undocumented and may never schedule a backup. The
// flags go before --bind so later launch flags keep their position.
func insertHytaleBackupArgs(args []string, dir string) []string {
	backup := []string{"--backup", "--backup-dir", dir, "--backup-frequency", "30"}
	if index := slices.Index(args, "--bind"); index >= 0 {
		return slices.Insert(args, index, backup...)
	}
	return append(args, backup...)
}

// PrepareSupervisorLaunch resolves the saved launch settings for each attempt
// and serializes the binding checks and actual launch across servers.
func PrepareSupervisorLaunch(ctx context.Context, home string, db *sql.DB, original *instance.Instance, profile game.Profile) (game.Launch, func(), error) {
	if _, err := os.Lstat(config.ServerRuntimePath(home, original.ID, config.ServerUpdateJournal)); !errors.Is(err, os.ErrNotExist) {
		return game.Launch{}, nil, errors.New("the server has an interrupted update awaiting recovery")
	}
	release, err := operations.WaitRuntimeLock(ctx, home, 0, ".start.lock")
	if err != nil {
		return game.Launch{}, nil, err
	}
	prepared := false
	defer func() {
		if !prepared {
			release()
		}
	}()
	a := &App{Home: home, Instances: &instance.Store{DB: db}, runners: make(map[int64]*Runner)}
	inst, err := a.Instances.ByID(original.ID)
	if err != nil {
		return game.Launch{}, nil, err
	}
	if inst.ServerType != original.ServerType || inst.AbsoluteDir(home) != original.AbsoluteDir(home) {
		return game.Launch{}, nil, errors.New("server type or directory changed; start the server again")
	}
	rec := backup.Manager{Home: home}
	for _, check := range []func() error{
		func() error { return CheckStorage(home, inst) },
		func() error { return rec.RecoverRestore(inst) },
		func() error { return a.checkDirectoryOwnership(inst) },
	} {
		if err := check(); err != nil {
			return game.Launch{}, nil, err
		}
	}
	if profile.MinecraftJava && !a.eulaAccepted(inst) {
		return game.Launch{}, nil, errors.New("the Minecraft EULA has not been accepted (eula.txt must contain eula=true)")
	}
	launch, err := profile.LaunchForVersion(inst.AbsoluteDir(home), inst.StartupScript, inst.JavaSelection, inst.JVMXms, inst.JVMXmx, inst.MinecraftVersion)
	if err != nil {
		return game.Launch{}, nil, err
	}
	if err := profile.CheckPrerequisites(); err != nil {
		return game.Launch{}, nil, err
	}
	if profile.MinecraftJava {
		// IPv6-disabled hosts crash a fresh Java server with an empty
		// server-ip on the IPv6 wildcard bind; force the IPv4 stack for
		// that launch only, without editing pack files or bind settings.
		// One settings snapshot drives both decisions: an unreadable
		// server.properties must not be treated as an empty server-ip.
		settings, err := game.ReadSettings(inst.AbsoluteDir(home), profile)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return game.Launch{}, nil, err
		}
		launch, _ = game.ApplyPreferIPv4(launch, profile, settings["server-ip"], game.IPv4OnlyHost())
		launch.Endpoints, err = profile.EndpointsFromSettings(settings)
		if err != nil {
			return game.Launch{}, nil, err
		}
	}
	if profile.ID == game.Hytale {
		// Use a private directory per server, outside the live tree being archived.
		dir := config.ServerRuntimePath(home, inst.ID, ".hytale-backups")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return game.Launch{}, nil, err
		}
		launch.Args = insertHytaleBackupArgs(launch.Args, dir)
	}
	if launch.Endpoints == nil {
		launch.Endpoints, err = profile.Endpoints(inst.AbsoluteDir(home))
		if err != nil {
			return game.Launch{}, nil, err
		}
	}
	if err := a.checkLaunchEndpoints(inst, profile, launch.Endpoints, nil); err != nil {
		return game.Launch{}, nil, err
	}
	prepared = true
	return launch, release, nil
}

func (a *App) checkPorts(inst *instance.Instance, p game.Profile, current *supervisor.PersistedState) error {
	endpoints, err := p.Endpoints(inst.AbsoluteDir(a.Home))
	if err != nil {
		return err
	}
	return a.checkLaunchEndpoints(inst, p, endpoints, current)
}

func (a *App) checkLaunchEndpoints(inst *instance.Instance, p game.Profile, endpoints []game.Endpoint, current *supervisor.PersistedState) error {
	all, err := a.Instances.List()
	if err != nil {
		return err
	}
	for _, other := range all {
		if other.ID == inst.ID {
			continue
		}
		state, report := a.RunnerFor(other.ID).State()
		if !runtimeOnline(state) || (state == "restarting" && report != nil && report.ScriptPID == 0 && report.JavaPID == 0) {
			continue
		}
		var active []game.Endpoint
		if report != nil {
			active = report.Endpoints
		}
		if len(active) == 0 {
			profile, err := game.Lookup(other.ServerType)
			if err != nil {
				continue
			}
			active, err = profile.Endpoints(other.AbsoluteDir(a.Home))
			if err != nil {
				continue
			}
		}
		for _, e := range endpoints {
			for _, bound := range active {
				if endpointConflict(e, bound) {
					return fmt.Errorf("%s port %d also belongs to running server %s", e.Protocol, e.Port, other.DisplayName)
				}
			}
		}
	}
	tunnels := playit.Store{DB: a.Instances.DB}
	for i, e := range endpoints {
		if playitLoopback(e) {
			var owner int64
			if i == 0 && playitGameType(p).Protocol() == e.Protocol {
				owner = inst.ID
			}
			if err := tunnels.CheckForwardingRange(owner, e.Port, e.LastPort(), playitEndpointType(e)); err != nil {
				return fmt.Errorf("%s port %d: %w", strings.ToUpper(e.Protocol), e.Port, err)
			}
		}
		network := e.Protocol
		if e.Address != "" {
			if strings.Contains(e.Address, ":") {
				network += "6"
			} else {
				network += "4"
			}
		}
		ports := []int{e.Port}
		if e.LastPort() > e.Port {
			ports = append(ports, occupiedInRange(e.Protocol, e.Port+1, e.LastPort())...)
		}
		for _, port := range ports {
			probe := game.Endpoint{Protocol: e.Protocol, Address: e.Address, Port: port}
			// A running server can keep its own ports at restart. Probe
			// those sockets after it has stopped, under the launch lock.
			if current != nil && (len(current.Endpoints) == 0 || slices.ContainsFunc(current.Endpoints, func(bound game.Endpoint) bool {
				return endpointConflict(probe, bound)
			})) {
				continue
			}
			addr := net.JoinHostPort(e.Address, strconv.Itoa(port))
			if e.Protocol == "udp" {
				conn, err := net.ListenPacket(network, addr)
				if err != nil {
					return fmt.Errorf("cannot bind %s %s: %w", network, addr, err)
				}
				_ = conn.Close()
			} else {
				ln, err := net.Listen(network, addr)
				if err != nil {
					return fmt.Errorf("cannot bind %s %s: %w", network, addr, err)
				}
				_ = ln.Close()
			}
		}
	}
	return nil
}

// Check only occupied sockets inside a large configured range. The protocol
// game still checks the actual bind when it starts.
func occupiedInRange(protocol string, first, last int) []int {
	var out []int
	seen := map[int]bool{}
	for _, suffix := range []string{"", "6"} {
		data, err := os.ReadFile("/proc/net/" + protocol + suffix)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			_, hexPort, ok := strings.Cut(fields[1], ":")
			if !ok {
				continue
			}
			value, err := strconv.ParseUint(hexPort, 16, 16)
			port := int(value)
			if err == nil && port >= first && port <= last && !seen[port] {
				seen[port] = true
				out = append(out, port)
			}
		}
	}
	return out
}

// workSlot bounds disk-heavy work across command line and web processes.
func (a *App) workSlot(ctx context.Context) (func(), error) {
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for i := int64(0); i < 2; i++ {
			release, err := operations.RuntimeLock(a.Home, i, ".disk-work.lock")
			if err == nil {
				return release, nil
			}
			if !errors.Is(err, operations.ErrLockBusy) {
				return nil, err
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-tick.C:
		}
	}
}

func (a *App) publicEndpoints(id int64) (address, playitAddress string) {
	_ = a.DB.QueryRow(`SELECT public_address FROM server_connections WHERE instance_id=?`, id).Scan(&address)
	playitAddress = a.playitAddress(id)
	if address == "" {
		address = playitAddress
	}
	return address, playitAddress
}

func (a *App) playitAddress(id int64) string {
	cfg, err := a.Playit.ForServer(id).Config()
	if err == nil && cfg.Enabled && !cfg.ForwardingPaused {
		return cfg.PublicAddress
	}
	return ""
}

func (a *App) handleConnection(w http.ResponseWriter, r *http.Request) {
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	var req struct {
		Address string `json:"public_address"`
	}
	if err := readJSON(r, &req, 1<<12); err != nil {
		writeErr(w, 400, err)
		return
	}
	address := strings.TrimSpace(req.Address)
	if len(address) > 255 || strings.ContainsAny(address, "/@?#") ||
		strings.IndexFunc(address, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		writeErr(w, 400, errors.New("enter a hostname or IP address, optionally with a port"))
		return
	}
	if _, err := a.DB.Exec(`INSERT INTO server_connections(instance_id,public_address) VALUES(?,?)
		ON CONFLICT(instance_id) DO UPDATE SET public_address=excluded.public_address`, inst.ID, address); err != nil {
		writeErr(w, 500, err)
		return
	}
	u := currentUser(r)
	a.auditServer(inst.ID, u.ID, u.Username, "connection_updated", inst.Slug, address, remoteIP(r))
	writeJSON(w, 200, map[string]string{"public_address": address})
}

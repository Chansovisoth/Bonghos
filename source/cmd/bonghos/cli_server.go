package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/app"
	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
)

// ---------------------------------------------------------------------------
// bonghos server <list|import|select|start|stop|restart|force-stop>
// ---------------------------------------------------------------------------

func cmdServer(home string, args []string) error {
	ok, err := checkVerb(args, serverUsage, "list", "status", "select", "import", "start", "stop", "restart", "force-stop")
	if !ok {
		return err
	}
	verb, rest := args[0], args[1:]
	usage := "bonghos server " + verb
	switch verb {
	case "list":
		if ok, err := noArgs(rest, usage); !ok {
			return err
		}
	case "select":
		usage += " ID|SLUG"
	case "import":
		usage += " DIR [NAME] [--type TYPE]"
	case "force-stop":
		usage += " [--server ID|SLUG] [--yes]"
	default:
		usage += " [--server ID|SLUG]"
	}
	if helpRequested(rest) {
		fmt.Println("Usage:", usage)
		return nil
	}
	a, err := app.New(home, nil)
	if err != nil {
		return err
	}
	defer a.Close()

	switch verb {
	case "list":
		return serverList(a)
	case "status":
		return serverStatus(a, rest)
	case "select":
		return serverSelect(a, rest)
	case "import":
		return serverImport(a, rest)
	case "start":
		return serverStart(a, rest)
	case "stop":
		return serverStop(a, rest)
	case "restart":
		return serverRestart(a, rest)
	case "force-stop":
		return serverForceStop(a, rest)
	default:
		return fmt.Errorf("unknown server verb %q", verb)
	}
}

func serverStatus(a *app.App, args []string) error {
	inst, rest, err := targetArgs(a, args)
	if err != nil {
		return err
	}
	if len(rest) != 0 {
		return errors.New("usage: bonghos server status [--server ID|SLUG]")
	}
	state, runtime := a.RunnerFor(inst.ID).State()
	fmt.Printf("%s (ID %d, %s)\nGame: %s\nState: %s\n", inst.DisplayName, inst.ID, inst.Slug, inst.ServerType, state)
	if runtime != nil && runtime.StartedAt != "" && state != "stopped" && state != "crashed" {
		fmt.Println("Started:", runtime.StartedAt)
	}
	return nil
}

func serverList(a *app.App) error {
	all, err := a.Instances.List()
	if err != nil {
		return err
	}
	if len(all) == 0 {
		fmt.Println("No server projects yet. Add one in the Web UI, or:")
		fmt.Println("  bonghos server import <directory>")
		return nil
	}
	activeID, err := a.Instances.ActiveID()
	if err != nil {
		return err
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tSLUG\tDISPLAY NAME\tSOURCE\tCLI DEFAULT\tSTATE\tGAME")
	for _, i := range all {
		state, _ := a.RunnerFor(i.ID).State()
		active := ""
		if i.ID == activeID {
			active = "*"
		}
		name := i.DisplayName
		if i.ExternalDirectory {
			name += " (external)"
		}
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\t%s\n", i.ID, i.Slug, name, i.SourceType, active, state, i.ServerType)
	}
	return w.Flush()
}

// resolveInstance accepts a numeric ID or a slug.
func resolveInstance(a *app.App, ref string) (*instance.Instance, error) {
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		return a.Instances.ByID(id)
	}
	all, err := a.Instances.List()
	if err != nil {
		return nil, err
	}
	var match *instance.Instance
	for _, inst := range all {
		if inst.Slug != ref {
			continue
		}
		if match != nil {
			return nil, errors.New("server slug is ambiguous; select by ID")
		}
		match = inst
	}
	if match == nil {
		return nil, errors.New("server not found")
	}
	return match, nil
}

func serverSelect(a *app.App, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: bonghos server select <slug|id>")
	}
	inst, err := resolveInstance(a, args[0])
	if err != nil {
		return fmt.Errorf("select server %q: %w", args[0], err)
	}
	if err := a.Instances.SetActive(inst.ID); err != nil {
		return err
	}
	fmt.Printf("CLI default is now %s (ID %d, %s).\n", inst.DisplayName, inst.ID, inst.Slug)
	return nil
}

func serverImport(a *app.App, args []string) error {
	if len(args) < 1 {
		return errors.New("usage: bonghos server import <directory> [display name]")
	}
	dir := args[0]
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return fmt.Errorf("not a readable directory: %s", dir)
	}
	if procs := minecraft.FindRunningJavaIn(dir); len(procs) > 0 {
		fmt.Fprintln(os.Stderr, "A Java process is already running in that directory:")
		for _, p := range procs {
			fmt.Fprintf(os.Stderr, "  PID %d  %s\n", p.PID, p.Command)
		}
		return errors.New("stop that server before importing its directory")
	}
	serverType := ""
	var nameParts []string
	for i := 1; i < len(args); i++ {
		if args[i] == "--type" {
			i++
			if serverType != "" || i >= len(args) || strings.HasPrefix(args[i], "-") {
				return errors.New("--type requires a server type")
			}
			serverType = args[i]
		} else if strings.HasPrefix(args[i], "--type=") {
			if serverType != "" || args[i] == "--type=" {
				return errors.New("expected one non-empty --type")
			}
			serverType = strings.TrimPrefix(args[i], "--type=")
		} else if strings.HasPrefix(args[i], "-") {
			return fmt.Errorf("unknown server import option %q", args[i])
		} else {
			nameParts = append(nameParts, args[i])
		}
	}
	if serverType != "" {
		if _, err := game.Lookup(serverType); err != nil {
			return err
		}
	}
	name := strings.TrimSpace(strings.Join(nameParts, " "))
	if name == "" {
		fmt.Print("Project display name: ")
		name = readLine()
	}
	if name == "" {
		return errors.New("a project display name is required")
	}
	slug := instance.GenerateSlug(name)
	fmt.Printf("Folder slug: %s\n", slug)
	if err := instance.ValidateSlug(slug); err != nil {
		return err
	}
	fmt.Printf("Copy %s into Bonghos as %q? [y/N]: ", dir, name)
	if !strings.HasPrefix(strings.ToLower(readLine()), "y") {
		fmt.Println("Cancelled.")
		return nil
	}
	inst, err := a.ImportDirectoryCLI(context.Background(), name, slug, dir, serverType)
	if err != nil {
		return err
	}
	fmt.Printf("Imported %s into %s\n", inst.DisplayName, inst.AbsoluteDir(a.Home))
	if inst.StartupScript != "" {
		fmt.Println("Detected startup script:", inst.StartupScript)
	} else if inst.ServerType == game.ModdedJava {
		fmt.Println("No startup script detected. Select one in the Web UI before starting.")
	}
	return nil
}

func requireActive(a *app.App) (*instance.Instance, error) {
	inst, err := a.ActiveInstance()
	if err != nil {
		return nil, errors.New("no active server project selected (try: bonghos server select <slug>)")
	}
	return inst, nil
}

func splitServerArgs(args []string) (string, []string, error) {
	var ref string
	var rest []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		var value string
		switch {
		case args[i] == "--server":
			i++
			if i < len(args) {
				value = args[i]
			}
		case strings.HasPrefix(args[i], "--server="):
			value = strings.TrimPrefix(args[i], "--server=")
		default:
			rest = append(rest, args[i])
			continue
		}
		if ref != "" || value == "" || strings.HasPrefix(value, "-") {
			return "", nil, errors.New("expected a single --server ID or slug")
		}
		ref = value
	}
	return ref, rest, nil
}

func selectTarget(a *app.App, ref string) (*instance.Instance, error) {
	if ref == "" {
		return requireActive(a)
	}
	return resolveInstance(a, ref)
}

func targetArgs(a *app.App, args []string) (*instance.Instance, []string, error) {
	ref, rest, err := splitServerArgs(args)
	if err != nil {
		return nil, nil, err
	}
	inst, err := selectTarget(a, ref)
	return inst, rest, err
}

func serverStart(a *app.App, args []string) error {
	inst, rest, err := targetArgs(a, args)
	if err != nil {
		return err
	}
	if len(rest) != 0 {
		return errors.New("usage: bonghos server start [--server ID]")
	}
	runner := a.RunnerFor(inst.ID)
	if runner.Online() {
		return errors.New("the server is already running")
	}
	fmt.Printf("Starting %s …\n", inst.DisplayName)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := runner.Start(ctx); err != nil {
		return err
	}
	fmt.Printf("Start requested. Watch the console with: bonghos console --server %d\n", inst.ID)
	return nil
}

func serverStop(a *app.App, args []string) error {
	inst, rest, err := targetArgs(a, args)
	if err != nil {
		return err
	}
	if len(rest) != 0 {
		return errors.New("usage: bonghos server stop [--server ID]")
	}
	runner := a.RunnerFor(inst.ID)
	if !runner.Online() {
		return errors.New("the server is not running")
	}
	fmt.Println("Stopping gracefully (saving the world; this can take a while) …")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := runner.Stop(ctx); err != nil {
		return err
	}
	fmt.Println("Stopped.")
	return nil
}

func serverRestart(a *app.App, args []string) error {
	inst, rest, err := targetArgs(a, args)
	if err != nil {
		return err
	}
	if len(rest) != 0 {
		return errors.New("usage: bonghos server restart [--server ID]")
	}
	runner := a.RunnerFor(inst.ID)
	fmt.Println("Restarting (save, graceful stop, wait for exit, start) …")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	if err := runner.Restart(ctx); err != nil {
		return err
	}
	fmt.Println("Restarted.")
	return nil
}

func serverForceStop(a *app.App, args []string) error {
	ref, args, err := splitServerArgs(args)
	if err != nil {
		return err
	}
	confirmed := len(args) == 1 && (args[0] == "--yes" || args[0] == "-y")
	if len(args) > 0 && !confirmed {
		return errors.New("usage: bonghos server force-stop [--server ID|SLUG] [--yes]")
	}
	inst, err := selectTarget(a, ref)
	if err != nil {
		return err
	}
	runner := a.RunnerFor(inst.ID)
	if !runner.Online() {
		return errors.New("the server is not running")
	}
	if !confirmed {
		fmt.Printf("Force stop will kill %s (server %d) immediately.\n", inst.DisplayName, inst.ID)
		fmt.Printf("RECENT WORLD CHANGES MAY BE LOST. Try 'bonghos server stop --server %d' first.\n", inst.ID)
		fmt.Print("Type FORCE to continue: ")
		if readLine() != "FORCE" {
			fmt.Println("Cancelled.")
			return nil
		}
	}
	if err := runner.ForceStop(); err != nil {
		return err
	}
	fmt.Println("Force stopped. This was recorded in the audit log.")
	return nil
}

// ---------------------------------------------------------------------------
// bonghos admin create   (first Owner, equivalent to the setup account step)
// ---------------------------------------------------------------------------

func cmdAdminCreate(home string, args []string) error {
	if helpRequested(args) || (len(args) == 2 && args[0] == "create" && helpRequested(args[1:])) {
		fmt.Println("Usage: bonghos owner create")
		return nil
	}
	if len(args) != 1 || args[0] != "create" {
		return errors.New("usage: bonghos owner create")
	}
	a, err := app.New(home, nil)
	if err != nil {
		return err
	}
	defer a.Close()

	var owners int
	if err := a.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE role='owner' AND disabled=0`).Scan(&owners); err != nil {
		return err
	}
	if owners > 0 {
		fmt.Println("An Owner account already exists.")
		fmt.Println("Additional accounts are created by invitation: bonghos user invite")
		return nil
	}
	return setupOwner(a)
}

// ---------------------------------------------------------------------------
// bonghos user invite|disable|enable|revoke-sessions  (list/reset-password
// live in main.go)
// ---------------------------------------------------------------------------

func userInvite(a *app.App, args []string) error {
	role := authorization.RoleMember
	if len(args) >= 1 {
		r := authorization.Role(strings.ToLower(args[0]))
		if !authorization.ValidRole(r) {
			return errors.New("role must be admin, member or viewer")
		}
		role = r
	} else {
		fmt.Print("Role [admin/member/viewer] (member): ")
		answer, err := readInputLine()
		if err != nil {
			return fmt.Errorf("read invitation role: %w", err)
		}
		in := strings.ToLower(answer)
		if in != "" {
			r := authorization.Role(in)
			if !authorization.ValidRole(r) {
				return errors.New("role must be admin, member or viewer")
			}
			role = r
		}
	}
	if role == authorization.RoleOwner {
		return errors.New("invitations cannot grant the Owner role")
	}
	// Invitations are attributed to an Owner; the CLI acts on behalf of the
	// first active Owner, since there is no web session here.
	var ownerID int64
	if err := a.DB.QueryRow(
		`SELECT id FROM users WHERE role='owner' AND disabled=0 ORDER BY id LIMIT 1`,
	).Scan(&ownerID); err != nil {
		return errors.New("no active Owner account exists yet (run: bonghos setup)")
	}
	inv, err := a.Auth.CreateInvitation(ownerID, role, 48*time.Hour)
	if err != nil {
		return err
	}
	fmt.Printf("\nInvitation created for role %s.\n", role)
	fmt.Printf("Expires: %s\n\n", inv.ExpiresAt.Format(time.RFC1123))
	fmt.Println("Send this single-use activation link to the person:")
	link := url.URL{Scheme: "http", Host: net.JoinHostPort(a.Cfg.BindAddress, strconv.Itoa(a.Cfg.Port)), Path: "/activate/" + inv.Token}
	fmt.Printf("\n  %s\n\n", link.String())
	if addr := net.ParseIP(a.Cfg.BindAddress); addr != nil && (addr.IsLoopback() || addr.IsUnspecified()) {
		fmt.Println("Use the panel address the recipient can reach. Keep the /activate/ path and token.")
	}
	fmt.Println("They choose their own username, password and authenticator secret.")
	fmt.Println("The link works once and cannot be shown again.")
	return nil
}

func userSetDisabled(a *app.App, args []string, disabled bool) error {
	verb := "disable"
	if !disabled {
		verb = "enable"
	}
	if len(args) != 1 {
		return fmt.Errorf("usage: bonghos user %s USERNAME", verb)
	}
	u, err := a.Auth.UserByName(args[0])
	if err != nil {
		return errors.New("no such user")
	}
	if err := a.Auth.SetDisabled(u.ID, disabled); err != nil {
		return err
	}
	if disabled {
		fmt.Printf("%s disabled; all their sessions were revoked.\n", u.Username)
	} else {
		fmt.Printf("%s enabled.\n", u.Username)
	}
	return nil
}

func userRevokeSessions(a *app.App, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: bonghos user revoke-sessions USERNAME")
	}
	u, err := a.Auth.UserByName(args[0])
	if err != nil {
		return errors.New("no such user")
	}
	if err := a.Auth.RevokeAllSessions(u.ID); err != nil {
		return err
	}
	fmt.Printf("All sessions for %s revoked; they must sign in again.\n", u.Username)
	return nil
}

// ---------------------------------------------------------------------------
// bonghos backup list|verify|restore   (create lives in main.go)
// ---------------------------------------------------------------------------

func backupActionUsage(action string) string {
	switch action {
	case "list":
		return "bonghos backup list [--server ID|SLUG]"
	case "verify":
		return "bonghos backup verify BACKUP_ID [--server ID|SLUG]"
	case "restore":
		return "bonghos backup restore BACKUP_ID [--server ID|SLUG] [--scope full_server|world_only|configuration_only]"
	default:
		return "bonghos backup create <world|full|configuration> [--server ID|SLUG]"
	}
}

func backupList(a *app.App, args []string) error {
	inst, rest, err := targetArgs(a, args)
	if err != nil {
		return err
	}
	if len(rest) != 0 {
		return errors.New("usage: bonghos backup list [--server ID]")
	}
	recs, err := a.Backups.List(inst.ID)
	if err != nil {
		return err
	}
	if len(recs) == 0 {
		fmt.Printf("No backups yet for %s. Create one with: bonghos backup full --server %d\n", inst.Slug, inst.ID)
		return nil
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "BACKUP ID\tCREATED\tTYPE\tMODE\tSIZE\tFILES\tVERIFIED\tPROTECTED")
	for _, r := range recs {
		prot := ""
		if r.Protected {
			prot = "yes"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%.1f MiB\t%d\t%s\t%s\n",
			r.BackupID, r.CreatedAt, r.BackupType, r.ConsistencyMode,
			float64(r.CompressedSize)/(1<<20), r.FileCount, r.VerificationStatus, prot)
	}
	return w.Flush()
}

func backupVerify(a *app.App, args []string) error {
	target, rest, err := splitServerArgs(args)
	if err != nil {
		return err
	}
	if len(rest) != 1 || rest[0] == "" || strings.HasPrefix(rest[0], "-") {
		return fmt.Errorf("usage: %s", backupActionUsage("verify"))
	}
	var serverID int64
	if target != "" {
		inst, err := resolveInstance(a, target)
		if err != nil {
			return err
		}
		serverID = inst.ID
	}
	fmt.Println("Verifying archive contents and checksum …")
	if err := a.VerifyBackup(context.Background(), rest[0], serverID); err != nil {
		return fmt.Errorf("verification FAILED: %w", err)
	}
	fmt.Println("Backup verified.")
	return nil
}

func parseRestoreArgs(args []string) (target, id, scope string, err error) {
	// No default scope: omitted means "what the archive contains",
	// resolved against the backup type in backupRestore. Defaulting
	// to full_server here let a scoped archive erase the rest.
	scope = ""
	seenScope, seenServer := false, false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, value, hasValue := strings.Cut(arg, "=")
		switch {
		case name == "--scope" || name == "--server":
			if !hasValue {
				i++
				if i < len(args) {
					value = args[i]
				}
			}
			if value == "" || strings.HasPrefix(value, "-") {
				return "", "", "", fmt.Errorf("%s requires a value", name)
			}
			switch name {
			case "--scope":
				if seenScope {
					return "", "", "", errors.New("specify --scope only once")
				}
				seenScope, scope = true, value
			case "--server":
				if seenServer {
					return "", "", "", errors.New("specify --server only once")
				}
				seenServer, target = true, value
			}
		case id == "" && arg != "" && !strings.HasPrefix(arg, "-"):
			id = arg
		default:
			return "", "", "", fmt.Errorf("unexpected restore argument %q; usage: %s", arg, backupActionUsage("restore"))
		}
	}
	if id == "" {
		return "", "", "", errors.New("backup ID is required")
	}
	switch scope {
	case "", "full_server", "world_only", "configuration_only":
	default:
		return "", "", "", errors.New("scope must be full_server, world_only or configuration_only")
	}
	return target, id, scope, nil
}

func backupRestore(a *app.App, args []string) error {
	target, id, scope, err := parseRestoreArgs(args)
	if err != nil {
		return err
	}
	inst, err := selectTarget(a, target)
	if err != nil {
		return err
	}
	if a.RunnerFor(inst.ID).Online() {
		return errors.New("the server is running; stop it first")
	}
	rec, err := a.Backups.Get(id)
	if err != nil {
		return fmt.Errorf("no such backup: %s", id)
	}
	if rec.InstanceID != inst.ID {
		return errors.New("this backup belongs to a different server")
	}
	scope, err = backup.ResolveRestoreScope(rec.BackupType, scope)
	if err != nil {
		return err
	}
	fmt.Printf("\nRestore %s (%s, created %s) into %s\n", rec.BackupID, rec.BackupType, rec.CreatedAt, inst.Slug)
	fmt.Printf("Scope: %s\n", scope)
	fmt.Println("An emergency pre-restore backup of the current state will be created first.")
	fmt.Print("\nType RESTORE to continue: ")
	if readLine() != "RESTORE" {
		fmt.Println("Cancelled.")
		return nil
	}
	fmt.Println("Creating an emergency backup and restoring …")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	res, err := a.RestoreBackup(ctx, inst, rec, scope)
	if err != nil {
		return err
	}
	if res.LevelNameUpdated {
		fmt.Printf("Pointed level-name at the restored world: %s (was %s)\n",
			res.WorldName, res.PreviousLevel)
	}
	fmt.Printf("Restore complete. Start the server with: bonghos server start --server %d\n", inst.ID)
	return nil
}

// Command bonghos is the single self-contained binary for the Bonghos
// game server management panel: control plane, game supervisor,
// console client and maintenance CLI in one executable.
package main

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/Chansovisoth/Bonghos/internal/app"
	"github.com/Chansovisoth/Bonghos/internal/auth"
	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/database"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/limits"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/playit"
	"github.com/Chansovisoth/Bonghos/internal/portability"
	"github.com/Chansovisoth/Bonghos/internal/qrcode"
	"github.com/Chansovisoth/Bonghos/internal/runtime/console"
	"github.com/Chansovisoth/Bonghos/internal/runtime/systemd"
	"github.com/Chansovisoth/Bonghos/internal/runtime/tmux"
	"github.com/Chansovisoth/Bonghos/internal/security"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

//go:embed all:webdist
var webEmbed embed.FS

var version = "0.3.1-rc.10"

func main() {
	// Makefile and release builds stamp app.Version. Keep the CLI fallback
	// for local builds that only set main.version or omit linker flags.
	if app.Version == app.DevelopmentVersion {
		app.Version = version
	} else {
		version = app.Version
	}

	portable := flag.Bool("portable", false, "Use the directory containing the executable")
	homeFlag := flag.String("home", "", "Bonghos home directory (BONGHOS_HOME)")
	printVersion := false
	flag.BoolVar(&printVersion, "version", false, "print the version")
	flag.BoolVar(&printVersion, "v", false, "print the version")
	flag.Usage = usage
	flag.Parse()

	if printVersion {
		if flag.NArg() != 0 {
			fmt.Fprintln(os.Stderr, "usage: bonghos --version")
			os.Exit(2)
		}
		fmt.Println("bonghos", version)
		return
	}
	if *portable && *homeFlag == "" {
		*homeFlag = executableDir()
	}
	if *homeFlag == "" && os.Getenv("BONGHOS_HOME") == "" {
		*homeFlag = defaultHome()
	}
	home, err := config.ResolveHome(*homeFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	// Publish the resolved home so Java discovery finds a JDK extracted
	// into the managed java folder even when --home or --portable chose
	// the home. Game processes get a scrubbed environment, so this does
	// not leak to them.
	_ = os.Setenv("BONGHOS_HOME", home)
	cmd, args := commandAndArgs(flag.Args())
	if handled, platformErr := platformCommand(home, cmd, args); handled {
		if platformErr != nil {
			fmt.Fprintln(os.Stderr, platformErr)
			os.Exit(1)
		}
		return
	}
	switch cmd {
	case "update":
		err = cmdUpdate(home, args)
	case "recover-update":
		err = cmdRecoverUpdate(home, args)
	case "update-journal":
		err = cmdUpdateJournal(home, args)
	case "panel-health":
		if ok, checkErr := noArgs(args, "bonghos panel-health"); ok {
			err = cmdPanelHealth(home)
		} else {
			err = checkErr
		}
	case "serve":
		if ok, checkErr := noArgs(args, "bonghos serve"); ok {
			err = cmdServe(home)
		} else {
			err = checkErr
		}
	case "web":
		err = cmdWeb(home, args)
	case "playit-agent":
		err = cmdPlayitAgent(home)
	case "supervisor":
		err = cmdSupervisor(home, args)
	case "setup":
		if ok, checkErr := noArgs(args, "bonghos setup"); ok {
			err = cmdSetup(home)
		} else {
			err = checkErr
		}
	case "console":
		err = cmdConsole(home, args)
	case "download":
		err = cmdDownloadApproval(home, args)
	case "doctor":
		err = cmdDoctor(home, args)
	case "fix-permissions":
		if ok, checkErr := noArgs(args, "bonghos fix-permissions"); ok {
			err = cmdFixPerms(home)
		} else {
			err = checkErr
		}
	case "database-snapshot":
		if helpRequested(args) {
			fmt.Println("Usage: bonghos database-snapshot DESTINATION")
		} else if len(args) != 1 || strings.HasPrefix(args[0], "-") {
			err = errors.New("usage: bonghos database-snapshot DESTINATION")
		} else {
			err = database.Snapshot(filepath.Join(home, config.FileDatabase), args[0])
		}
	case "export":
		err = cmdExport(home, args)
	case "import":
		err = cmdImport(home, args)
	case "backup":
		err = cmdBackup(home, args)
	case "server":
		err = cmdServer(home, args)
	case "admin", "owner":
		err = cmdAdminCreate(home, args)
	case "service":
		err = cmdService(home, args)
	case "user":
		err = cmdUser(home, args)
	case "version", "--version", "-v":
		if ok, checkErr := noArgs(args, "bonghos version"); ok {
			fmt.Println("bonghos", version)
		} else {
			err = checkErr
		}
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func usage() {
	// --source exists only on the Linux source-checkout updater; the
	// Windows release updater rejects it, so do not advertise it there.
	fmt.Print(usageText(runtime.GOOS == "linux"))
}

func usageText(allowSource bool) string {
	source := ""
	if allowSource {
		source = " [--source DIR]"
	}
	return `Bonghos: Game Server Management Panel

Usage: bonghos [--home DIR | --portable] [command]
  update [--prerelease|--stable] [--check] [--yes]` + "" + source + "" + `
                            Update this installation (see: bonghos update --help)
  recover-update [--accept] Roll back an interrupted update from its journal

Web panel:
  web start                 Start the panel in the background [default]
  web stop | restart        Stop or restart the web panel
  web status                Show the web panel's service status
  web logs [--follow] [--lines N]
                            Read or follow the web panel's journal
  web enable | disable      Enable and start, or disable automatic startup
  serve                     Run the web panel in this terminal

Game servers:
  server list               List server projects
  server select ID|SLUG     Choose the default project for CLI operations
  server import DIR [NAME] [--type TYPE]
                            Import an existing game server directory
  server status | start | stop | restart [--server ID|SLUG]
                            Inspect or control a specific game server
  server force-stop [--server ID|SLUG] [--yes]
                            Kill immediately (recent changes may be lost)
  console [--server ID|SLUG] [--direct]
                            Attach the game console, optionally without tmux

Accounts:
  setup                     First-run setup (Owner account, services)
  owner create              Create the first Owner account (admin create also works)
  user list                 List accounts
  user invite [role]        Create a single-use activation link
  user disable <username>   Disable an account and revoke its sessions
  user enable <username>    Re-enable an account
  user revoke-sessions <u>  Sign an account out everywhere
  user reset-password <u>   Set a new password and revoke sessions
  user reset-credentials <u>  Replace all sign-in methods and revoke invitations

Backups:
  backup create TYPE [--server ID|SLUG]
                            Create a world, full or configuration backup
  backup list [--server ID|SLUG]
                            List backups for the selected game
  backup verify BACKUP_ID [--server ID|SLUG]
                            Re-verify an archive and its checksum
  backup restore BACKUP_ID [--server ID|SLUG] [--scope SCOPE]
                            Restore a stopped game (full_server, world_only, configuration_only)

Maintenance:
  download approve URL SHA256
                             Approve a changed official server download
  doctor [--repair] [--json]
                            Diagnose (and optionally repair) the installation
  fix-permissions           Restore expected file modes inside the home
  database-snapshot DEST    Take a consistent snapshot of the SQLite database
  export [flags]            Create a portable export archive
  import [--force] <file>   Import a portable export archive
  service <verb>            install | repair | uninstall | status
  version, --version        Print the version

Environment:
  BONGHOS_HOME      Overrides the default home (~/bonghos)
`
}

// ---------------------------------------------------------------------------
// serve
// ---------------------------------------------------------------------------

func webFS() fs.FS {
	sub, err := fs.Sub(webEmbed, "webdist")
	if err != nil {
		return nil
	}
	if f, err := sub.Open("index.html"); err == nil {
		f.Close()
		return sub
	}
	return nil
}

func cmdServe(home string) error {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	return runPanel(ctx, home)
}

// ---------------------------------------------------------------------------
// supervisor (invoked by systemd; runs one game server)
// ---------------------------------------------------------------------------

func cmdSupervisor(home string, args []string) error {
	fs := flag.NewFlagSet("supervisor", flag.ContinueOnError)
	runtimeID := fs.Int64("server", 0, "server ID")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *runtimeID < 0 || fs.NArg() != 0 {
		return errors.New("expected supervisor [--server ID]")
	}
	if err := config.InitHome(home); err != nil {
		return err
	}
	cfg, err := config.Load(home)
	if err != nil {
		return err
	}
	db, err := database.Open(filepath.Join(home, config.FileDatabase))
	if err != nil {
		return err
	}
	defer db.Close()
	if err := database.Migrate(db); err != nil {
		return err
	}

	instID := *runtimeID
	if instID == 0 {
		if err := db.QueryRow(`SELECT instance_id FROM active_instance WHERE id=1`).Scan(&instID); err != nil || instID == 0 {
			return fmt.Errorf("no active server project selected")
		}
	}
	leaseCtx, stopWaiting := context.WithTimeout(context.Background(), 10*time.Second)
	release, err := operations.WaitRuntimeLock(leaseCtx, home, instID, ".supervisor.lock")
	stopWaiting()
	if err != nil {
		return fmt.Errorf("supervisor lease for server %d: %w", instID, err)
	}
	defer release()
	if previous, err := supervisor.LoadServerState(home, instID); err == nil {
		for i := 0; ; i++ {
			if stale, _ := supervisor.StaleCheck(previous); stale {
				break
			}
			if i == 20 || !supervisor.Orphaned(previous) {
				return errors.New("a previous game process is still running for this server")
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	inst, err := (&instance.Store{DB: db}).ByID(instID)
	if err != nil {
		return fmt.Errorf("loading server %d: %w", instID, err)
	}
	if err := app.CheckStorage(home, inst); err != nil {
		return err
	}
	dir := inst.AbsoluteDir(home)
	profile, err := game.Lookup(inst.ServerType)
	if err != nil {
		return err
	}
	sup := supervisor.New(supervisor.Config{
		Home:       home,
		InstanceID: instID,
		RuntimeID:  *runtimeID,
		ServerDir:  dir,
		Profile:    profile,
		PrepareLaunch: func(ctx context.Context) (game.Launch, func(), error) {
			return app.PrepareSupervisorLaunch(ctx, home, db, inst, profile)
		},
		Limits:              limits.Get(db, instID),
		HostSwapDefaultMB:   cfg.LimitsSwapDefaultMB,
		RestartPolicy:       inst.RestartPolicy,
		RestartDelaySeconds: inst.RestartDelaySeconds,
		GracefulStopSeconds: cfg.GracefulStopSeconds,
	})
	srv := &console.Server{Home: home, ServerID: *runtimeID, Sup: sup}
	if err := srv.Start(); err != nil {
		return fmt.Errorf("console socket: %w", err)
	}
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	sig := make(chan os.Signal, 2)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		if <-sig == syscall.SIGTERM {
			_ = sup.Shutdown()
		} else {
			_ = sup.Stop(true)
		}
		// Give the graceful stop room; supervisor.Run returns when stopped.
		go func() {
			<-sig
			_ = sup.ForceStop()
			cancel()
		}()
	}()

	return sup.Run(ctx)
}

// ---------------------------------------------------------------------------
// setup
// ---------------------------------------------------------------------------

func cmdSetup(home string) error {
	fmt.Println("Bonghos first-run setup")
	fmt.Println("Home:", home)
	a, err := app.New(home, nil)
	if err != nil {
		return err
	}
	defer a.Close()

	var owners int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE role=? AND disabled=0`, authorization.RoleOwner).Scan(&owners)
	if owners > 0 {
		fmt.Println("An Owner account already exists; setup will not create another.")
	} else {
		if err := setupOwner(a); err != nil {
			return err
		}
	}

	if runtime.GOOS == "windows" {
		fmt.Println("Setup complete. Run bonghos.exe web start or double-click bonghos.exe.")
		fmt.Println("For automatic startup, run bonghos.exe service install as Administrator.")
		return nil
	}
	// systemd services
	servicesInstalled := false
	if systemd.Available() {
		fmt.Print("Install systemd user services (recommended)? [Y/n]: ")
		answer, err := readInputLine()
		if err == nil && (answer == "" || strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes")) {
			if err := systemd.Install(home, a.Cfg.GracefulStopSeconds); err != nil {
				fmt.Println("Service install failed:", err)
			} else {
				servicesInstalled = true
				fmt.Println("User services installed.")
			}
		}
	} else {
		fmt.Println("Note: systemd user services are unavailable; Bonghos will run in the foreground.")
	}

	fmt.Println("\nSetup complete.")
	if servicesInstalled {
		fmt.Println("Run 'bonghos web start' to start the panel, or 'bonghos web enable' to start it automatically.")
	} else {
		fmt.Println("Run 'bonghos serve' to start the panel in this terminal.")
	}
	fmt.Printf("Then open http://%s\n", net.JoinHostPort(a.Cfg.BindAddress, strconv.Itoa(a.Cfg.Port)))
	return nil
}

func setupOwner(a *app.App) error {
	fmt.Println("\nCreate the Owner account.")
	var username string
	for {
		fmt.Print("Username: ")
		var err error
		username, err = readInputLine()
		if err != nil {
			return fmt.Errorf("read username: %w", err)
		}
		if err := auth.ValidateUsername(username); err != nil {
			fmt.Println(" ", err)
			continue
		}
		break
	}
	password, secret, code, err := promptCredentials(username)
	if err != nil {
		return err
	}
	owner, err := auth.PrepareOwner(username, password)
	if err != nil {
		return err
	}
	user, recovery, err := a.Auth.CreateOwner(owner, secret, code)
	if err != nil {
		return err
	}
	fmt.Println("\nOwner account created:", user.Username)
	printRecoveryCodes(recovery)
	return nil
}

func promptCredentials(username string) (string, string, string, error) {
	var password string
	for {
		fmt.Print("Password (min 10 chars): ")
		p1, err := readSecret()
		if err != nil {
			return "", "", "", err
		}
		if err := auth.ValidatePassword(p1); err != nil {
			fmt.Println(" ", err)
			continue
		}
		fmt.Print("Confirm password: ")
		p2, err := readSecret()
		if err != nil {
			return "", "", "", err
		}
		if p1 != p2 {
			fmt.Println("  Passwords do not match.")
			continue
		}
		password = p1
		break
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		return "", "", "", err
	}
	fmt.Println("\nTwo-factor authentication (TOTP) is mandatory.")
	printTOTPEnrolment(username, secret)
	for {
		fmt.Print("Enter the 6-digit code from your app to confirm: ")
		code, err := readInputLine()
		if err != nil {
			return "", "", "", fmt.Errorf("read authenticator code: %w", err)
		}
		if auth.VerifyTOTP(secret, code, time.Now()) {
			return password, secret, code, nil
		}
		fmt.Println("  Code did not match; check your device clock and try again.")
	}
}

func printRecoveryCodes(recovery []string) {
	fmt.Println("Save these one-time recovery codes privately. Wait for a fresh authenticator code to sign in.")
	for _, c := range recovery {
		fmt.Println("  ", c)
	}
	fmt.Println()
}

func readLine() string {
	s, _ := readInputLine()
	return s
}

var input = bufio.NewReader(os.Stdin)

func readInputLine() (string, error) {
	line, err := readFullInputLine()
	return strings.TrimSpace(line), err
}

func readFullInputLine() (string, error) {
	line, err := input.ReadString('\n')
	if errors.Is(err, io.EOF) && line != "" {
		err = nil
	}
	return strings.TrimRight(line, "\r\n"), err
}

// printTOTPEnrolment shows the enrolment QR code when the terminal can display
// one, always followed by the secret and URI. Rendering is best-effort: any
// failure falls through to the manual values rather than interrupting setup.
func printTOTPEnrolment(username, secret string) {
	uri := auth.TOTPProvisioningURI(username, secret)

	if art, err := qrcode.Stdout(uri); err == nil {
		fmt.Println("\nScan this QR code with your authenticator app:")
		fmt.Println()
		fmt.Print(art)
		fmt.Println("\nIf scanning does not work, enter this secret manually:")
	} else {
		// Not a terminal, too narrow, or encoding failed. The manual path is
		// the authoritative one anyway.
		fmt.Println("Add this secret to your authenticator app:")
	}

	fmt.Println("\n  Secret:", secret)
	fmt.Println("  URI:   ", uri)
	fmt.Println()
}

func readSecret() (string, error) {
	if term.IsTerminal(int(os.Stdin.Fd())) {
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		return string(b), err
	}
	return readFullInputLine()
}

// ---------------------------------------------------------------------------
// console
// ---------------------------------------------------------------------------

func cmdConsole(home string, args []string) error {
	if helpRequested(args) {
		fmt.Println("Usage:", consoleUsage)
		return nil
	}
	target, args, err := splitServerArgs(args)
	if err != nil {
		return err
	}
	direct := false
	for _, arg := range args {
		switch arg {
		case "--direct":
			direct = true
		case "attach":
		default:
			return fmt.Errorf("usage: %s", consoleUsage)
		}
	}
	a, err := app.New(home, nil)
	if err != nil {
		return err
	}
	inst, err := selectTarget(a, target)
	a.Close()
	if err != nil {
		return err
	}
	if !direct && tmux.Installed() {
		self, err := os.Executable()
		if err != nil {
			return err
		}
		return tmux.Console(self, home, inst.ID)
	}
	c, err := console.Dial(home, inst.ID)
	if err != nil {
		return err
	}
	defer c.Close()
	fmt.Println("Connected to " + inst.DisplayName + ". Press Ctrl+C or Ctrl+D to detach.")
	return c.Interactive(os.Stdin, os.Stdout)
}

// ---------------------------------------------------------------------------
// doctor / fix-permissions
// ---------------------------------------------------------------------------

func cmdDoctor(home string, args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	repair := fs.Bool("repair", false, "apply safe automatic repairs")
	fixPerms := fs.Bool("fix-permissions", false, "restore expected file modes inside the home")
	jsonOut := fs.Bool("json", false, "machine-readable output")
	if ok, err := parseFlags(fs, args, 0); !ok {
		return err
	}

	// `bonghos doctor --fix-permissions` is equivalent to the standalone
	// `bonghos fix-permissions` command; both are documented.
	if *fixPerms {
		if *repair || *jsonOut {
			return errors.New("--fix-permissions cannot be combined with --repair or --json")
		}
		return cmdFixPerms(home)
	}

	rep, err := portability.Doctor(home, *repair)
	if *jsonOut {
		b, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Println(string(b))
	} else {
		for _, c := range rep.Checks {
			mark := map[portability.CheckStatus]string{
				portability.StatusOK: "✓", portability.StatusWarning: "!",
				portability.StatusError: "✗", portability.StatusFixed: "✔ fixed",
				portability.StatusSkipped: "-",
			}[c.Status]
			line := fmt.Sprintf("[%s] %s", mark, c.Name)
			if c.Detail != "" {
				line += ": " + c.Detail
			}
			fmt.Println(line)
		}
		fmt.Printf("\n%d error(s), %d warning(s), %d fixed\n", rep.Errors, rep.Warnings, rep.Fixed)
	}
	if rep.Errors > 0 {
		return errors.New("doctor found problems")
	}
	return err
}

func cmdFixPerms(home string) error {
	rep, err := portability.FixPermissions(home)
	if err != nil {
		return err
	}
	for _, c := range rep.Checks {
		fmt.Printf("[%s] %s %s\n", c.Status, c.Name, c.Detail)
	}
	if rep.Errors > 0 {
		return errors.New("some permissions could not be repaired")
	}
	return nil
}

// ---------------------------------------------------------------------------
// export / import
// ---------------------------------------------------------------------------

func cmdExport(home string, args []string) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	scope := fs.String("scope", "complete", "complete | configuration_only | system_data | servers | backups")
	secrets := fs.Bool("include-secrets", false, "include secret.key, the account database and backup archives")
	output := fs.String("output", "", "output archive path (.tar.zst)")
	if ok, err := parseFlags(fs, args, 0); !ok {
		return err
	}

	if *secrets {
		fmt.Println("WARNING: the export will contain your secret key, account database and backups.")
		fmt.Println("Anyone holding this file can decrypt stored TOTP secrets. Protect it accordingly.")
		fmt.Print("Type 'yes' to continue: ")
		if readLine() != "yes" {
			return fmt.Errorf("export cancelled")
		}
	} else {
		fmt.Println("Note: without --include-secrets the export excludes secret.key, the account")
		fmt.Println("database and backup archives; after import you will re-run setup to create accounts.")
	}
	out, err := portability.Export(home, portability.ExportOptions{
		Scope:          portability.ExportScope(*scope),
		IncludeSecrets: *secrets,
		Output:         *output,
		Version:        version,
	})
	if err != nil {
		return err
	}
	fmt.Println("Export written and verified:", out)
	return nil
}

func cmdImport(home string, args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	force := fs.Bool("force", false, "merge over an existing installation (safety copies are made)")
	if ok, err := parseFlags(fs, args, 1); !ok {
		return err
	}
	m, err := portability.Import(fs.Arg(0), home, *force)
	if err != nil {
		return err
	}
	fmt.Printf("Imported Bonghos export (created %s from %s/%s).\n", m.CreatedAt, m.SourceOS, m.SourceArchitecture)
	if !m.IncludesSecrets {
		fmt.Println("This export did not include secrets: run 'bonghos setup' to create the Owner account.")
	}
	fmt.Println("Next: bonghos doctor --repair && bonghos service repair (if using systemd)")
	return nil
}

// ---------------------------------------------------------------------------
// backup (CLI)
// ---------------------------------------------------------------------------

func cmdBackup(home string, args []string) error {
	ok, err := checkVerb(args, backupUsage, "create", "world", "full", "configuration", "list", "verify", "restore")
	if !ok {
		return err
	}
	if helpRequested(args[1:]) {
		fmt.Println("Usage:", backupActionUsage(args[0]))
		return nil
	}
	a, err := app.New(home, nil)
	if err != nil {
		return err
	}
	defer a.Close()
	switch args[0] {
	case "list":
		return backupList(a, args[1:])
	case "verify":
		return backupVerify(a, args[1:])
	case "restore":
		return backupRestore(a, args[1:])
	case "create":
		args = args[1:]
	}
	inst, args, err := targetArgs(a, args)
	if err != nil {
		return err
	}
	if len(args) != 1 {
		return fmt.Errorf("usage: bonghos backup <world|full|configuration>")
	}
	var t backup.Type
	switch args[0] {
	case "world":
		t = backup.TypeWorld
	case "full":
		t = backup.TypeFull
	case "configuration":
		t = backup.TypeConfig
	default:
		return fmt.Errorf("type must be world, full or configuration")
	}
	mode := "offline"
	if a.RunnerFor(inst.ID).Online() {
		mode = "online"
	}
	fmt.Printf("Creating %s backup of %s (%s mode)…\n", args[0], inst.Slug, mode)
	rec, err := a.RunBackup(context.Background(), inst, t, mode, "manual", 0)
	if err != nil {
		return err
	}
	fmt.Printf("Backup %s created (%.1f MiB, %d files, verified).\n",
		rec.BackupID, float64(rec.CompressedSize)/(1<<20), rec.FileCount)
	return nil
}

// ---------------------------------------------------------------------------
// service
// ---------------------------------------------------------------------------

func cmdService(home string, args []string) error {
	ok, err := checkVerb(args, serviceUsage, "install", "repair", "uninstall", "status")
	if !ok {
		return err
	}
	if ok, err := noArgs(args[1:], "bonghos service "+args[0]); !ok {
		return err
	}
	if !systemd.Available() {
		return errors.New("systemd user services are unavailable")
	}
	if args[0] == "status" {
		return serviceStatus(home)
	}
	if args[0] == "uninstall" {
		if err := systemd.CheckHome(systemd.ServiceControlPlane, home); err != nil {
			return err
		}
		if err := systemd.Uninstall(); err != nil {
			return err
		}
		fmt.Println("Services removed. Bonghos data was left untouched.")
		return nil
	}
	cfg, err := config.Load(home)
	if err != nil {
		return err
	}
	switch args[0] {
	case "install":
		if err := systemd.Install(home, cfg.GracefulStopSeconds); err != nil {
			return err
		}
		fmt.Println("Installed", systemd.ServiceControlPlane+",", systemd.ServerTemplate, "and", systemd.ServicePlayit)
		if hint, err := systemd.LingerHint(); err == nil && hint != "" {
			fmt.Println(hint)
		}
	case "repair":
		if err := systemd.Repair(home, cfg.GracefulStopSeconds); err != nil {
			return err
		}
		fmt.Println("Service unit files regenerated for home", home)
	}
	return nil
}

func serviceStatus(home string) error {
	if err := systemd.CheckHome(systemd.ServiceControlPlane, home); err != nil {
		return err
	}
	servers, err := systemd.LoadedServers()
	if err != nil {
		return err
	}
	fmt.Print(systemd.Status(systemd.ServiceControlPlane))
	for _, unit := range append([]string{systemd.ServicePlayit, systemd.ServiceMinecraft}, servers...) {
		if systemd.CheckHome(unit, home) == nil {
			fmt.Println()
			fmt.Print(systemd.Status(unit))
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// user
// ---------------------------------------------------------------------------

func cmdUser(home string, args []string) error {
	ok, err := checkVerb(args, userUsage, "list", "invite", "disable", "enable", "revoke-sessions", "reset-password", "reset-credentials")
	if !ok {
		return err
	}
	usage := "bonghos user " + args[0]
	minArgs, maxArgs := 1, 1
	switch args[0] {
	case "list":
		minArgs, maxArgs = 0, 0
	case "invite":
		minArgs = 0
		usage += " [admin|member|viewer]"
	default:
		usage += " USERNAME"
	}
	if helpRequested(args[1:]) {
		fmt.Println("Usage:", usage)
		return nil
	}
	if n := len(args) - 1; n < minArgs || n > maxArgs {
		return fmt.Errorf("usage: %s", usage)
	}
	if len(args) > 1 && strings.HasPrefix(args[1], "-") {
		return fmt.Errorf("usage: %s", usage)
	}
	a, err := app.New(home, nil)
	if err != nil {
		return err
	}
	defer a.Close()
	switch args[0] {
	case "list":
		users, err := a.Auth.ListUsers()
		if err != nil {
			return err
		}
		for _, u := range users {
			state := "active"
			if u.Disabled {
				state = "disabled"
			}
			fmt.Printf("%-24s %-8s %s\n", u.Username, u.Role, state)
		}
	case "reset-credentials":
		return resetCredentials(a, args[1])
	case "reset-password":
		if len(args) != 2 {
			return fmt.Errorf("usage: bonghos user reset-password USERNAME")
		}
		u, err := a.Auth.UserByName(args[1])
		if err != nil {
			return fmt.Errorf("no such user")
		}
		fmt.Print("New password: ")
		p, err := readSecret()
		if err != nil {
			return err
		}
		if err := auth.ValidatePassword(p); err != nil {
			return err
		}
		if err := a.Auth.ResetPassword(u.ID, p); err != nil {
			return err
		}
		fmt.Println("Password updated; all sessions revoked.")
	case "invite":
		return userInvite(a, args[1:])
	case "disable":
		return userSetDisabled(a, args[1:], true)
	case "enable":
		return userSetDisabled(a, args[1:], false)
	case "revoke-sessions":
		return userRevokeSessions(a, args[1:])
	default:
		return fmt.Errorf("unknown user verb %q", args[0])
	}
	return nil
}

// cmdPlayitAgent is an internal service entry point. The command intentionally
// stays out of help output because users manage it through Settings.
func cmdPlayitAgent(home string) error {
	if err := config.InitHome(home); err != nil {
		return err
	}
	key, err := security.LoadSecretKey(filepath.Join(home, config.FileSecretKey))
	if err != nil {
		return err
	}
	db, err := database.Open(filepath.Join(home, config.FileDatabase))
	if err != nil {
		return err
	}
	defer db.Close()
	if err := database.Migrate(db); err != nil {
		return err
	}
	store := &playit.Store{DB: db, SecretKey: key}
	settings, err := store.Config()
	if err != nil {
		return err
	}
	if !settings.Enabled || settings.ManagementMode != playit.ManagementBonghos || !settings.SecretConfigured {
		return errors.New("Bonghos-managed Playit is not enabled and linked")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return playit.RunManagedAgent(ctx, home, store)
}

func executableDir() string {
	p, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return filepath.Dir(p)
}

func runPanel(ctx context.Context, home string) error {
	var resume []int64
	for {
		a, err := app.New(home, webFS())
		if err != nil {
			return err
		}
		var owners int
		if err = a.DB.QueryRow("SELECT COUNT(*) FROM users WHERE role=? AND disabled=0", authorization.RoleOwner).Scan(&owners); err != nil {
			a.Close()
			return err
		}
		if owners == 0 {
			a.Close()
			return errors.New("run bonghos setup to create the Owner account")
		}
		cycle, cancel := context.WithCancel(ctx)
		done := make(chan error, 1)
		ready := make(chan struct{})
		go func() { done <- a.ServeReady(cycle, ready) }()
		select {
		case err := <-done:
			cancel()
			a.Close()
			return err
		case <-ready:
		}
		closeControls, err := localControls(a)
		if err != nil {
			cancel()
			<-done
			a.Close()
			return err
		}
		a.ResumeGames(cycle, resume)
		select {
		case err := <-done:
			closeControls()
			cancel()
			a.Close()
			return err
		case req := <-a.Lifecycle:
			closeControls()
			cancel()
			err := <-done
			a.Close()
			req.Release()
			if err != nil || req.Action == "shutdown" || req.Action == "stop-web" || ctx.Err() != nil {
				return err
			}
			resume = req.Servers
		}
	}
}

func resetCredentials(a *app.App, username string) error {
	u, err := a.Auth.UserByName(username)
	if err != nil {
		return errors.New("no such user")
	}
	fmt.Printf("Replace the password, authenticator and recovery codes for %s (%s)?\n", u.Username, u.Role)
	fmt.Println("This also removes all passkeys, ends sessions and cancels invitations issued by this account.")
	fmt.Print("Type the username to confirm, or press Enter to cancel: ")
	name, err := readInputLine()
	if err != nil || name != u.Username {
		return errors.New("reset canceled")
	}
	password, secret, code, err := promptCredentials(u.Username)
	if err != nil {
		return err
	}
	codes, err := a.Auth.ResetCredentials(u, password, secret, code)
	if err != nil {
		return err
	}
	fmt.Println("Credentials replaced for", u.Username)
	printRecoveryCodes(codes)
	return nil
}

func cmdDownloadApproval(home string, args []string) error {
	if len(args) != 3 || args[0] != "approve" {
		return errors.New("usage: bonghos download approve URL SHA256")
	}
	a, err := app.New(home, nil)
	if err != nil {
		return err
	}
	defer a.Close()
	if err = a.ApproveOfficialDownload(args[1], args[2]); err != nil {
		return err
	}
	fmt.Println("Official download digest approved.")
	return nil
}

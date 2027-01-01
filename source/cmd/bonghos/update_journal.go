package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/app"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

// The update journal makes an interrupted self-update recoverable
// without the candidate panel: it is written durably before the
// installed binary is touched, updated at each phase, and removed
// only once the candidate is verified healthy. Any surviving copy of
// the binary (the Windows update helper, previous.exe, candidate.exe,
// or the Linux safety copy) can run `bonghos --home DIR recover-update`
// to roll back to the previous binary, database snapshot and config.
//
// Phases lag reality if the process dies between a rename and the
// journal update, so recovery decides from the filesystem and the
// installed binary's version, not from the phase alone. Recovery only
// copies the previous binary and snapshot into place, never consumes
// them, so rerunning it after an interrupted recovery is safe.
const (
	updatePhasePrepared           = "prepared"
	updatePhasePreviousMoved      = "previous-moved"
	updatePhaseCandidatePublished = "candidate-published"
	updatePhaseCandidateStarted   = "candidate-started"
	updatePhaseHealthy            = "healthy"
	updatePhaseRecovered          = "recovered"
)

type updateJournal struct {
	Version         int               `json:"version"`
	Platform        string            `json:"platform"`
	Phase           string            `json:"phase"`
	Tag             string            `json:"tag,omitempty"`
	Binary          string            `json:"binary"`
	Previous        string            `json:"previous"`
	Candidate       string            `json:"candidate,omitempty"`
	CandidateSHA256 string            `json:"candidate_sha256,omitempty"`
	SafetyDir       string            `json:"safety_dir"`
	PanelWasActive  bool              `json:"panel_was_active,omitempty"`
	Desktop         bool              `json:"desktop,omitempty"`
	Games           []app.RunningGame `json:"games,omitempty"`
	GameUnits       []string          `json:"game_units,omitempty"`
	StartedAt       string            `json:"started_at"`
	HelperPID       int               `json:"helper_pid,omitempty"`
}

func updateJournalPath(home string) string {
	return filepath.Join(home, config.DirRuntime, "update-journal.json")
}

func writeUpdateJournal(home string, journal *updateJournal) error {
	if journal.StartedAt == "" {
		journal.StartedAt = time.Now().UTC().Format(time.RFC3339)
	}
	journal.Version = 1
	data, err := json.MarshalIndent(journal, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(updateJournalPath(home)), 0o700); err != nil {
		return err
	}
	if err := config.AtomicWrite(updateJournalPath(home), append(data, '\n'), 0o600); err != nil {
		return err
	}
	return syncJournalDir(home)
}

func syncJournalDir(home string) error {
	dir, err := os.Open(filepath.Dir(updateJournalPath(home)))
	if err != nil {
		return err
	}
	defer dir.Close()
	return host.SyncDir(dir, false)
}

// createUpdateJournal writes the initial journal exclusively: two
// update helpers racing must not overwrite each other's record.
func createUpdateJournal(home string, journal *updateJournal) error {
	if journal.StartedAt == "" {
		journal.StartedAt = time.Now().UTC().Format(time.RFC3339)
	}
	journal.Version = 1
	data, err := json.MarshalIndent(journal, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(updateJournalPath(home)), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(updateJournalPath(home)), ".update-journal-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// Link is atomic and exclusive: no empty-journal window, and a
	// racing helper loses instead of overwriting.
	if err := os.Link(tmpName, updateJournalPath(home)); err != nil {
		return err
	}
	return syncJournalDir(home)
}

func readUpdateJournal(home string) (*updateJournal, error) {
	data, err := os.ReadFile(updateJournalPath(home))
	if err != nil {
		return nil, err
	}
	var journal updateJournal
	if err := json.Unmarshal(data, &journal); err != nil {
		return nil, fmt.Errorf("update journal is unreadable (%s): %w", updateJournalPath(home), err)
	}
	if journal.Binary == "" || journal.Previous == "" || journal.SafetyDir == "" ||
		!filepath.IsAbs(journal.Binary) || !filepath.IsAbs(journal.Previous) || !filepath.IsAbs(journal.SafetyDir) {
		return nil, fmt.Errorf("update journal at %s is incomplete; recovery files are named in it for manual recovery", updateJournalPath(home))
	}
	return &journal, nil
}

func removeUpdateJournal(home string) error {
	err := os.Remove(updateJournalPath(home))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// recoveryHooks are the platform pieces recovery cannot do itself:
// stopping a candidate panel that may be running, restarting what was
// running after a rollback, and reading a binary's version.
type recoveryHooks struct {
	stopPanel     func(home string, journal *updateJournal) error
	restart       func(home string, journal *updateJournal) error
	binaryVersion func(path string) (string, error)
}

func parseBinaryVersion(output string) string {
	fields := strings.Fields(output)
	if len(fields) == 0 {
		return ""
	}
	return "v" + strings.TrimPrefix(fields[len(fields)-1], "v")
}

func execBinaryVersion(path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path, "version").Output()
	if err != nil {
		return "", err
	}
	version := parseBinaryVersion(string(output))
	if version == "v" {
		return "", fmt.Errorf("unreadable version output %q", strings.TrimSpace(string(output)))
	}
	return version, nil
}

func fileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// panelExited reports whether no panel is serving this home: the
// panel lease is released when ServeReady returns, which is a
// stronger exit signal than the control pipe closing.
func panelExited(home string) bool {
	release, err := operations.RuntimeLock(home, 0, ".panel.lock")
	if err != nil {
		return false
	}
	release()
	return true
}

// moveFile renames, falling back to copy+remove across devices
// (the executable and the home may live on different volumes).
func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := copyFileAtomic(src, dst, info.Mode().Perm()); err != nil {
		return err
	}
	return os.Remove(src)
}

func copyFileAtomic(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".bonghos-recover-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, dst)
}

// recoverUpdate rolls an interrupted update back. It returns a
// human-readable summary. With accept=true the operator asserts the
// candidate is healthy; recovery then only clears the journal after
// checking the installed binary is the candidate.
func recoverUpdate(home string, accept bool, hooks recoveryHooks) (string, error) {
	if hooks.binaryVersion == nil {
		hooks.binaryVersion = execBinaryVersion
	}
	// Hold the lifecycle lock before reading the journal or stopping
	// anything, so two recoveries (or a recovery and an updater)
	// cannot interleave. The candidate stop path does not need this
	// lock, and restarts happen after it is released because game
	// starts take a shared lease on it.
	var release func()
	var err error
	for attempt := 0; attempt < 100; attempt++ {
		release, err = operations.RuntimeLock(home, 0, ".lifecycle.lock")
		if err == nil {
			break
		}
		if !errors.Is(err, operations.ErrLockBusy) {
			return "", err
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		return "", errors.New("another lifecycle operation is holding the lock; wait for it to finish, then rerun recover-update")
	}
	released := false
	releaseLock := func() {
		if !released {
			released = true
			release()
		}
	}
	defer releaseLock()
	restart := func(journal *updateJournal, summary string) string {
		if hooks.restart != nil && (journal.PanelWasActive || len(journal.Games) > 0 || len(journal.GameUnits) > 0 || journal.Desktop) {
			// Mark recovery complete before restarting, so an
			// interruption after services are back cannot reapply
			// the snapshot over writes made since.
			if journal.Phase != updatePhaseHealthy && journal.Phase != updatePhaseRecovered {
				journal.Phase = updatePhaseRecovered
				if err := writeUpdateJournal(home, journal); err != nil {
					return summary + fmt.Sprintf(" Could not record recovery completion, services not restarted: %v (journal kept; rerun recover-update)", err)
				}
			}
			releaseLock()
			if err := hooks.restart(home, journal); err != nil {
				return summary + fmt.Sprintf(" Restarting what was running reported: %v (journal kept; rerun recover-update)", err)
			}
			summary += " Restarted what was running before the update."
		}
		if err := removeUpdateJournal(home); err != nil {
			return summary + fmt.Sprintf(" Could not clear the journal: %v", err)
		}
		return summary
	}

	journal, err := readUpdateJournal(home)
	if errors.Is(err, os.ErrNotExist) {
		return "No interrupted update journal found; nothing to recover.", nil
	}
	if err != nil {
		return "", err
	}
	if journal.HelperPID > 0 && journal.HelperPID != os.Getpid() && host.Alive(journal.HelperPID) {
		return "", fmt.Errorf("update helper %d is still running; recovery would race it", journal.HelperPID)
	}
	_, binaryErr := os.Stat(journal.Binary)
	binaryMissing := errors.Is(binaryErr, os.ErrNotExist)
	if binaryErr != nil && !binaryMissing {
		return "", binaryErr
	}
	installedVersion, installedHash := "", ""
	if !binaryMissing {
		installedVersion, _ = hooks.binaryVersion(journal.Binary)
		installedHash, _ = fileSHA256(journal.Binary)
	}
	// Candidate identity by hash when recorded: an equal-version
	// rebuild is still a different binary.
	isCandidate := false
	if journal.CandidateSHA256 != "" {
		isCandidate = installedHash == journal.CandidateSHA256
	} else if journal.Tag != "" {
		isCandidate = installedVersion == journal.Tag
	}

	if journal.Phase == updatePhaseRecovered && !accept {
		return restart(journal, "Recovery already completed; journal cleared."), nil
	}
	if accept || journal.Phase == updatePhaseHealthy {
		if binaryMissing {
			return "", fmt.Errorf("cannot accept the update: installed binary %s is missing; run recover-update without --accept to roll back", journal.Binary)
		}
		if (journal.CandidateSHA256 != "" || journal.Tag != "") && !isCandidate {
			return "", fmt.Errorf("cannot accept the update: installed binary reports %q, journal candidate is %s; run recover-update without --accept to roll back", installedVersion, journal.Tag)
		}
		summary := fmt.Sprintf("Update to %s accepted as complete; journal cleared. Safety copies kept at %s.", journal.Tag, journal.SafetyDir)
		if accept {
			if err := removeUpdateJournal(home); err != nil {
				return "", err
			}
			return summary, nil
		}
		return restart(journal, summary), nil
	}

	if !binaryMissing && journal.Phase == updatePhasePrepared && !isCandidate &&
		(installedHash != "" || installedVersion != "") {
		// Died before replacing anything (the previous copy may not
		// even exist yet), but services may already have been
		// stopped: restart what the journal recorded.
		return restart(journal, "The interrupted update had not replaced the installed binary; journal cleared."), nil
	}

	if journal.Phase == updatePhasePrepared {
		_, prevErr := os.Stat(journal.Previous)
		if errors.Is(prevErr, os.ErrNotExist) {
			// Interrupted before safety copies existed; a
			// byte-identical rebuild matching the candidate hash
			// does not mean anything was published.
			if err := removeUpdateJournal(home); err != nil {
				return "", err
			}
			return restart(journal, "The interrupted update had not replaced the installed binary; journal cleared."), nil
		}
	}
	// Stop a candidate panel before touching its binary or database.
	if hooks.stopPanel != nil {
		if err := hooks.stopPanel(home, journal); err != nil {
			return "", fmt.Errorf("could not stop the panel for recovery: %w", err)
		}
	}
	if _, err := os.Stat(journal.Previous); err != nil {
		if binaryMissing && journal.Candidate != "" {
			return "", fmt.Errorf("installed binary and previous copy are both missing; the unverified candidate is at %s and the journal at %s was kept for manual recovery", journal.Candidate, updateJournalPath(home))
		}
		return "", fmt.Errorf("previous binary copy %s is missing; journal kept at %s for manual recovery", journal.Previous, updateJournalPath(home))
	}

	if _, err := hooks.binaryVersion(journal.Previous); err != nil {
		return "", fmt.Errorf("previous binary copy %s is not a runnable Bonghos binary (%v); journal kept for manual recovery", journal.Previous, err)
	}
	candidateRan := journal.Phase == updatePhaseCandidatePublished ||
		journal.Phase == updatePhaseCandidateStarted ||
		(journal.Phase == updatePhasePreviousMoved && !binaryMissing) ||
		isCandidate
	if candidateRan && journal.Phase != updatePhaseCandidateStarted {
		// Persist the decision before mutating anything, so a retry
		// after an interrupted recovery cannot recompute it from a
		// half-restored filesystem and skip the database.
		journal.Phase = updatePhaseCandidateStarted
		if err := writeUpdateJournal(home, journal); err != nil {
			return "", fmt.Errorf("could not persist the recovery phase: %w", err)
		}
	}
	if !binaryMissing {
		failed := filepath.Join(journal.SafetyDir, "failed-binary")
		if _, err := os.Stat(failed); errors.Is(err, os.ErrNotExist) {
			if err := moveFile(journal.Binary, failed); err != nil {
				return "", fmt.Errorf("could not move the candidate binary aside: %w (journal kept for retry)", err)
			}
		}
	}
	if err := copyFileAtomic(journal.Previous, journal.Binary, 0o755); err != nil {
		return "", fmt.Errorf("could not restore the previous binary: %w (journal kept for retry)", err)
	}
	if candidateRan {
		if err := waitDatabaseFree(home); err != nil {
			return "", fmt.Errorf("%w (journal kept for retry)", err)
		}
		if err := restoreSafetyCopies(home, journal); err != nil {
			return "", fmt.Errorf("%w (journal kept for retry)", err)
		}
	}
	return restart(journal, fmt.Sprintf("Rolled back to the previous binary. Safety copies kept at %s.", journal.SafetyDir)), nil
}

// restoreSafetyCopies puts back the database snapshot and config copy
// from the safety directory, moving candidate-era files aside first.
// An existing failed copy is never deleted: on a retry the live file
// is the snapshot copy from the first attempt, and the failed copy
// is the only preserved candidate-era file.
func restoreSafetyCopies(home string, journal *updateJournal) error {
	db := filepath.Join(home, config.FileDatabase)
	snapshot := filepath.Join(journal.SafetyDir, "bonghos.db")
	if _, err := os.Stat(snapshot); err == nil {
		for _, suffix := range []string{"", "-wal", "-shm"} {
			failed := filepath.Join(journal.SafetyDir, "failed.db"+suffix)
			if _, err := os.Stat(failed); err == nil {
				continue
			}
			if err := moveFile(db+suffix, failed); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("could not move the candidate database aside: %w", err)
			}
		}
		if err := copyFileAtomic(snapshot, db, 0o600); err != nil {
			return fmt.Errorf("could not restore the database snapshot: %w", err)
		}
		// No candidate-era WAL may sit beside the restored snapshot.
		for _, suffix := range []string{"-wal", "-shm"} {
			if err := os.Remove(db + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("could not remove the candidate database %s: %w", suffix, err)
			}
		}
	}
	configCopy := filepath.Join(journal.SafetyDir, filepath.Base(config.FileConfig))
	if _, err := os.Stat(configCopy); err == nil {
		if err := copyFileAtomic(configCopy, filepath.Join(home, config.FileConfig), 0o600); err != nil {
			return fmt.Errorf("could not restore the config copy: %w", err)
		}
	}
	return nil
}

// stopJournalGames stops recorded game supervisors, which hold
// their own database connections, using whichever binary copy exists.
func stopJournalGames(home string, journal *updateJournal) error {
	if len(journal.Games) == 0 {
		return nil
	}
	exe := ""
	for _, candidate := range []string{journal.Binary, journal.Previous, journal.Candidate} {
		if candidate != "" {
			if _, err := os.Stat(candidate); err == nil {
				exe = candidate
				break
			}
		}
	}
	if exe == "" {
		return errors.New("no binary copy available to stop recorded games")
	}
	var problems error
	for _, game := range journal.Games {
		if release, err := operations.RuntimeLock(home, game.ID, ".supervisor.lock"); err == nil {
			release()
			continue // not running; do not open the database to ask
		}
		cmd := exec.Command(exe, "--home", home, "server", "stop", "--server", fmt.Sprint(game.ID))
		output, err := cmd.CombinedOutput()
		if err != nil && !strings.Contains(string(output), "not running") {
			problems = errors.Join(problems, fmt.Errorf("could not stop %s: %w", game.Name, err))
		}
	}
	return problems
}

// waitDatabaseFree blocks until no process holds a SQLite write
// transaction, for example an orphaned candidate migration child.
func waitDatabaseFree(home string) error {
	dbPath := filepath.Join(home, config.FileDatabase)
	if _, err := os.Stat(dbPath); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	deadline := time.Now().Add(30 * time.Second)
	var lastSize int64 = -1
	var stableSince time.Time
	for {
		var size int64
		for _, suffix := range []string{"", "-wal"} {
			if info, err := os.Stat(dbPath + suffix); err == nil {
				size += info.Size()
			}
		}
		if size != lastSize {
			lastSize = size
			stableSince = time.Now()
		}
		db, err := sql.Open("sqlite3", "file:"+dbPath+"?_busy_timeout=200")
		if err == nil {
			_, err = db.Exec("BEGIN EXCLUSIVE")
			if err == nil {
				_, _ = db.Exec("ROLLBACK")
				db.Close()
				if time.Since(stableSince) >= 2*time.Second {
					return nil
				}
				time.Sleep(250 * time.Millisecond)
				continue
			}
			db.Close()
			if err != nil && !strings.Contains(err.Error(), "locked") && !strings.Contains(err.Error(), "busy") {
				return nil // not a lock holder; snapshot restore proceeds
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("database is still in use: %w", err)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func cmdRecoverUpdate(home string, args []string) error {
	accept := false
	for _, arg := range args {
		switch arg {
		case "--accept":
			accept = true
		case "help", "-h", "--help":
			fmt.Println("Usage: bonghos recover-update [--accept]")
			fmt.Println("Roll back an interrupted update using its journal, or with --accept mark the installed candidate complete.")
			return nil
		default:
			return fmt.Errorf("usage: bonghos recover-update [--accept]")
		}
	}
	summary, err := recoverUpdate(home, accept, platformRecoveryHooks())
	if summary != "" {
		fmt.Println(summary)
	}
	return err
}

// cmdUpdateJournal lets setup.sh record update phases through the
// candidate binary instead of hand-writing JSON in shell.
func cmdUpdateJournal(home string, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: bonghos update-journal <phase> [--binary P --previous P --candidate P --safety D --tag T --panel-was-active --game-unit U]")
	}
	phase := args[0]
	if phase == "complete" {
		return removeUpdateJournal(home)
	}
	journal, err := readUpdateJournal(home)
	existing := err == nil
	if errors.Is(err, os.ErrNotExist) {
		journal = &updateJournal{Platform: "linux"}
	} else if err != nil {
		return err
	}
	existingSafety := journal.SafetyDir
	journal.Phase = phase
	rest := args[1:]
	for i := 0; i < len(rest); i++ {
		name, value, hasValue := strings.Cut(rest[i], "=")
		if name == "--panel-was-active" {
			journal.PanelWasActive = true
			continue
		}
		if !hasValue {
			i++
			if i >= len(rest) {
				return fmt.Errorf("%s requires a value", name)
			}
			value = rest[i]
		}
		switch name {
		case "--binary":
			journal.Binary = value
		case "--previous":
			journal.Previous = value
		case "--candidate":
			journal.Candidate = value
		case "--candidate-sha256":
			journal.CandidateSHA256 = value
		case "--safety":
			journal.SafetyDir = value
		case "--tag":
			journal.Tag = value
		case "--game-unit":
			journal.GameUnits = append(journal.GameUnits, value)
		case "--helper-pid":
			fmt.Sscanf(value, "%d", &journal.HelperPID)
		default:
			return fmt.Errorf("unknown update-journal flag %q", name)
		}
	}
	if phase == updatePhasePrepared && existing && journal.SafetyDir != existingSafety {
		return errors.New("an update journal already exists; run bonghos recover-update first")
	}
	return writeUpdateJournal(home, journal)
}

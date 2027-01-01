package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/config"
)

type journalFixture struct {
	home, binary, previous, candidate, safety string
	versions                                  map[string]string
	stopped, restarted                        bool
}

func newJournalFixture(t *testing.T, phase, installed string) *journalFixture {
	t.Helper()
	home := t.TempDir()
	if err := config.InitHome(home); err != nil {
		t.Fatal(err)
	}
	f := &journalFixture{home: home, versions: map[string]string{}}
	dir := t.TempDir()
	f.binary = filepath.Join(dir, "bonghos.exe")
	f.previous = filepath.Join(dir, "previous.exe")
	f.candidate = filepath.Join(dir, "candidate.exe")
	f.safety = filepath.Join(home, config.DirTemp, "upgrade-test")
	if err := os.MkdirAll(f.safety, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(path, body string) {
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(f.previous, "old-binary")
	write(f.candidate, "new-binary")
	if installed != "" {
		write(f.binary, installed)
	}
	write(filepath.Join(f.safety, "bonghos.db"), "old-db")
	write(filepath.Join(home, config.FileDatabase), "candidate-db")
	write(filepath.Join(f.safety, "bonghos.toml"), "old-config")
	write(filepath.Join(home, config.FileConfig), "candidate-config")
	f.versions["old-binary"] = "v0.3.1-rc.9"
	f.versions["new-binary"] = "v0.3.1-rc.10"
	journal := &updateJournal{
		Platform: "windows", Phase: phase, Tag: "v0.3.1-rc.10",
		Binary: f.binary, Previous: f.previous, Candidate: f.candidate,
		SafetyDir: f.safety, PanelWasActive: true,
	}
	if err := writeUpdateJournal(home, journal); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *journalFixture) hooks() recoveryHooks {
	return recoveryHooks{
		stopPanel: func(string, *updateJournal) error { f.stopped = true; return nil },
		restart:   func(string, *updateJournal) error { f.restarted = true; return nil },
		binaryVersion: func(path string) (string, error) {
			data, err := os.ReadFile(path)
			if err != nil {
				return "", err
			}
			v, ok := f.versions[strings.TrimSpace(string(data))]
			if !ok {
				return "", errors.New("unreadable binary")
			}
			return v, nil
		},
	}
}

func (f *journalFixture) read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Kill between the two Windows renames: launcher missing, previous in
// staging. Recovery must restore it without touching the database.
func TestRecoverUpdateBinaryMissing(t *testing.T) {
	f := newJournalFixture(t, updatePhasePreviousMoved, "")
	summary, err := recoverUpdate(f.home, false, f.hooks())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(summary, "Rolled back") {
		t.Errorf("summary = %q", summary)
	}
	if got := f.read(t, f.binary); got != "old-binary" {
		t.Errorf("binary = %q", got)
	}
	if got := f.read(t, filepath.Join(f.home, config.FileDatabase)); got != "candidate-db" {
		t.Errorf("database touched before candidate ran: %q", got)
	}
	if _, err := os.Stat(updateJournalPath(f.home)); !os.IsNotExist(err) {
		t.Error("journal not cleared")
	}
	if !f.stopped || !f.restarted {
		t.Errorf("stopped=%v restarted=%v", f.stopped, f.restarted)
	}
}

// Candidate published and ran (DB migrated), then interrupted:
// recovery restores binary, database snapshot and config, and a
// rerun is a no-op because the journal is gone.
func TestRecoverUpdateCandidateStarted(t *testing.T) {
	f := newJournalFixture(t, updatePhaseCandidateStarted, "new-binary")
	if _, err := recoverUpdate(f.home, false, f.hooks()); err != nil {
		t.Fatal(err)
	}
	if got := f.read(t, f.binary); got != "old-binary" {
		t.Errorf("binary = %q", got)
	}
	if got := f.read(t, filepath.Join(f.home, config.FileDatabase)); got != "old-db" {
		t.Errorf("db = %q", got)
	}
	if got := f.read(t, filepath.Join(f.home, config.FileConfig)); got != "old-config" {
		t.Errorf("config = %q", got)
	}
	if got := f.read(t, filepath.Join(f.safety, "failed-binary")); got != "new-binary" {
		t.Errorf("failed binary preserved = %q", got)
	}
	summary, err := recoverUpdate(f.home, false, f.hooks())
	if err != nil || !strings.Contains(summary, "nothing to recover") {
		t.Errorf("rerun = %q, %v", summary, err)
	}
}

// Phase lag: journal still says prepared but the candidate binary is
// installed. That must roll back, not clear the journal.
func TestRecoverUpdatePhaseLaggedPublish(t *testing.T) {
	f := newJournalFixture(t, updatePhasePrepared, "new-binary")
	if _, err := recoverUpdate(f.home, false, f.hooks()); err != nil {
		t.Fatal(err)
	}
	if got := f.read(t, f.binary); got != "old-binary" {
		t.Errorf("binary = %q, want rollback", got)
	}
	if got := f.read(t, filepath.Join(f.home, config.FileDatabase)); got != "old-db" {
		t.Errorf("db = %q, want snapshot", got)
	}
}

// Died before replacing anything: journal cleared, nothing changed.
func TestRecoverUpdatePreparedOnly(t *testing.T) {
	f := newJournalFixture(t, updatePhasePrepared, "old-binary")
	summary, err := recoverUpdate(f.home, false, f.hooks())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(summary, "had not replaced") {
		t.Errorf("summary = %q", summary)
	}
	if got := f.read(t, f.binary); got != "old-binary" {
		t.Errorf("binary = %q", got)
	}
}

// --accept only clears the journal when the candidate is installed.
func TestRecoverUpdateAccept(t *testing.T) {
	f := newJournalFixture(t, updatePhaseCandidateStarted, "new-binary")
	if _, err := recoverUpdate(f.home, true, f.hooks()); err != nil {
		t.Fatal(err)
	}
	if got := f.read(t, f.binary); got != "new-binary" {
		t.Errorf("binary = %q", got)
	}
	g := newJournalFixture(t, updatePhaseCandidateStarted, "old-binary")
	if _, err := recoverUpdate(g.home, true, g.hooks()); err == nil {
		t.Error("accept succeeded with old binary installed")
	}
	if _, err := os.Stat(updateJournalPath(g.home)); err != nil {
		t.Error("journal cleared by refused accept")
	}
}

func TestRecoverUpdatePreparedNoPreviousYet(t *testing.T) {
	f := newJournalFixture(t, updatePhasePrepared, "old-binary")
	if err := os.Remove(f.previous); err != nil {
		t.Fatal(err)
	}
	if _, err := recoverUpdate(f.home, false, f.hooks()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(updateJournalPath(f.home)); !os.IsNotExist(err) {
		t.Error("journal not cleared")
	}
}

func TestParseBinaryVersion(t *testing.T) {
	for in, want := range map[string]string{
		"bonghos 0.3.1-rc.9\n": "v0.3.1-rc.9",
		"bonghos v0.3.1":       "v0.3.1",
		"0.3.1":                "v0.3.1",
		"":                     "",
	} {
		if got := parseBinaryVersion(in); got != want {
			t.Errorf("parseBinaryVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

// Equal-version rebuild: identity is the candidate hash, so accept
// before publication is refused and prepared recovery clears.
func TestRecoverUpdateHashIdentity(t *testing.T) {
	f := newJournalFixture(t, updatePhasePrepared, "old-binary")
	journal, err := readUpdateJournal(f.home)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := fileSHA256(f.candidate)
	if err != nil {
		t.Fatal(err)
	}
	journal.CandidateSHA256 = hash
	journal.Tag = "v0.3.1-rc.9" // same version as installed
	if err := writeUpdateJournal(f.home, journal); err != nil {
		t.Fatal(err)
	}
	if _, err := recoverUpdate(f.home, true, f.hooks()); err == nil {
		t.Error("accept succeeded before candidate publication")
	}
	if _, err := recoverUpdate(f.home, false, f.hooks()); err != nil {
		t.Fatal(err)
	}
	if got := f.read(t, f.binary); got != "old-binary" {
		t.Errorf("binary = %q", got)
	}
	if !f.restarted {
		t.Error("prepared recovery did not restart recorded state")
	}
}

// Package instance models Bonghos server projects. The filesystem remains the
// source of truth for Minecraft files; this store holds metadata only.
package instance

import (
	"database/sql"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
)

var (
	ErrSlugInvalid = errors.New("invalid project slug")
	ErrSlugTaken   = errors.New("a project with this slug already exists")
)

type Instance struct {
	ID               int64  `json:"id"`
	Slug             string `json:"slug"`
	DisplayName      string `json:"display_name"`
	ServerType       string `json:"server_type"`
	SourceType       string `json:"source_type"`
	SourceURLHost    string `json:"source_url_host"`
	MinecraftVersion string `json:"minecraft_version"`
	GameVersion      string `json:"game_version,omitempty"`
	// VersionConfidence/Source describe evidence for the displayed
	// version (confirmed|inferred|unknown). Transient: filled on read,
	// never stored, so a stale guess cannot harden into fact.
	VersionConfidence string `json:"version_confidence,omitempty"`
	VersionSource     string `json:"version_source,omitempty"`
	// VersionDrift is set in memory (never stored) when the files on disk
	// prove a different version than the stored one, e.g. after a manual
	// jar/BDS swap outside the panel.
	VersionDrift                string `json:"version_drift,omitempty"`
	Modloader                   string `json:"modloader"`
	ModloaderVersion            string `json:"modloader_version"`
	ServerDirectory             string `json:"server_directory"` // relative unless external
	ExternalDirectory           bool   `json:"external_directory"`
	ServerDirectoryID           int64  `json:"server_directory_id,omitempty"`
	DirectoryMissing            bool   `json:"directory_missing,omitempty"`
	FolderSizeBytes             *int64 `json:"folder_size_bytes,omitempty"`
	StartupScript               string `json:"startup_script"`
	JavaSelection               string `json:"java_selection"`
	JVMConfigurationSource      string `json:"jvm_configuration_source"`
	JVMXms                      string `json:"jvm_xms"`
	JVMXmx                      string `json:"jvm_xmx"`
	IconRevision                int64  `json:"icon_revision"`
	AutostartEnabled            bool   `json:"autostart_enabled"`
	BootDelaySeconds            int    `json:"boot_delay_seconds"`
	RecoverAfterUncleanShutdown bool   `json:"recover_after_unclean_shutdown"`
	RestartPolicy               string `json:"restart_policy"`
	RestartDelaySeconds         int    `json:"restart_delay_seconds"`
	CreatedAt                   string `json:"created_at"`
	UpdatedAt                   string `json:"updated_at"`
	LastStartedAt               string `json:"last_started_at,omitempty"`
	LastStoppedAt               string `json:"last_stopped_at,omitempty"`
}

// AbsoluteDir returns the absolute server directory for a given home.
func (i *Instance) AbsoluteDir(home string) string {
	if i.ExternalDirectory {
		return i.ServerDirectory
	}
	return filepath.Join(home, filepath.FromSlash(i.ServerDirectory))
}

// ----- slugs -----------------------------------------------------------------

var (
	slugStrip    = regexp.MustCompile(`[^a-z0-9\s-]+`)
	slugHyphens  = regexp.MustCompile(`[\s-]+`)
	slugValidRE  = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)
	maxSlugChars = 64
)

// GenerateSlug derives a directory-safe slug from a display name:
// lowercase ASCII letters, digits and hyphens; whitespace becomes hyphens;
// repeated hyphens collapse; unsupported characters are removed.
func GenerateSlug(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = slugStrip.ReplaceAllString(s, "")
	s = slugHyphens.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > maxSlugChars {
		s = strings.Trim(s[:maxSlugChars], "-")
	}
	return s
}

// ValidateSlug enforces the complete slug policy.
func ValidateSlug(s string) error {
	if s == "" || s == "." || s == ".." {
		return ErrSlugInvalid
	}
	if len(s) > maxSlugChars {
		return ErrSlugInvalid
	}
	if strings.ContainsAny(s, "/\\") || strings.HasPrefix(s, ".") {
		return ErrSlugInvalid
	}
	if !slugValidRE.MatchString(s) {
		return ErrSlugInvalid
	}
	return nil
}

// RelativeDirFor returns the canonical relative directory for a v1 project.
func RelativeDirFor(slug string) string {
	return path.Join(config.ServersJavaModded, slug)
}

// DirectoryFor returns the default relative server directory for a new project.
func DirectoryFor(serverType, slug string) string {
	switch serverType {
	case "", "minecraft-java-modded":
		return RelativeDirFor(slug)
	case "minecraft-java-vanilla":
		return path.Join(config.ServersJavaVanilla, slug)
	case "minecraft-java-paper":
		return path.Join(config.DirServers, "minecraft-java", "paper", slug)
	case "terraria-vanilla":
		return path.Join(config.ServersTerrariaVanilla, slug)
	default:
		return path.Join(config.DirServers, serverType, slug)
	}
}

func (i *Instance) BackupDirectory() string {
	if i.ServerType == "" || i.ServerType == "minecraft-java-modded" {
		return BackupDirFor(i.Slug)
	}
	if i.ServerType == "terraria-vanilla" {
		return path.Join(config.DirBackups, "terraria", "vanilla", i.Slug)
	}
	return path.Join(config.DirBackups, i.ServerType, i.Slug)
}

func BackupDirFor(slug string) string {
	return path.Join(config.BackupsJavaModded, slug)
}

// ----- store -----------------------------------------------------------------

type Store struct{ DB *sql.DB }

// Note: the legacy jvm_extra_args column remains in the schema for
// compatibility but is no longer read or written; it never reached the
// launch command.

func now() string { return time.Now().UTC().Format(time.RFC3339) }

const cols = `id, slug, display_name, server_type, source_type, source_url_host,
 minecraft_version, modloader, modloader_version, server_directory, external_directory,
 startup_script, java_selection, jvm_configuration_source, jvm_xms, jvm_xmx,
 icon_revision, autostart_enabled, boot_delay_seconds, recover_after_unclean_shutdown,
 restart_policy, restart_delay_seconds, created_at, updated_at,
 COALESCE(last_started_at,''), COALESCE(last_stopped_at,''), COALESCE(server_directory_id,0)`

const attachedProject = `(server_directory_id IS NULL OR server_directory_id IN (SELECT id FROM server_directories WHERE linked=1))`

func scan(row interface{ Scan(...any) error }) (*Instance, error) {
	var i Instance
	var ext, auto, recover int
	err := row.Scan(&i.ID, &i.Slug, &i.DisplayName, &i.ServerType, &i.SourceType,
		&i.SourceURLHost, &i.MinecraftVersion, &i.Modloader, &i.ModloaderVersion,
		&i.ServerDirectory, &ext, &i.StartupScript, &i.JavaSelection,
		&i.JVMConfigurationSource, &i.JVMXms, &i.JVMXmx,
		&i.IconRevision, &auto, &i.BootDelaySeconds, &recover,
		&i.RestartPolicy, &i.RestartDelaySeconds, &i.CreatedAt, &i.UpdatedAt,
		&i.LastStartedAt, &i.LastStoppedAt, &i.ServerDirectoryID)
	if err != nil {
		return nil, err
	}
	i.ExternalDirectory = ext != 0
	i.AutostartEnabled = auto != 0
	i.RecoverAfterUncleanShutdown = recover != 0
	return &i, nil
}

func (s *Store) Create(i *Instance) error {
	if err := ValidateSlug(i.Slug); err != nil {
		return err
	}
	if strings.TrimSpace(i.DisplayName) == "" {
		return errors.New("display name is required")
	}
	if i.ServerType == "" {
		i.ServerType = "minecraft-java-modded"
	}
	if i.ServerDirectory == "" {
		i.ServerDirectory = DirectoryFor(i.ServerType, i.Slug)
	}
	if i.RestartPolicy == "" {
		i.RestartPolicy = "on-failure"
	}
	if i.JavaSelection == "" {
		i.JavaSelection = "auto"
	}
	if i.BootDelaySeconds == 0 {
		i.BootDelaySeconds = 30
	}
	if i.RestartDelaySeconds == 0 {
		i.RestartDelaySeconds = 10
	}
	// Recommended defaults for a new project: autostart off, 30s boot delay,
	// recovery after an unclean shutdown on. Callers that want recovery
	// disabled turn it off through Update once the project exists.
	i.RecoverAfterUncleanShutdown = true
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var nextID int64
	err = tx.QueryRow(`UPDATE instance_id_sequence SET last_id=MAX(last_id,COALESCE((SELECT MAX(id) FROM instances),0))+1 WHERE singleton=1 RETURNING last_id`).Scan(&nextID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO instances
		(id, slug, display_name, server_type, source_type, source_url_host, minecraft_version,
		 modloader, modloader_version, server_directory, external_directory, startup_script,
		 java_selection, jvm_configuration_source, jvm_xms, jvm_xmx,
		 autostart_enabled, boot_delay_seconds, recover_after_unclean_shutdown,
		 restart_policy, restart_delay_seconds, created_at, updated_at, server_directory_id)
	VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,NULLIF(?,0))`,
		nextID, i.Slug, i.DisplayName, i.ServerType, i.SourceType, i.SourceURLHost,
		i.MinecraftVersion, i.Modloader, i.ModloaderVersion, i.ServerDirectory,
		b2i(i.ExternalDirectory), i.StartupScript, i.JavaSelection,
		i.JVMConfigurationSource, i.JVMXms, i.JVMXmx,
		b2i(i.AutostartEnabled), i.BootDelaySeconds, b2i(i.RecoverAfterUncleanShutdown),
		i.RestartPolicy, i.RestartDelaySeconds, now(), now(), i.ServerDirectoryID)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return ErrSlugTaken
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	i.ID = nextID
	return nil
}

func (s *Store) ByID(id int64) (*Instance, error) {
	return scan(s.DB.QueryRow(`SELECT `+cols+` FROM instances WHERE id=? AND `+attachedProject, id))
}

func (s *Store) BySlug(serverType, slug string) (*Instance, error) {
	return scan(s.DB.QueryRow(`SELECT `+cols+` FROM instances WHERE server_type=? AND slug=? AND `+attachedProject, serverType, slug))
}

func (s *Store) List() ([]*Instance, error) {
	return s.list(` WHERE ` + attachedProject)
}

// ListReady omits projects reserved by operations that are still setting
// them up. The operations list exposes their progress until setup finishes.
func (s *Store) ListReady() ([]*Instance, error) {
	return s.list(` WHERE ` + attachedProject + `
		AND id NOT IN (
			SELECT instance_id FROM operations
			WHERE instance_id IS NOT NULL
				AND (kind LIKE 'install-%' OR kind LIKE 'import-%' OR kind = 'duplicate-server')
				AND stage NOT IN ('completed', 'failed', 'cancelled')
		)`)
}

func (s *Store) ListIncludingUnlinked() ([]*Instance, error) {
	return s.list("")
}

func (s *Store) list(where string) ([]*Instance, error) {
	rows, err := s.DB.Query(`SELECT ` + cols + ` FROM instances` + where + ` ORDER BY display_name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Instance{}
	for rows.Next() {
		i, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// Update persists mutable metadata fields.
func (s *Store) Update(i *Instance) error {
	_, err := s.DB.Exec(`UPDATE instances SET display_name=?, minecraft_version=?, modloader=?,
		modloader_version=?, startup_script=?, java_selection=?, jvm_configuration_source=?,
		jvm_xms=?, jvm_xmx=?, icon_revision=?, autostart_enabled=?,
		boot_delay_seconds=?, recover_after_unclean_shutdown=?, restart_policy=?,
		restart_delay_seconds=?, updated_at=? WHERE id=?`,
		i.DisplayName, i.MinecraftVersion, i.Modloader, i.ModloaderVersion,
		i.StartupScript, i.JavaSelection, i.JVMConfigurationSource,
		i.JVMXms, i.JVMXmx, i.IconRevision,
		b2i(i.AutostartEnabled), i.BootDelaySeconds, b2i(i.RecoverAfterUncleanShutdown),
		i.RestartPolicy, i.RestartDelaySeconds, now(), i.ID)
	return err
}

// SetDirectory records an explicit storage relocation.
func (s *Store) SetDirectory(i *Instance) error {
	_, err := s.DB.Exec(`UPDATE instances SET server_directory=?,external_directory=?,server_directory_id=NULLIF(?,0),updated_at=? WHERE id=?`,
		i.ServerDirectory, b2i(i.ExternalDirectory), i.ServerDirectoryID, now(), i.ID)
	return err
}

func (s *Store) Delete(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM instances WHERE id=?`, id)
	return err
}

// DeleteLinked removes the server record and suppresses automatic discovery
// of the same folder. Both changes commit together.
func (s *Store) DeleteLinked(id int64, path string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT OR IGNORE INTO ignored_server_folders(path) VALUES (?)`, path); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM instances WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) TouchStarted(id int64) {
	s.DB.Exec(`UPDATE instances SET last_started_at=? WHERE id=?`, now(), id)
}

func (s *Store) TouchStopped(id int64) {
	s.DB.Exec(`UPDATE instances SET last_stopped_at=? WHERE id=?`, now(), id)
}

// ActiveID returns the currently selected instance id (0 when none).
func (s *Store) ActiveID() (int64, error) {
	var v sql.NullInt64
	err := s.DB.QueryRow(`SELECT instance_id FROM active_instance WHERE id=1`).Scan(&v)
	if err != nil {
		return 0, err
	}
	if !v.Valid {
		return 0, nil
	}
	return v.Int64, nil
}

func (s *Store) SetActive(id int64) error {
	if id == 0 {
		_, err := s.DB.Exec(`UPDATE active_instance SET instance_id=NULL WHERE id=1`)
		return err
	}
	if _, err := s.ByID(id); err != nil {
		return fmt.Errorf("instance %d not found", id)
	}
	_, err := s.DB.Exec(`UPDATE active_instance SET instance_id=? WHERE id=1`, id)
	return err
}

func (s *Store) SetDefaultIfEmpty(id int64) error {
	_, err := s.DB.Exec(`UPDATE active_instance SET instance_id=? WHERE id=1 AND instance_id IS NULL`, id)
	return err
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

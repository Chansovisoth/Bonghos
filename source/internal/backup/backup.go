// Package backup implements the Bonghos backup subsystem: portable tar.zst
// archives created via staging, verified with checksums, retained safely and
// restored through staging — never directly over a running server.
package backup

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

type Type string

const (
	TypeFull   Type = "full_server"
	TypeWorld  Type = "world_and_player_data"
	TypeConfig Type = "configuration_only"
)

type Record struct {
	ID                 int64  `json:"id"`
	BackupID           string `json:"backup_id"`
	InstanceID         int64  `json:"instance_id"`
	InstanceSlug       string `json:"instance_slug"`
	DisplayName        string `json:"display_name"`
	BackupType         string `json:"backup_type"`
	ConsistencyMode    string `json:"consistency_mode"`
	TriggerType        string `json:"trigger_type"`
	TriggeredBy        int64  `json:"triggered_by,omitempty"`
	ArchivePath        string `json:"archive_path"`
	ArchiveFormat      string `json:"archive_format"`
	CompressedSize     int64  `json:"compressed_size"`
	UncompressedSize   int64  `json:"uncompressed_size"`
	FileCount          int64  `json:"file_count"`
	ChecksumAlgorithm  string `json:"checksum_algorithm"`
	Checksum           string `json:"checksum"`
	VerificationStatus string `json:"verification_status"`
	Protected          bool   `json:"protected"`
	// SecretBearing flags archives containing credentials
	// (server.properties, Bedrock keys/config, a nested .env, ...).
	// Downloading one is owner-only. The flag is computed from every
	// archived entry at creation and persisted; legacy archives with
	// no stored verdict are scanned once on read.
	SecretBearing bool `json:"secret_bearing"`
	// SecretBearingUnknown marks a legacy archive whose flag has not
	// been classified yet: listings fail closed (SecretBearing true)
	// but the download endpoint classifies on demand, so the UI may
	// still offer the action to non-owners.
	SecretBearingUnknown bool   `json:"secret_bearing_unknown,omitempty"`
	CreatedAt            string `json:"created_at"`
	CompletedAt          string `json:"completed_at,omitempty"`
}

// Manager coordinates backup operations for a Bonghos home.
type Manager struct {
	Home               string
	DB                 *sql.DB
	RestoreReserve     int64
	MaxBytes, MaxFiles int64
	// HytaleSnapshot replaces the live universe for one online backup.
	HytaleSnapshot string
	// BedrockSnapshot is a save-hold snapshot root (containing
	// worlds/<level>/ truncated copies) that replaces the live
	// worlds/ tree for one online Bedrock world/full backup.
	BedrockSnapshot string
}

// legacyScanMu serializes one-time legacy archive classification so
// concurrent readers do not decompress the same archive twice. It is
// package-level because Manager values are copied by callers.
var legacyScanMu sync.Mutex

func now() string { return time.Now().UTC().Format(time.RFC3339) }

// selectPaths chooses paths to include for the backup type. Include/exclude
// patterns extend the defaults; nothing assumes an identical modpack layout.
func selectPaths(serverDir string, t Type, includes, excludes []string, profile game.Profile) ([]string, error) {
	entries, err := os.ReadDir(serverDir)
	if err != nil {
		return nil, err
	}
	excluded := func(name string) bool {
		defaults := []string{".bonghos-restore", ".bonghos-restore-*", "logs", "crash-reports", ".bonghos-tmp", "cache", "libraries/.cache"}
		for _, e := range append(defaults, excludes...) {
			if matched, _ := filepath.Match(e, name); matched || e == name {
				return true
			}
		}
		return false
	}
	var out []string
	if profile.ID == game.Hytale && t == TypeWorld {
		world, err := game.HytaleUniverseDirectory(serverDir)
		if err != nil {
			return nil, err
		}
		name, err := filepath.Rel(serverDir, world)
		if err == nil && !excluded(name) {
			return []string{name}, nil
		}
		return nil, errors.New("nothing to back up for this type")
	}
	if !profile.MinecraftJava && t != TypeFull {
		scope := ScopeConfig
		if t == TypeWorld {
			scope = ScopeWorld
		}
		if t != TypeWorld && t != TypeConfig {
			return nil, fmt.Errorf("unknown backup type %q", t)
		}
		names, err := gameScopePaths(serverDir, profile, scope)
		if err != nil {
			return nil, err
		}
		runtimePrefix, _ := filepath.Rel(serverDir, profile.RuntimeDirectory(serverDir))
		for _, name := range names {
			if profile.ID == game.Hytale && hytaleStateEntry(scope, filepath.Base(name)) &&
				filepath.Dir(name) != runtimePrefix {
				continue
			}
			if !excluded(name) {
				out = append(out, name)
			}
		}
		if len(out) == 0 {
			return nil, errors.New("nothing to back up for this type")
		}
		return out, nil
	}
	switch t {
	case TypeFull:
		for _, e := range entries {
			if excluded(e.Name()) {
				continue
			}
			out = append(out, e.Name())
		}
	case TypeWorld:
		// Full resolved world scope: level-name directory plus exact
		// Paper dimension siblings and bukkit.yml custom worlds.
		candidates := append(minecraft.WorldScope(serverDir), "server.properties",
			"whitelist.json", "ops.json", "banned-players.json", "banned-ips.json",
			"usercache.json")
		candidates = append(candidates, includes...)
		for _, c := range candidates {
			if _, err := os.Stat(filepath.Join(serverDir, c)); err == nil && !excluded(c) {
				out = append(out, c)
			}
		}
	case TypeConfig:
		candidates := append([]string{
			"server.properties", "eula.txt", "user_jvm_args.txt",
			"run.bat", "start.bat", "run.cmd", "start.cmd", "run.sh", "start.sh", "startserver.sh", "server-start.sh", "start-server.sh",
			"config", "defaultconfigs", "kubejs", "scripts", "plugins",
			"bukkit.yml", "spigot.yml", "paper-global.yml", "paper-world-defaults.yml",
			"purpur.yml", "pufferfish.yml", "commands.yml", "help.yml", "permissions.yml",
			"whitelist.json", "ops.json", "banned-players.json", "banned-ips.json",
			"server-icon.png", "variables.txt",
		}, includes...)
		for _, c := range candidates {
			if _, err := os.Stat(filepath.Join(serverDir, c)); err == nil && !excluded(c) {
				out = append(out, c)
			}
		}
	default:
		return nil, fmt.Errorf("unknown backup type %q", t)
	}
	if len(out) == 0 {
		return nil, errors.New("nothing to back up for this type")
	}
	sort.Strings(out)
	return out, nil
}

// AvailableTypes reports which creation options have data in this installation.
func (m *Manager) AvailableTypes(inst *instance.Instance) []Type {
	types := []Type{}
	profile, err := game.Lookup(inst.ServerType)
	if err != nil {
		return types
	}
	root := inst.AbsoluteDir(m.Home)
	for _, kind := range []Type{TypeWorld, TypeFull, TypeConfig} {
		if kind == TypeWorld && profile.MinecraftJava {
			// A legacy Java world backup may include access lists and properties
			// alone. Only offer to create one when the world exists.
			world := filepath.Join(root, minecraft.WorldDir(root))
			if info, err := os.Lstat(world); world == root || err != nil || !info.IsDir() {
				continue
			}
		}
		if _, err := selectPaths(root, kind, nil, nil, profile); err == nil {
			types = append(types, kind)
		}
	}
	return types
}

func (m *Manager) Preview(inst *instance.Instance, kind Type) (files.ArchivePreview, error) {
	preview := files.ArchivePreview{Root: inst.ServerDirectory}
	root := inst.AbsoluteDir(m.Home)
	profile, err := game.Lookup(inst.ServerType)
	if err != nil {
		return preview, err
	}
	paths, err := selectPaths(root, kind, nil, nil, profile)
	if err != nil {
		return preview, err
	}
	for _, path := range paths {
		info, err := os.Lstat(filepath.Join(root, path))
		if err != nil {
			return preview, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if files.ValidateLink(root, path) != nil {
				continue
			}
		} else if !info.IsDir() && !info.Mode().IsRegular() {
			continue
		}
		isDir := info.IsDir()
		preview.Entries = append(preview.Entries, files.ArchiveEntry{Path: filepath.ToSlash(path), IsDir: &isDir})
	}
	if len(preview.Entries) == 0 {
		return preview, errors.New("nothing to back up for this type")
	}
	return preview, nil
}

// StoredPreview uses the archive's own metadata, even if the source was moved
// or changed. Older backups recorded paths without the entry types.
func (m *Manager) StoredPreview(rec *Record) (files.ArchivePreview, error) {
	preview := files.ArchivePreview{Root: rec.BackupID}
	var manifest string
	if err := m.DB.QueryRow("SELECT included_paths FROM backups WHERE backup_id=?", rec.BackupID).Scan(&manifest); err != nil {
		return preview, err
	}
	var entries []files.ArchiveEntry
	if err := json.Unmarshal([]byte(manifest), &entries); err == nil {
		preview.Entries = entries
		return preview, nil
	}
	var paths []string
	if err := json.Unmarshal([]byte(manifest), &paths); err != nil {
		return preview, err
	}
	for _, path := range paths {
		preview.Entries = append(preview.Entries, files.ArchiveEntry{Path: path})
	}
	return preview, nil
}

// Create builds a verified backup for inst. It stages the archive under
// system/temp/staging, verifies it, then moves it into final storage
// atomically. Pruning runs only after success.
func (m *Manager) Create(inst *instance.Instance, t Type, mode, trigger string,
	triggeredBy int64, includes, excludes []string,
	progress func(stage string, done, total int64)) (*Record, error) {
	return m.CreateChecked(context.Background(), inst, t, mode, trigger, triggeredBy, includes, excludes, progress, nil)
}

// CreateChecked checks the game snapshot's ownership before making the archive visible.
func (m *Manager) CreateChecked(ctx context.Context, inst *instance.Instance, t Type, mode, trigger string,
	triggeredBy int64, includes, excludes []string, progress func(stage string, done, total int64), check func() error) (_ *Record, resultErr error) {

	serverDir := inst.AbsoluteDir(m.Home)
	if _, err := os.Stat(serverDir); err != nil {
		return nil, fmt.Errorf("server directory missing: %w", err)
	}
	p, err := game.Lookup(inst.ServerType)
	if err != nil {
		return nil, err
	}
	paths, err := selectPaths(serverDir, t, includes, excludes, p)
	if err != nil {
		return nil, err
	}
	backupID, err := security.RandomToken(8)
	if err != nil {
		return nil, err
	}
	stamp := time.Now().UTC().Format("2006-01-02_15-04-05")
	shortType := map[Type]string{TypeFull: "full", TypeWorld: "world", TypeConfig: "config"}[t]
	relDir := inst.BackupDirectory()

	archiveName := fmt.Sprintf("%s_%s_%s.tar.zst", stamp, shortType, backupID)
	relPath := filepath.Join(relDir, archiveName)
	finalPath := filepath.Join(m.Home, relPath)
	stagingDir := filepath.Join(m.Home, config.DirStaging, "backup-"+backupID)
	if err := os.MkdirAll(stagingDir, 0o700); err != nil {
		return nil, err
	}
	defer os.RemoveAll(stagingDir)
	stagingArchive := filepath.Join(stagingDir, archiveName)
	if _, err := os.Lstat(finalPath); err == nil {
		return nil, fmt.Errorf("refusing to overwrite an existing backup archive at %s", relPath)
	}

	rec := &Record{
		BackupID: backupID, InstanceID: inst.ID, InstanceSlug: inst.Slug,
		DisplayName: inst.DisplayName, BackupType: string(t), ConsistencyMode: mode,
		TriggerType: trigger, TriggeredBy: triggeredBy,
		ArchivePath: filepath.ToSlash(relPath), ArchiveFormat: "tar.zst",
		ChecksumAlgorithm: "sha256", VerificationStatus: "unverified",
		SecretBearing: security.SecretBearingPaths(paths),
		CreatedAt:     now(),
	}
	if _, err := m.DB.Exec(`INSERT INTO backups (backup_id, instance_id, instance_slug,
		display_name, backup_type, consistency_mode, trigger_type, triggered_by,
		archive_path, archive_format, checksum_algorithm, verification_status,
		minecraft_version, modloader, modloader_version, included_paths, created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		rec.BackupID, rec.InstanceID, rec.InstanceSlug, rec.DisplayName, rec.BackupType,
		rec.ConsistencyMode, rec.TriggerType, nullID(rec.TriggeredBy),
		rec.ArchivePath, rec.ArchiveFormat, "sha256", "unverified",
		inst.MinecraftVersion, inst.Modloader, inst.ModloaderVersion,
		jsonList(paths), rec.CreatedAt); err != nil {
		return nil, err
	}
	defer func() {
		if resultErr != nil {
			_, _ = m.DB.Exec(`UPDATE backups SET verification_status='failed' WHERE backup_id=?`, backupID)
		}
	}()

	// Only the update bar needs a size pass. Count exactly the paths being archived.
	var total int64
	if trigger == "pre-update" && progress != nil {
		for _, name := range paths {
			total += files.DirSize(filepath.Join(serverDir, name))
		}
		progress("archiving", 0, total)
	}
	var entries []files.ArchiveEntry
	world := ""
	snapshot := m.HytaleSnapshot
	if m.BedrockSnapshot != "" {
		if p.ID != game.Bedrock || mode != "online" || (t != TypeFull && t != TypeWorld) {
			return nil, errors.New("invalid Bedrock snapshot scope: save-hold snapshots are for online world or full backups")
		}
		if info, err := os.Stat(filepath.Join(m.BedrockSnapshot, "worlds")); err != nil || !info.IsDir() {
			return nil, errors.New("Bedrock save-hold snapshot is missing its worlds directory")
		}
		world = "worlds"
		snapshot = filepath.Join(m.BedrockSnapshot, "worlds")
	}
	if m.HytaleSnapshot != "" {
		if p.ID != game.Hytale || mode != "online" || (t != TypeFull && t != TypeWorld) {
			return nil, errors.New("invalid universe snapshot scope")
		}
		live, err := game.HytaleUniverseDirectory(serverDir)
		if err != nil {
			return nil, err
		}
		world, err = filepath.Rel(serverDir, live)
		if err != nil {
			return nil, err
		}
	}
	var walkedSecrets bool
	uncompressed, count, err := writeTarZst(ctx, stagingArchive, serverDir, paths, total, &entries, &walkedSecrets, progress, world, snapshot, m.archiveLimits())
	if err != nil {
		m.DB.Exec(`UPDATE backups SET verification_status='failed' WHERE backup_id=?`, backupID)
		return nil, err
	}
	// checksum + verification
	if progress != nil {
		progress("verifying", 0, 0)
	}
	sum, csize, err := fileChecksum(stagingArchive)
	if err != nil {
		return nil, err
	}
	vCount, vBytes, archiveSecrets, err := verifyArchive(stagingArchive)
	if err != nil || vCount != count || vBytes != uncompressed {
		m.DB.Exec(`UPDATE backups SET verification_status='failed' WHERE backup_id=?`, backupID)
		if err == nil {
			err = fmt.Errorf("verification mismatch (files %d/%d, bytes %d/%d)", vCount, count, vBytes, uncompressed)
		}
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if check != nil {
		if err := check(); err != nil {
			return nil, err
		}
	}
	// move atomically into final storage
	if err := os.MkdirAll(filepath.Dir(finalPath), 0o755); err != nil {
		return nil, err
	}
	if err := os.Rename(stagingArchive, finalPath); err != nil {
		// cross-device fallback
		tempPath := finalPath + ".partial"
		defer os.Remove(tempPath)
		file, err := os.OpenFile(tempPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, err
		}
		if err := file.Close(); err != nil {
			return nil, err
		}
		if cerr := copyFile(stagingArchive, tempPath); cerr != nil {
			return nil, cerr
		}
		if err := os.Rename(tempPath, finalPath); err != nil {
			return nil, err
		}
		_ = os.Remove(stagingArchive)
	}
	rec.SecretBearing = rec.SecretBearing || archiveSecrets || walkedSecrets
	rec.CompressedSize = csize
	rec.UncompressedSize = uncompressed
	rec.FileCount = count
	rec.Checksum = sum
	rec.VerificationStatus = "verified"
	rec.CompletedAt = now()
	manifest, _ := json.Marshal(entries)
	if _, err := m.DB.Exec(`UPDATE backups SET compressed_size=?, uncompressed_size=?, file_count=?,
		checksum=?, verification_status='verified', completed_at=?, included_paths=?, secret_bearing=? WHERE backup_id=?`,
		csize, uncompressed, count, sum, rec.CompletedAt, string(manifest), b2i(rec.SecretBearing), backupID); err != nil {
		_ = os.Remove(finalPath)
		return nil, err
	}

	// sidecar metadata JSON beside the archive
	meta, _ := json.MarshalIndent(rec, "", "  ")
	metaDir := filepath.Join(m.Home, relDir, "metadata")
	if os.MkdirAll(metaDir, 0o700) == nil {
		_ = config.AtomicWrite(filepath.Join(metaDir, archiveName+".json"), meta, 0o600)
	}
	return rec, nil
}

type cancelReader struct {
	ctx    context.Context
	source io.Reader
	onRead func(int64)
}

func (r cancelReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.source.Read(b)
	if n > 0 && r.onRead != nil {
		r.onRead(int64(n))
	}
	return n, err
}

func writeTarZst(ctx context.Context, dest, baseDir string, paths []string, total int64, included *[]files.ArchiveEntry,
	secretBearing *bool, progress func(string, int64, int64), world, snapshot string, limits files.Limits) (uncompressed int64, count int64, err error) {
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	budget := files.Budget{Limits: limits}
	zw, err := zstd.NewWriter(files.ReserveWriter(f, limits.FreeSpaceReserve), zstd.WithEncoderLevel(zstd.SpeedDefault))
	if err != nil {
		return 0, 0, err
	}
	tw := tar.NewWriter(zw)
	// A single world file can take seconds, while a pack can contain thousands
	// of small files. Report both at the same bounded rate.
	var onRead func(int64)
	if total > 0 && progress != nil {
		var done int64
		last := time.Now()
		onRead = func(n int64) {
			done += n
			if time.Since(last) >= 500*time.Millisecond {
				progress("archiving", done, total)
				last = time.Now()
			}
		}
	}
	// Skip live world files, then walk the verified snapshot under the same
	// archive path. Full backups still list only their original top-level entries.
	replaced := false
	for _, p := range paths {
		p = filepath.Clean(p)
		full := filepath.Join(baseDir, p)
		var walk func(string, string) error
		walk = func(root, prefix string) error {
			return filepath.Walk(root, func(fp string, info os.FileInfo, werr error) error {
				if werr != nil {
					return werr
				}
				if err := ctx.Err(); err != nil {
					return err
				}
				suffix, err := filepath.Rel(root, fp)
				if err != nil {
					return err
				}
				rel := filepath.Join(prefix, suffix)
				if snapshot != "" && root != snapshot && rel == world {
					if !info.IsDir() {
						return errors.New("world directory changed during backup")
					}
					if err := walk(snapshot, world); err != nil {
						return err
					}
					replaced = true
					return filepath.SkipDir
				}
				if snapshot != "" && (rel == "Server/logs" || rel == "Server/.cache") && info.IsDir() {
					return filepath.SkipDir
				}
				if !info.IsDir() && minecraft.IsSessionLock(rel) {
					// Never archive a session lock: restoring one can
					// make the world look owned by a dead process.
					return nil
				}
				if !info.IsDir() && !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
					return nil
				}
				var link string
				if info.Mode()&os.ModeSymlink != 0 {
					if snapshot != "" && root == snapshot {
						return files.ErrUnsafeLink
					}
					link, err = os.Readlink(fp)
					if err != nil {
						return err
					}
					if err := files.ValidateLink(baseDir, rel); err != nil {
						return nil
					}
				}
				hdr, err := tar.FileInfoHeader(info, link)
				if err != nil {
					return err
				}
				hdr.Name = filepath.ToSlash(rel)
				if info.IsDir() {
					hdr.Name += "/"
				}
				if err := budget.Add(hdr.Size); err != nil {
					return err
				}
				if err := tw.WriteHeader(hdr); err != nil {
					return err
				}
				if rel == p {
					isDir := info.IsDir()
					*included = append(*included, files.ArchiveEntry{Path: filepath.ToSlash(rel), IsDir: &isDir})
				}
				if secretBearing != nil && archiveEntrySecret(filepath.ToSlash(rel), link) {
					*secretBearing = true
				}
				if info.Mode().IsRegular() {
					source, name := baseDir, rel
					if snapshot != "" && root == snapshot {
						source, name = snapshot, suffix
					}
					// Classify the resolved target actually opened,
					// not only the walked name: an entry swapped
					// for a symlink to a secret file must flag the
					// archive even under an innocuous header.
					in, err := security.OpenRegularChecked(source, name, func(resolved string) bool {
						if secretBearing != nil {
							if relToBase, err := filepath.Rel(baseDir, resolved); err == nil &&
								security.IsSecretPath(filepath.ToSlash(relToBase)) {
								*secretBearing = true
							} else if snapshot != "" && root == snapshot {
								if relToSnap, err := filepath.Rel(snapshot, resolved); err == nil &&
									security.IsSecretPath(filepath.ToSlash(filepath.Join(world, relToSnap))) {
									*secretBearing = true
								}
							}
						}
						return true
					})
					if err != nil {
						return err
					}
					n, err := io.Copy(tw, cancelReader{ctx: ctx, source: in, onRead: onRead})
					in.Close()
					uncompressed += n
					count++
					if progress != nil && onRead == nil {
						progress("archiving", uncompressed, 0)
					}
					if err != nil {
						return err
					}
				}
				return nil
			})
		}
		err := walk(full, p)
		if err != nil {
			tw.Close()
			zw.Close()
			return 0, 0, err
		}
	}
	if snapshot != "" && !replaced {
		return 0, 0, errors.New("snapshot was not included in the backup")
	}
	if err := tw.Close(); err != nil {
		return 0, 0, err
	}
	if err := zw.Close(); err != nil {
		return 0, 0, err
	}
	if onRead != nil {
		progress("archiving", uncompressed, total)
	}
	return uncompressed, count, f.Sync()
}

// archiveEntrySecret classifies one archived entry by its archive
// path, and a symlink entry by its target resolved against the
// entry's directory.
func archiveEntrySecret(name, linkname string) bool {
	if security.IsSecretPath(name) {
		return true
	}
	if linkname != "" {
		target := linkname
		if !strings.HasPrefix(target, "/") {
			dir := name
			if i := strings.LastIndex(dir, "/"); i >= 0 {
				dir = dir[:i]
			} else {
				dir = ""
			}
			if dir != "" {
				target = dir + "/" + target
			}
		}
		return security.IsSecretPath(target)
	}
	return false
}

// verifyArchive opens the archive and validates the complete file
// listing, classifying every entry for secrets along the way: a
// nested world/data/.env flags the archive even when its top-level
// included roots are clean.
func verifyArchive(path string) (count int64, bytes int64, secretBearing bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, false, err
	}
	defer f.Close()
	zr, err := zstd.NewReader(f)
	if err != nil {
		return 0, 0, false, err
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return count, bytes, secretBearing, nil
		}
		if err != nil {
			return count, bytes, secretBearing, err
		}
		if archiveEntrySecret(hdr.Name, hdr.Linkname) {
			secretBearing = true
		}
		if hdr.Typeflag == tar.TypeReg {
			n, err := io.Copy(io.Discard, tr)
			if err != nil {
				return count, bytes, secretBearing, err
			}
			bytes += n
			count++
		}
	}
}

func fileChecksum(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// Verify re-checks an existing backup's checksum and archive readability.
func (m *Manager) Verify(backupID string) error {
	rec, err := m.GetMetadata(backupID)
	if err != nil {
		return err
	}
	if rec.CompletedAt == "" || rec.ChecksumAlgorithm != "sha256" || len(rec.Checksum) != sha256.Size*2 {
		return errors.New("backup has no completed SHA-256 checksum")
	}
	full, err := m.archivePath(rec)
	if err != nil {
		return err
	}
	sum, _, err := fileChecksum(full)
	if err == nil && sum != rec.Checksum {
		err = fmt.Errorf("checksum mismatch: stored %s, computed %s", rec.Checksum[:12], sum[:12])
	}
	if err == nil {
		var count int64
		count, _, _, err = verifyArchive(full)
		if err == nil && count != rec.FileCount {
			err = fmt.Errorf("file count mismatch: stored %d, found %d", rec.FileCount, count)
		}
	}
	status := "verified"
	if err != nil {
		status = "failed"
	}
	m.DB.Exec(`UPDATE backups SET verification_status=? WHERE backup_id=?`, status, backupID)
	return err
}

// worldNames returns every directory name that could hold the world being
// restored. The archive's own server.properties is authoritative, because
// level-name may have been changed since the backup was taken: reading only
// the destination would look for the new name and silently restore nothing.
// The destination name is included too, so a rename in either direction still
// replaces the live world rather than leaving it beside a stale copy.
func worldNames(stagingDir, destServerDir string, archiveScope ...string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(n string) {
		if n != "" && filepath.IsLocal(n) && n != "." && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	add(minecraft.WorldDir(stagingDir)) // what the archive calls it
	add(minecraft.WorldDir(destServerDir))
	add("world") // the Minecraft default, in case neither file was readable
	for _, name := range minecraft.WorldScope(stagingDir) {
		add(name)
	}
	for _, name := range minecraft.WorldScope(destServerDir) {
		add(name)
	}
	// A world-only archive does not carry bukkit.yml, so a Paper custom
	// world cannot be rediscovered from the destination when its
	// declaration was removed after the backup. The archive's own
	// resolved scope is authoritative: the recorded manifest for
	// world backups, plus any archived top-level directory holding a
	// level.dat (covers full backups restored world-only and archives
	// without a usable manifest).
	for _, name := range archiveScope {
		add(name)
	}
	if entries, err := os.ReadDir(stagingDir); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			if info, err := os.Lstat(filepath.Join(stagingDir, entry.Name(), "level.dat")); err == nil && info.Mode().IsRegular() {
				add(entry.Name())
			}
		}
	}
	return out
}

// archiveWorldScope returns the top-level entries recorded when a
// world backup was created. Only world backups qualify: their
// manifest is exactly the resolved world scope, while a full
// backup's manifest lists everything and would widen a world-only
// restore to plugins and configuration.
func (m *Manager) archiveWorldScope(rec *Record, stagingDir string) []string {
	if rec.BackupType != string(TypeWorld) {
		return nil
	}
	preview, err := m.StoredPreview(rec)
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range preview.Entries {
		name := filepath.ToSlash(entry.Path)
		if name == "" || strings.Contains(name, "/") {
			continue
		}
		// Directories only: the manifest also lists server.properties
		// and access lists, which a world restore must not overwrite.
		if entry.IsDir != nil && !*entry.IsDir {
			continue
		}
		if info, err := os.Lstat(filepath.Join(stagingDir, name)); err != nil || !info.IsDir() {
			continue
		}
		out = append(out, name)
	}
	return out
}

// scopeWants reports whether a top-level entry belongs to the requested
// restore scope. worlds lists the acceptable world directory names.
func scopeWants(scope, name string, worlds []string, isDir ...bool) bool {
	switch scope {
	case ScopeWorld:
		// The world directory itself plus the sibling dimension folders
		// (world_nether, world_the_end) and the player data a world is
		// meaningless without.
		for _, w := range worlds {
			// Exact names only: a <world>_* prefix would swallow
			// unrelated folders such as world_backup_old.
			if name == w || name == w+"_nether" || name == w+"_the_end" {
				return true
			}
		}
		switch name {
		case "playerdata", "stats", "advancements", "usercache.json":
			return true
		}
		return false
	case ScopeConfig:
		for _, w := range worlds {
			if name == w {
				return false // a world directory, whatever its name
			}
		}
		// Everything a world is not: settings, mod configuration and scripts.
		switch name {
		case "server.properties", "eula.txt", "ops.json", "whitelist.json",
			"banned-players.json", "banned-ips.json", "server-icon.png",
			"user_jvm_args.txt", "config", "defaultconfigs", "kubejs", "scripts", "plugins":
			return true
		}
		// Startup scripts and YAML server/plugin configuration are
		// configuration too (bukkit.yml, spigot.yml, paper-*.yml, ...).
		// Suffix matches are files only: a directory named realm.txt
		// is not configuration.
		if len(isDir) > 0 && isDir[0] {
			return false
		}
		return strings.HasSuffix(name, ".bat") || strings.HasSuffix(name, ".cmd") || strings.HasSuffix(name, ".sh") || strings.HasSuffix(name, ".txt") ||
			strings.HasSuffix(name, ".cfg") || strings.HasSuffix(name, ".toml") ||
			strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml")
	default: // ScopeFull
		return true
	}
}

// Restore scopes. NormalizeScope accepts the shorthand the UI and CLI use as
// well as the canonical names, so a caller sending "world" cannot silently fall
// through to a full-server restore.
const (
	ScopeFull   = "full_server"
	ScopeWorld  = "world_only"
	ScopeConfig = "configuration_only"
)

// NormalizeScope maps accepted aliases onto canonical scope names. An empty
// scope stays empty: it means "whatever this archive contains" and is
// resolved against the archive type by ResolveRestoreScope, never silently
// widened to a full restore. Unknown values are rejected rather than
// silently treated as "full_server", because guessing wrong here overwrites a
// live world.
func NormalizeScope(scope string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "":
		return "", nil
	case "full", "full_server", "all":
		return ScopeFull, nil
	case "world", "world_only", "world_and_player_data":
		return ScopeWorld, nil
	case "config", "configuration", "configuration_only":
		return ScopeConfig, nil
	default:
		return "", fmt.Errorf("unknown restore scope %q (use full_server, world_only or configuration_only)", scope)
	}
}

// ResolveRestoreScope is the shared restore-scope boundary for the API,
// the CLI and RestoreMode itself. An omitted scope derives from the
// archive type; an explicit scope broader than (or disjoint from) what
// the archive contains is rejected, so a configuration-only archive can
// never drive a full-server replacement that deletes the world and jar.
func ResolveRestoreScope(backupType, requested string) (string, error) {
	scope, err := NormalizeScope(requested)
	if err != nil {
		return "", err
	}
	var contained string
	switch Type(backupType) {
	case TypeFull:
		contained = ScopeFull
	case TypeWorld:
		contained = ScopeWorld
	case TypeConfig:
		contained = ScopeConfig
	default:
		return "", fmt.Errorf("unknown backup type %q; refusing to guess a restore scope", backupType)
	}
	if scope == "" {
		return contained, nil
	}
	if contained != ScopeFull && scope != contained {
		return "", fmt.Errorf("a %s backup cannot be restored with %s scope; it only contains %s", backupType, scope, contained)
	}
	return scope, nil
}

// Restore modes name the semantics explicitly. Replacement (the default,
// and the only mode used for rollback/update recovery) swaps the whole
// resolved scope: entries absent from the archive are removed, so stale
// dimension siblings cannot resurrect. Merge overlays the archive onto
// the existing scope: files absent from the archive remain. Merge is
// never presented as a rollback.
const (
	ModeReplacement = "replacement"
	ModeMerge       = "merge"
)

// NormalizeMode maps accepted mode names; empty means replacement.
func NormalizeMode(mode string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", ModeReplacement, "replace":
		return ModeReplacement, nil
	case ModeMerge:
		return ModeMerge, nil
	default:
		return "", fmt.Errorf("unknown restore mode %q (use replacement or merge)", mode)
	}
}

// RestoreResult describes what a restore actually did, so callers can report
// it rather than guessing.
type RestoreResult struct {
	Scope string `json:"scope"`
	Mode  string `json:"mode"`
	// RemovedEntries counts live scope entries a replacement-restore
	// removed because the archive did not contain them.
	RemovedEntries int `json:"removed_entries,omitempty"`
	EntriesTaken   int `json:"entries_restored"`
	// WorldName is the world directory the server will use after the restore.
	WorldName string `json:"world_name,omitempty"`
	// LevelNameUpdated is true when server.properties was repointed at the
	// restored world because the live value named a different one.
	LevelNameUpdated bool   `json:"level_name_updated,omitempty"`
	PreviousLevel    string `json:"previous_level_name,omitempty"`
}

// Restore extracts a verified backup into staging, validates paths, then
// replaces the target. The caller guarantees the server is stopped and has
// created an emergency pre-restore backup unless explicitly disabled.
func (m *Manager) Restore(ctx context.Context, rec *Record, target *instance.Instance, scope string) (*RestoreResult, error) {
	return m.RestoreMode(ctx, rec, target, scope, ModeReplacement)
}

// RestoreMode is Restore with explicit merge/replacement semantics.
func (m *Manager) RestoreMode(ctx context.Context, rec *Record, target *instance.Instance, scope, mode string) (_ *RestoreResult, resultErr error) {
	scope, err := ResolveRestoreScope(rec.BackupType, scope)
	if err != nil {
		return nil, err
	}
	mode, err = NormalizeMode(mode)
	if err != nil {
		return nil, err
	}
	profile, err := game.Lookup(target.ServerType)
	if err != nil {
		return nil, err
	}
	if err := m.Verify(rec.BackupID); err != nil {
		return nil, fmt.Errorf("backup failed verification, refusing restore: %w", err)
	}
	archive, err := m.archivePath(rec)
	if err != nil {
		return nil, err
	}
	if err := m.RecoverRestore(target); err != nil {
		return nil, err
	}
	root, err := filepath.EvalSymlinks(target.AbsoluteDir(m.Home))
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp(root, restoreWorkDir+"-")
	if err != nil {
		return nil, err
	}
	journalPath := config.ServerRuntimePath(m.Home, target.ID, ".restore.json")
	_, ino, err := host.Identity(root, info)
	if err != nil {
		return nil, err
	}
	journal := restoreJournal{Root: root, Work: filepath.Base(work), Inode: ino}
	armed := false
	defer func() {
		var err error
		if armed {
			err = m.RecoverRestore(target)
		} else {
			err = files.RemoveTree(work)
		}
		if err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("restore recovery: %w", err))
		}
	}()
	stagingDir := filepath.Join(work, "incoming")
	if err := os.Mkdir(stagingDir, 0o700); err != nil {
		return nil, err
	}
	if err := os.Mkdir(filepath.Join(work, "original"), 0o700); err != nil {
		return nil, err
	}
	if err := files.ExtractContext(ctx, archive, stagingDir, m.archiveLimits(), nil); err != nil {
		return nil, err
	}
	var names []string
	if profile.MinecraftJava {
		entries, err := os.ReadDir(stagingDir)
		if err != nil {
			return nil, err
		}
		worlds := worldNames(stagingDir, root, m.archiveWorldScope(rec, stagingDir)...)
		for _, entry := range entries {
			if !IsRestoreWorkspace(entry.Name()) && scopeWants(scope, entry.Name(), worlds, entry.IsDir()) {
				names = append(names, entry.Name())
			}
		}
	} else {
		names, err = gameScopePaths(stagingDir, profile, scope)
		if err != nil {
			return nil, err
		}
		if profile.ID == game.Bedrock && rec.ConsistencyMode == "online" {
			// A save-hold snapshot captures only the active level.
			// The replacement boundary is the captured levels, not
			// the whole worlds/ tree: inactive levels (and levels
			// created after the backup) must survive the restore.
			names, err = expandCapturedBedrockLevels(stagingDir, names)
			if err != nil {
				return nil, err
			}
		}
		if profile.ID == game.Hytale && scope != ScopeFull {
			names, err = stageHytaleRestore(stagingDir, root, profile, scope, names)
			if err != nil {
				return nil, err
			}
		}
	}
	if scope == ScopeConfig {
		names = slices.DeleteFunc(names, func(name string) bool {
			info, err := os.Lstat(filepath.Join(root, name, "level.dat"))
			return err == nil && info.Mode().IsRegular()
		})
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("nothing in this backup matched the %s scope; no files were changed", scope)
	}
	result := &RestoreResult{Scope: scope, Mode: mode, EntriesTaken: len(names)}
	if scope == ScopeWorld && profile.MinecraftJava {
		archiveWorld, current := minecraft.WorldDir(stagingDir), minecraft.WorldDir(root)
		result.WorldName = archiveWorld
		if archiveWorld != current {
			data, err := security.ReadRegular(root, "server.properties", 2<<20)
			if err != nil {
				return nil, err
			}
			if err := config.AtomicWrite(filepath.Join(stagingDir, "server.properties"), data, 0o640); err != nil {
				return nil, err
			}
			if err := minecraft.WriteProperty(stagingDir, "level-name", archiveWorld); err != nil {
				return nil, err
			}
			names = append(names, "server.properties")
			result.LevelNameUpdated = true
			result.PreviousLevel = current
		}
	}
	var stale []string
	if mode == ModeMerge {
		if err := mergeLiveIntoStaging(root, stagingDir, names); err != nil {
			return nil, err
		}
	} else {
		stale = staleScopeEntries(root, stagingDir, profile, scope, names, m.archiveWorldScope(rec, stagingDir)...)
		if profile.ID == game.Bedrock && rec.ConsistencyMode == "online" {
			// Captured levels replace individually; worlds/ itself
			// is never stale, even if the snapshot captured none.
			stale = slices.DeleteFunc(stale, func(name string) bool { return name == "worlds" })
		}
		result.RemovedEntries = len(stale)
	}
	for _, name := range names {
		if err := ensureRestoreParent(root, name, profile.ID == game.Terraria || profile.ID == game.Bedrock); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Join(work, "original", filepath.Dir(name)), 0o700); err != nil {
			return nil, err
		}
		_, err := os.Lstat(filepath.Join(root, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		journal.Entries = append(journal.Entries, restoreEntry{Name: name, HadOriginal: err == nil})
	}
	for _, name := range stale {
		if err := ensureRestoreParent(root, name, profile.ID == game.Terraria); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Join(work, "original", filepath.Dir(name)), 0o700); err != nil {
			return nil, err
		}
		journal.Entries = append(journal.Entries, restoreEntry{Name: name, HadOriginal: true, RemoveOnly: true})
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := syncDirectory(root); err != nil {
		return nil, err
	}
	if err := syncDirectory(work); err != nil {
		return nil, err
	}
	if err := saveRestoreJournal(journalPath, journal); err != nil {
		return nil, err
	}
	armed = true
	if err := syncDirectory(filepath.Dir(journalPath)); err != nil {
		return nil, err
	}
	for _, entry := range journal.Entries {
		dest := filepath.Join(root, entry.Name)
		if entry.HadOriginal {
			if err := os.Rename(dest, filepath.Join(work, "original", entry.Name)); err != nil {
				return nil, err
			}
		}
		if entry.RemoveOnly {
			continue // replacement-restore: absent from archive, stays removed
		}
		if err := os.Rename(filepath.Join(stagingDir, entry.Name), dest); err != nil {
			return nil, err
		}
	}
	for _, dir := range []string{root, filepath.Join(work, "original"), stagingDir} {
		if err := syncRestoreDirectories(dir, journal.Entries); err != nil {
			return nil, err
		}
	}
	journal.Committed = true
	if err := saveRestoreJournal(journalPath, journal); err != nil {
		return nil, err
	}
	return result, syncDirectory(filepath.Dir(journalPath))
}

// staleScopeEntries lists live entries inside the restore scope that the
// archive does not contain. Replacement-restore removes exactly these;
// merge-restore keeps them. Runtime by-products (logs, caches) are never
// scope entries, even for a full restore.
// expandCapturedBedrockLevels replaces a top-level "worlds" restore
// entry with one entry per level actually present in the staged
// archive, so replacement swaps exactly the captured levels.
func expandCapturedBedrockLevels(stagingDir string, names []string) ([]string, error) {
	var out []string
	for _, name := range names {
		if name != "worlds" {
			out = append(out, name)
			continue
		}
		children, err := os.ReadDir(filepath.Join(stagingDir, "worlds"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, child := range children {
			out = append(out, filepath.Join("worlds", child.Name()))
		}
	}
	return out, nil
}

func staleScopeEntries(root, stagingDir string, profile game.Profile, scope string, names []string, archiveScope ...string) []string {
	taken := map[string]bool{}
	for _, name := range names {
		taken[name] = true
	}
	var live []string
	if profile.MinecraftJava {
		worlds := worldNames(stagingDir, root, archiveScope...)
		if entries, err := os.ReadDir(root); err == nil {
			for _, entry := range entries {
				if scopeWants(scope, entry.Name(), worlds, entry.IsDir()) {
					live = append(live, entry.Name())
				}
			}
		}
	} else if scoped, err := gameScopePaths(root, profile, scope); err == nil {
		live = scoped
	}
	var stale []string
	for _, name := range live {
		if taken[name] || IsRestoreWorkspace(name) {
			continue
		}
		if scope == ScopeConfig {
			if info, err := os.Lstat(filepath.Join(root, name, "level.dat")); err == nil && info.Mode().IsRegular() {
				continue // a live world, whatever its directory is called
			}
		}
		// An ancestor of a taken nested entry (worlds/ for a captured
		// Bedrock level) is partially replaced, never stale: removing
		// it would erase the siblings the restore must preserve.
		ancestor := false
		for takenName := range taken {
			if strings.HasPrefix(takenName, name+string(filepath.Separator)) {
				ancestor = true
				break
			}
		}
		if ancestor {
			continue
		}
		switch name {
		case "logs", "crash-reports", "cache", ".bonghos-tmp":
			continue
		}
		// Nested entries only for Terraria world files, whose scope is
		// file-granular; other games replace at the top level.
		if strings.ContainsRune(name, filepath.Separator) && profile.ID != game.Terraria {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, name)); err == nil {
			stale = append(stale, name)
		}
	}
	sort.Strings(stale)
	return stale
}

// mergeLiveIntoStaging overlays live files that the archive does not
// contain into the staged entries, so the journalled swap produces the
// merged tree atomically. Hardlinks keep it cheap; session locks and
// symlinks are never carried over.
func mergeLiveIntoStaging(root, stagingDir string, names []string) error {
	// Archived restrictive directories (0555) would refuse live-only
	// files during the merge. Relax staged directories, merge, then
	// reapply their modes deepest-first before publish.
	dirModes := map[string]os.FileMode{}
	for _, name := range names {
		staged := filepath.Join(stagingDir, name)
		_ = filepath.WalkDir(staged, func(path string, entry os.DirEntry, err error) error {
			if err == nil && entry.IsDir() {
				if info, err := entry.Info(); err == nil {
					dirModes[path] = info.Mode().Perm()
					_ = os.Chmod(path, 0o700)
				}
			}
			return nil
		})
	}
	defer func() {
		dirs := make([]string, 0, len(dirModes))
		for dir := range dirModes {
			dirs = append(dirs, dir)
		}
		sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
		for _, dir := range dirs {
			_ = os.Chmod(dir, dirModes[dir]&0o755)
		}
	}()
	for _, name := range names {
		live := filepath.Join(root, name)
		staged := filepath.Join(stagingDir, name)
		liveInfo, err := os.Lstat(live)
		if err != nil || !liveInfo.IsDir() {
			continue
		}
		if stagedInfo, err := os.Lstat(staged); err != nil || !stagedInfo.IsDir() {
			continue
		}
		err = filepath.Walk(live, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			rel, err := filepath.Rel(live, path)
			if err != nil || rel == "." {
				return err
			}
			if minecraft.IsSessionLock(rel) || info.Mode()&os.ModeSymlink != 0 {
				if info.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			target := filepath.Join(staged, rel)
			if _, err := os.Lstat(target); err == nil {
				return nil // archive wins
			}
			if info.IsDir() {
				return os.MkdirAll(target, info.Mode().Perm())
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
				return err
			}
			if err := os.Link(path, target); err == nil {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(target, data, info.Mode().Perm())
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// Restore individual .wld files and rollback copies, never an entire folder
// that might also contain other worlds or unrelated files.
func terrariaWorldFiles(root string) ([]string, error) {
	var names []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		name := entry.Name()
		if entry.IsDir() {
			if IsRestoreWorkspace(name) {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		if !terrariaSaveName(name) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		names = append(names, rel)
		return nil
	})
	return names, err
}

func gameScopePaths(root string, profile game.Profile, scope string) ([]string, error) {
	if profile.ID == game.Terraria && scope == ScopeWorld {
		return terrariaWorldFiles(root)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if !IsRestoreWorkspace(name) && gameScope(profile, scope, name) {
			names = append(names, name)
		}
		if profile.ID != game.Hytale || scope == ScopeFull || name != "Server" || !entry.IsDir() {
			continue
		}
		nested, err := os.ReadDir(filepath.Join(root, name))
		if err != nil {
			return nil, err
		}
		for _, child := range nested {
			if hytaleStateEntry(scope, child.Name()) {
				names = append(names, filepath.Join(name, child.Name()))
			}
		}
	}
	if profile.ID == game.Terraria && scope == ScopeConfig {
		props, _ := game.ReadSettings(root, profile)
		if ban, err := game.TerrariaBanlist(root, props); err == nil && !slices.Contains(names, ban) {
			reserved := false
			for _, part := range strings.Split(ban, string(filepath.Separator)) {
				reserved = reserved || IsRestoreWorkspace(part)
			}
			if !reserved {
				names = append(names, ban)
			}
		}
	}
	return names, nil
}

// stageHytaleRestore places scoped game data in the target's active layout.
// Archives made before nested layouts were supported can still restore into
// a nested installation, and exact-layout entries take precedence.
func stageHytaleRestore(staging, root string, profile game.Profile, scope string, names []string) ([]string, error) {
	prefix, err := filepath.Rel(root, profile.RuntimeDirectory(root))
	if err != nil {
		return nil, err
	}
	present := make(map[string]bool, len(names))
	for _, name := range names {
		present[name] = true
	}
	var selected []string
	relocated := false
	for _, name := range names {
		base := filepath.Base(name)
		if !hytaleStateEntry(scope, base) {
			selected = append(selected, name)
			continue
		}
		target := filepath.Join(prefix, base)
		if name != target {
			if present[target] {
				continue
			}
			if err := createStagedRestoreParent(staging, target); err != nil {
				return nil, err
			}
			if err := os.Rename(filepath.Join(staging, name), filepath.Join(staging, target)); err != nil {
				return nil, err
			}
			relocated = true
		}
		selected = append(selected, target)
	}
	if relocated {
		if err := files.ValidateTree(staging); err != nil {
			return nil, err
		}
	}
	return selected, nil
}

func hytaleStateEntry(scope, name string) bool {
	if scope == ScopeWorld {
		return name == "universe"
	}
	return name == "config.json" || name == "permissions.json" || name == "whitelist.json" || name == "bans.json" || name == "mods"
}

func gameScope(p game.Profile, scope, name string) bool {
	if scope == ScopeFull {
		return true
	}
	switch p.ID {
	case game.Bedrock:
		if scope == ScopeWorld {
			return name == "worlds"
		}
		return name == "server.properties" || name == "permissions.json" || name == "allowlist.json" ||
			name == "behavior_packs" || name == "resource_packs" ||
			// Identity and pack configuration: keys/ and config/ (incl.
			// config/default/secrets.json) are secret-bearing, and dev
			// packs are part of the server's configuration.
			name == "keys" || name == "config" ||
			name == "development_behavior_packs" || name == "development_resource_packs"
	case game.Terraria:
		return name == "serverconfig.txt" || name == "server-icon.png"
	case game.Hytale:
		return hytaleStateEntry(scope, name) ||
			(scope == ScopeConfig && (name == "hytale-network.properties" || name == "jvm.options"))
	}
	return false
}

// ----- retention -------------------------------------------------------------

type RetentionPolicy struct {
	MaxCount     int
	MaxAgeDays   int
	MaxStorageMB int64
}

// Prune applies the retention policy: never the last valid backup, never
// protected backups, only verified deletions, audited by the caller.
// Returns the deleted backup IDs.
func (m *Manager) Prune(instanceID int64, p RetentionPolicy) ([]string, error) {
	recs, err := m.List(instanceID)
	if err != nil {
		return nil, err
	}
	// oldest first
	sort.Slice(recs, func(i, j int) bool { return recs[i].CreatedAt < recs[j].CreatedAt })
	validCount := 0
	for _, r := range recs {
		if r.VerificationStatus == "verified" {
			validCount++
		}
	}
	deletable := func(r *Record) bool {
		if r.Protected || r.VerificationStatus != "verified" {
			return false
		}
		return validCount > 1 // never delete the last valid backup
	}
	var deleted []string
	var totalBytes int64
	for _, r := range recs {
		totalBytes += r.CompressedSize
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -p.MaxAgeDays)
	remaining := len(recs)
	for _, r := range recs {
		reason := ""
		switch {
		case p.MaxAgeDays > 0 && r.CreatedAt < cutoff.Format(time.RFC3339):
			reason = "age"
		case p.MaxCount > 0 && remaining > p.MaxCount:
			reason = "count"
		case p.MaxStorageMB > 0 && totalBytes > p.MaxStorageMB<<20:
			reason = "storage"
		}
		if reason == "" || !deletable(r) {
			continue
		}
		if err := m.Delete(r.BackupID); err != nil {
			continue
		}
		deleted = append(deleted, r.BackupID)
		validCount--
		remaining--
		totalBytes -= r.CompressedSize
	}
	return deleted, nil
}

// Delete removes an archive (path-validated) and its metadata.
func (m *Manager) Delete(backupID string) error {
	rec, err := m.GetMetadata(backupID)
	if err != nil {
		return err
	}
	if rec.Protected {
		return errors.New("backup is protected")
	}
	full, err := m.archivePath(rec)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	os.Remove(filepath.Join(filepath.Dir(full), "metadata", filepath.Base(full)+".json"))
	_, err = m.DB.Exec(`DELETE FROM backups WHERE backup_id=?`, backupID)
	return err
}

func (m *Manager) archivePath(rec *Record) (string, error) {
	root := filepath.Join(m.Home, config.DirBackups)
	full, err := security.SafeJoin(m.Home, rec.ArchivePath)
	if err != nil || !security.WithinRoot(root, full) || full == root {
		return "", errors.New("invalid backup archive path")
	}
	return security.EvalWithinRoot(root, full)
}

func (m *Manager) Get(backupID string) (*Record, error) {
	rec, err := scanRec(m.DB.QueryRow(`SELECT `+recCols+` FROM backups WHERE backup_id=?`, backupID))
	if err != nil {
		return nil, err
	}
	m.fillSecretBearing([]*Record{rec}, true)
	return rec, nil
}

// GetMetadata is Get without legacy archive classification: the flag
// fails closed for unclassified archives. Use it where the flag is
// not the decision (ownership checks, deletion) so those paths never
// decompress an archive.
func (m *Manager) GetMetadata(backupID string) (*Record, error) {
	rec, err := scanRec(m.DB.QueryRow(`SELECT `+recCols+` FROM backups WHERE backup_id=?`, backupID))
	if err != nil {
		return nil, err
	}
	m.fillSecretBearing([]*Record{rec}, false)
	return rec, nil
}

// fillSecretBearing resolves each backup's secret-bearing flag. The
// stored per-entry verdict (migration 0045) is authoritative, with the
// recorded top-level included paths as a floor. A legacy archive with
// no stored verdict and a clean top-level manifest fails closed in
// listings (scan=false: listing must not decompress archives) and is
// scanned entry by entry once on single-record read (scan=true), the
// verdict persisted; an unreadable manifest or archive fails closed
// (flagged, verdict not persisted).
func (m *Manager) fillSecretBearing(recs []*Record, scan bool) {
	for _, rec := range recs {
		var manifest string
		var stored *int64
		if err := m.DB.QueryRow("SELECT included_paths, secret_bearing FROM backups WHERE backup_id=?",
			rec.BackupID).Scan(&manifest, &stored); err != nil {
			rec.SecretBearing = true
			continue
		}
		manifestSecret, manifestOK := manifestSecretBearing(manifest)
		if stored != nil {
			rec.SecretBearing = *stored != 0 || manifestSecret
			continue
		}
		if !manifestOK || manifestSecret {
			rec.SecretBearing = true
			if manifestOK {
				m.persistSecretBearing(rec.BackupID, true)
			}
			continue
		}
		if !scan {
			rec.SecretBearing = true
			rec.SecretBearingUnknown = true
			continue
		}
		legacyScanMu.Lock()
		// Another reader may have classified it while we waited.
		var again *int64
		if err := m.DB.QueryRow("SELECT secret_bearing FROM backups WHERE backup_id=?",
			rec.BackupID).Scan(&again); err == nil && again != nil {
			legacyScanMu.Unlock()
			rec.SecretBearing = *again != 0
			continue
		}
		secret, err := m.scanArchiveSecrets(rec)
		if err == nil {
			m.persistSecretBearing(rec.BackupID, secret)
		}
		legacyScanMu.Unlock()
		if err != nil {
			rec.SecretBearing = true
			continue
		}
		rec.SecretBearing = secret
	}
}

func manifestSecretBearing(manifest string) (secret, ok bool) {
	var entries []files.ArchiveEntry
	if err := json.Unmarshal([]byte(manifest), &entries); err == nil {
		paths := make([]string, 0, len(entries))
		for _, entry := range entries {
			paths = append(paths, entry.Path)
		}
		return security.SecretBearingPaths(paths), true
	}
	var paths []string
	if err := json.Unmarshal([]byte(manifest), &paths); err != nil {
		return true, false
	}
	return security.SecretBearingPaths(paths), true
}

func (m *Manager) persistSecretBearing(backupID string, secret bool) {
	_, _ = m.DB.Exec(`UPDATE backups SET secret_bearing=? WHERE backup_id=? AND secret_bearing IS NULL`,
		b2i(secret), backupID)
}

// scanArchiveSecrets classifies every entry header of a stored
// archive, stopping at the first secret-bearing entry.
func (m *Manager) scanArchiveSecrets(rec *Record) (bool, error) {
	file, err := m.OpenArchive(rec)
	if err != nil {
		return false, err
	}
	defer file.Close()
	zr, err := zstd.NewReader(file)
	if err != nil {
		return false, err
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if archiveEntrySecret(hdr.Name, hdr.Linkname) {
			return true, nil
		}
	}
}

// OpenArchive opens the stored archive without reading it into memory.
func (m *Manager) OpenArchive(rec *Record) (*os.File, error) {
	root := filepath.Join(m.Home, config.DirBackups)
	full, err := security.SafeJoin(m.Home, rec.ArchivePath)
	if err != nil || !security.WithinRoot(root, full) || full == root {
		return nil, errors.New("invalid backup archive path")
	}
	rel, err := filepath.Rel(root, full)
	if err != nil {
		return nil, err
	}
	return security.OpenRegular(root, rel)
}

const recCols = `id, backup_id, COALESCE(instance_id,0), instance_slug, display_name,
 backup_type, consistency_mode, trigger_type, COALESCE(triggered_by,0), archive_path,
 archive_format, compressed_size, uncompressed_size, file_count, checksum_algorithm,
 checksum, verification_status, protected, created_at, COALESCE(completed_at,'')`

func scanRec(row interface{ Scan(...any) error }) (*Record, error) {
	var r Record
	var prot int
	err := row.Scan(&r.ID, &r.BackupID, &r.InstanceID, &r.InstanceSlug, &r.DisplayName,
		&r.BackupType, &r.ConsistencyMode, &r.TriggerType, &r.TriggeredBy, &r.ArchivePath,
		&r.ArchiveFormat, &r.CompressedSize, &r.UncompressedSize, &r.FileCount,
		&r.ChecksumAlgorithm, &r.Checksum, &r.VerificationStatus, &prot,
		&r.CreatedAt, &r.CompletedAt)
	if err != nil {
		return nil, err
	}
	r.Protected = prot != 0
	return &r, nil
}

func (m *Manager) List(instanceID int64) ([]*Record, error) {
	q := `SELECT ` + recCols + ` FROM backups`
	var args []any
	if instanceID > 0 {
		q += ` WHERE instance_id=?`
		args = append(args, instanceID)
	}
	q += ` ORDER BY created_at DESC`
	rows, err := m.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Record{}
	for rows.Next() {
		r, err := scanRec(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	m.fillSecretBearing(out, false)
	return out, nil
}

func (m *Manager) SetProtected(backupID string, protected bool) error {
	_, err := m.DB.Exec(`UPDATE backups SET protected=? WHERE backup_id=?`, b2i(protected), backupID)
	return err
}

func jsonList(v []string) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	// OpenFile permissions apply only on creation: an existing wider
	// destination must be tightened, and a tighter one never widened.
	mode := os.FileMode(0o600)
	if info, err := os.Stat(dst); err == nil {
		mode &= info.Mode().Perm()
		_ = os.Chmod(dst, mode|0o200)
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Chmod(mode); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func (m *Manager) archiveLimits() files.Limits {
	return files.Limits{MaxBytes: m.MaxBytes, MaxFiles: m.MaxFiles, FreeSpaceReserve: m.RestoreReserve}
}

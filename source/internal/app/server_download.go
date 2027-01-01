package app

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

func (a *App) handleServerDownload(w http.ResponseWriter, r *http.Request) {
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if r.URL.Query().Get("preview") == "true" {
		if err := a.checkStorage(inst); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		entries, err := os.ReadDir(inst.AbsoluteDir(a.Home))
		if err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		preview := files.ArchivePreview{Root: inst.ServerDirectory, Entries: make([]files.ArchiveEntry, 0, len(entries))}
		for _, entry := range entries {
			if backup.IsRestoreWorkspace(entry.Name()) {
				continue
			}
			isDir := entry.IsDir()
			preview.Entries = append(preview.Entries, files.ArchiveEntry{Path: entry.Name(), IsDir: &isDir})
		}
		writeJSON(w, http.StatusOK, preview)
		return
	}
	// Secret classification happens inside the locked zip walk
	// (writeZipRoots), not in a pre-lock scan the tree could change
	// under: a whole-server archive with secret-bearing files is
	// owner-only.
	release, err := operations.WaitServerLock(r.Context(), a.Home, inst.ID)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	defer release()
	offline, err := a.lockOffline(inst.ID)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	defer offline()
	if err := a.checkStorage(inst); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	slot, err := a.workSlot(r.Context())
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	defer slot()
	tmp, err := os.CreateTemp(filepath.Join(a.Home, config.DirStaging), "server-download-*.zip")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if err := writeProjectZip(r, tmp, inst.AbsoluteDir(a.Home), "", a.archiveLimits(), isOwnerRole(r)); err != nil {
		if errors.Is(err, errSecretDownload) {
			writeErr(w, http.StatusForbidden, errors.New("this server contains secret files; the whole-server download is owner-only"))
			return
		}
		writeErr(w, http.StatusInternalServerError, fmt.Errorf("could not create server archive: %w", err))
		return
	}
	if err := a.checkStorage(inst); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if err := tmp.Sync(); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	info, err := tmp.Stat()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", inst.Slug+"-server.zip"))
	http.ServeContent(w, r, inst.Slug+"-server.zip", info.ModTime(), tmp)
}

// errSecretDownload aborts a zip walk that reached a secret-bearing
// entry for a non-owner. The partial archive is discarded by callers.
var errSecretDownload = errors.New("archive contains secret files")

// serverContainsSecrets walks the whole tree (metadata only, early exit)
// for any secret-bearing path: credentials hide in plugins/, config/,
// nested .env or key files, not only the well-known root locations. A
// walk error fails closed.
func serverContainsSecrets(root string) bool {
	return selectedContainsSecrets(root, root)
}

// selectedContainsSecrets classifies a selected subtree by its
// project-relative paths, including the selected root itself: a
// Terraria .wld under config/ is secret-bearing even though the scan
// root is the file, and entries under a selected world classify as
// world/... rather than by their in-world names alone.
func selectedContainsSecrets(projectRoot, selected string) bool {
	selectedRel, err := filepath.Rel(projectRoot, selected)
	if err != nil || selectedRel == ".." ||
		strings.HasPrefix(selectedRel, ".."+string(filepath.Separator)) {
		return true
	}
	if selectedRel != "." && security.IsSecretPath(filepath.ToSlash(selectedRel)) {
		return true
	}
	found := false
	err = filepath.Walk(selected, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(selected, path)
		if err != nil {
			return err
		}
		projectRel := selectedRel
		if rel != "." {
			projectRel = filepath.Join(selectedRel, rel)
		}
		if projectRel != "." && security.IsSecretPath(filepath.ToSlash(projectRel)) {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found || err != nil
}

// zipRoot is one archived root: root on disk, prefix inside the zip,
// and projectRel, the root's project-relative path used for secret
// classification ("" for a whole-server archive).
type zipRoot struct{ root, prefix, projectRel, projectRoot string }

func writeProjectZip(r *http.Request, dest *os.File, root, prefix string, limits files.Limits, allowSecrets bool) error {
	return writeZipRoots(r, dest, []zipRoot{{root, prefix, "", root}}, limits, allowSecrets)
}

// writeZipRoots archives several directory roots (a world scope: main
// world plus dimension siblings) into one zip, each under its own name.
// session.lock is never archived.
func writeZipRoots(r *http.Request, dest *os.File, roots []zipRoot, limits files.Limits, allowSecrets bool) error {
	budget := files.Budget{Limits: limits}
	archive := zip.NewWriter(files.ReserveWriter(dest, limits.FreeSpaceReserve))
	for _, zr := range roots {
		root, prefix := zr.root, zr.prefix
		err := filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if err := r.Context().Err(); err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil || (rel == "." && info.IsDir()) {
				return err
			}
			if !info.IsDir() && minecraft.IsSessionLock(rel) {
				return nil
			}
			if prefix == "" && filepath.Dir(rel) == "." && backup.IsRestoreWorkspace(rel) {
				if info.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if !allowSecrets {
				projectRel := zr.projectRel
				if rel != "." {
					projectRel = filepath.Join(projectRel, rel)
				}
				if projectRel != "" && projectRel != "." &&
					security.IsSecretPath(filepath.ToSlash(projectRel)) {
					return errSecretDownload
				}
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("server contains a symbolic link: %s", rel)
			}
			if !info.IsDir() && !info.Mode().IsRegular() {
				return fmt.Errorf("server contains an unsupported file: %s", rel)
			}
			var size int64
			if !info.IsDir() {
				size = info.Size()
			}
			if err := budget.Add(size); err != nil {
				return err
			}
			header, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			header.Name = filepath.ToSlash(filepath.Join(prefix, rel))
			if info.IsDir() {
				header.Name += "/"
			} else {
				header.Method = zip.Deflate
			}
			writer, err := archive.CreateHeader(header)
			if err != nil || info.IsDir() {
				return err
			}
			base := root
			if rel == "." {
				base, rel = filepath.Dir(root), filepath.Base(root)
			}
			// Classify the resolved target at open time too: an
			// entry swapped for a symlink to a secret file after
			// the walk check must not slip through.
			file, err := security.OpenRegularChecked(base, rel, func(resolved string) bool {
				projectRoot := zr.projectRoot
				if resolvedRoot, err := filepath.EvalSymlinks(projectRoot); err == nil {
					projectRoot = resolvedRoot
				}
				relToProject, err := filepath.Rel(projectRoot, resolved)
				if err != nil || relToProject == ".." ||
					strings.HasPrefix(relToProject, ".."+string(filepath.Separator)) {
					return false
				}
				return allowSecrets || !security.IsSecretPath(filepath.ToSlash(relToProject))
			})
			if errors.Is(err, security.ErrSecretPath) {
				return errSecretDownload
			}
			if err != nil {
				return err
			}
			_, copyErr := io.CopyN(writer, file, size)
			return errors.Join(copyErr, file.Close())
		})
		if err != nil {
			_ = archive.Close()
			return err
		}
	}
	return archive.Close()
}

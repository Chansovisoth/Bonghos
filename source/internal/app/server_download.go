package app

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/files"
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
	release, err := operations.ServerLock(a.Home, inst.ID)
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
	if err := writeServerZip(r, tmp, inst.AbsoluteDir(a.Home)); err != nil {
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

func writeServerZip(r *http.Request, dest *os.File, root string) error {
	return writeProjectZip(r, dest, root, "")
}

func writeProjectZip(r *http.Request, dest *os.File, root, prefix string) error {
	archive := zip.NewWriter(dest)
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
		if prefix == "" && filepath.Dir(rel) == "." && backup.IsRestoreWorkspace(rel) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("server contains a symbolic link: %s", rel)
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("server contains an unsupported file: %s", rel)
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
		file, err := security.OpenRegular(base, rel)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(writer, file)
		return errors.Join(copyErr, file.Close())
	})
	if err != nil {
		_ = archive.Close()
		return err
	}
	return archive.Close()
}

package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

func (a *App) watchLinkedDirectories(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	seen := make(map[int64]string)
	for {
		unlock, err := operations.RuntimeLock(a.Home, 0, ".link.lock")
		if err == nil {
			dirs, listErr := a.linkedDirectories()
			if listErr == nil {
				for _, dir := range dirs {
					if !dir.Linked {
						continue
					}
					result, scanErr := a.scanLinkedDirectory(dir, true)
					if scanErr != nil {
						continue
					}
					key := fmt.Sprint(result.Candidates)
					previous, known := seen[dir.ID]
					seen[dir.ID] = key
					if result.Added > 0 || (known && previous != key) {
						a.Hub.Broadcast("servers", "directories_changed", map[string]any{"directory_id": dir.ID})
					}
				}
			}
			unlock()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type linkedDirectory struct {
	ID         int64  `json:"id"`
	Path       string `json:"path"`
	Linked     bool   `json:"linked"`
	UnlinkedAt string `json:"unlinked_at,omitempty"`
	mount      string
}

type directoryCandidate struct {
	Folder     string `json:"folder"`
	ServerType string `json:"server_type,omitempty"`
}

type directoryDiscovery struct {
	linkedDirectory
	Candidates []directoryCandidate `json:"candidates"`
	Added      int                  `json:"added"`
	Skipped    int                  `json:"skipped"`
}

const directoryColumns = "id,path,linked,COALESCE(unlinked_at,''),mount_identity"

func (d *linkedDirectory) scan(row interface{ Scan(...any) error }) error {
	return row.Scan(&d.ID, &d.Path, &d.Linked, &d.UnlinkedAt, &d.mount)
}

func (a *App) linkedDirectories() ([]linkedDirectory, error) {
	rows, err := a.DB.Query("SELECT " + directoryColumns + " FROM server_directories WHERE linked=1 OR datetime(unlinked_at)>datetime('now','-1 day') ORDER BY path")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	directories := []linkedDirectory{}
	for rows.Next() {
		var d linkedDirectory
		if err := d.scan(rows); err != nil {
			return nil, err
		}
		directories = append(directories, d)
	}
	return directories, rows.Err()
}

func (a *App) directoryRoot(path string) (string, error) {
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "\x00\r\n") {
		return "", errors.New("enter an absolute directory path")
	}
	root, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if err := protectInternalStorage(a.Home, root); err != nil {
		return "", err
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("path is not a directory")
	}
	return root, nil
}

func (a *App) directoryByRequest(r *http.Request) (linkedDirectory, error) {
	var dir linkedDirectory
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return dir, sql.ErrNoRows
	}
	err = dir.scan(a.DB.QueryRow("SELECT "+directoryColumns+" FROM server_directories WHERE id=?", id))
	return dir, err
}

func (a *App) checkLinkedRoot(dir linkedDirectory) error {
	root, err := a.directoryRoot(dir.Path)
	if err != nil {
		return err
	}
	if root != dir.Path {
		return errors.New("the linked directory now points to a different path")
	}
	mount, err := mountFor(root)
	if err != nil {
		return err
	}
	if dir.mount != "" && mount != dir.mount {
		return errors.New("waiting for the linked filesystem")
	}
	return nil
}

func (a *App) directoryChild(dir linkedDirectory, folder string) (string, os.FileInfo, error) {
	if !filepath.IsLocal(folder) || filepath.Base(folder) != folder || strings.HasPrefix(folder, ".") {
		return "", nil, errors.New("choose a folder directly inside the linked directory")
	}
	path := filepath.Join(dir.Path, folder)
	info, err := os.Lstat(path)
	if err != nil {
		return "", nil, err
	}
	if !info.IsDir() {
		return "", nil, errors.New("choose a folder directly inside the linked directory")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return "", nil, errors.New("the server folder changed during discovery")
	}
	if err := protectInternalStorage(a.Home, path); err != nil {
		return "", nil, err
	}
	return path, info, nil
}

func (a *App) linkedFolderOwner(path string, info os.FileInfo, projects []*instance.Instance, exclude int64) (*instance.Instance, bool) {
	for _, project := range projects {
		if project.ID == exclude {
			continue
		}
		registered, err := canonicalPathAllowMissing(project.AbsoluteDir(a.Home))
		if err != nil {
			registered = project.AbsoluteDir(a.Home)
		}
		if registered == path {
			return project, true
		}
		if security.WithinRoot(path, registered) || security.WithinRoot(registered, path) {
			return project, false
		}
		if current, err := os.Stat(registered); err == nil && os.SameFile(current, info) {
			return project, false
		}
	}
	return nil, false
}

func (a *App) registerLinkedFolder(dir linkedDirectory, folder, path string, profile game.Profile) (*instance.Instance, error) {
	if err := profile.CheckLinkedFiles(path); err != nil {
		return nil, err
	}
	if len(minecraft.FindRunningJavaIn(path)) != 0 {
		return nil, errors.New("stop the existing Java process before linking this folder")
	}
	project := &instance.Instance{
		DisplayName: folder, ServerType: profile.ID, SourceType: "external-directory-link",
		ServerDirectory: path, ExternalDirectory: true, ServerDirectoryID: dir.ID,
	}
	project.StartupScript, project.Modloader = linkedStartup(profile, path)
	base := instance.GenerateSlug(folder)
	if base == "" {
		base = "server"
	}
	project.Slug = base
	for suffix := 2; ; suffix++ {
		err := a.Instances.Create(project)
		if err == nil {
			break
		}
		if !errors.Is(err, instance.ErrSlugTaken) {
			return nil, err
		}
		tail := strconv.Itoa(suffix)
		prefix := base[:min(len(base), 48-len(tail))]
		project.Slug = strings.TrimRight(prefix, "-") + "-" + tail
	}
	if err := a.recordMount(project); err != nil {
		return nil, errors.Join(err, a.Instances.Delete(project.ID))
	}
	_ = a.Instances.SetDefaultIfEmpty(project.ID)
	return project, nil
}

func linkedStartup(profile game.Profile, path string) (script, modloader string) {
	if profile.ID == game.ModdedJava {
		if candidates, _ := minecraft.DetectStartupScripts(path, 1); len(candidates) > 0 {
			return candidates[0].Path, candidates[0].Modloader
		}
	}
	return "", ""
}

func (a *App) scanLinkedDirectory(dir linkedDirectory, auto bool) (directoryDiscovery, error) {
	result := directoryDiscovery{linkedDirectory: dir, Candidates: []directoryCandidate{}}
	if err := a.checkLinkedRoot(dir); err != nil {
		return result, err
	}
	entries, err := os.ReadDir(dir.Path)
	if err != nil {
		return result, err
	}
	projects, err := a.Instances.ListIncludingUnlinked()
	if err != nil {
		return result, err
	}
	pending := make(map[string]bool)
	for _, move := range a.pendingServerMoves() {
		pending[move.Source] = true
		pending[move.Destination] = true
	}
	if auto {
		// Keep automatic scans from recreating a server the operator removed.
		// Manual folder discovery still offers it for explicit linking.
		ignored, err := a.ignoredServerFolders()
		if err != nil {
			return result, err
		}
		for _, path := range ignored {
			pending[path] = true
		}
	}
	for _, entry := range entries {
		if pending[filepath.Join(dir.Path, entry.Name())] || !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		path, info, err := a.directoryChild(dir, entry.Name())
		if err != nil {
			result.Skipped++
			continue
		}
		if owner, exact := a.linkedFolderOwner(path, info, projects, 0); owner != nil {
			if auto && exact && owner.ExternalDirectory && owner.ServerDirectoryID == 0 && a.checkStorage(owner) == nil {
				owner.ServerDirectoryID = dir.ID
				if err := a.Instances.SetDirectory(owner); err == nil {
					result.Added++
				} else {
					result.Skipped++
				}
			}
			if auto && exact && owner.ServerDirectoryID == dir.ID && a.checkStorage(owner) == nil {
				_ = a.Instances.SetDefaultIfEmpty(owner.ID)
			}
			continue
		}
		candidate := directoryCandidate{Folder: entry.Name(), ServerType: game.DetectServerType(path)}
		if auto && candidate.ServerType != "" {
			profile, _ := game.Lookup(candidate.ServerType)
			added, err := a.registerLinkedFolder(dir, candidate.Folder, path, profile)
			if err == nil {
				projects = append(projects, added)
				result.Added++
				continue
			}
			result.Skipped++
		}
		result.Candidates = append(result.Candidates, candidate)
	}
	return result, nil
}

func (a *App) ignoredServerFolders() ([]string, error) {
	rows, err := a.DB.Query(`SELECT path FROM ignored_server_folders`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var paths []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	return paths, rows.Err()
}

func (a *App) handleLinkDirectory(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path       string `json:"path"`
		ReviewOnly bool   `json:"review_only"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, err)
		return
	}
	unlock, err := operations.WaitRuntimeLock(r.Context(), a.Home, 0, ".link.lock")
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer unlock()
	root, err := a.directoryRoot(req.Path)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	mount, err := mountFor(root)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	var dir linkedDirectory
	err = dir.scan(a.DB.QueryRow(`INSERT INTO server_directories(path,linked,mount_identity) VALUES (?,1,?)
		ON CONFLICT(path) DO UPDATE SET linked=1,unlinked_at=NULL,mount_identity=excluded.mount_identity
		WHERE server_directories.mount_identity IN ('',excluded.mount_identity)
		RETURNING id,path,linked,COALESCE(unlinked_at,''),mount_identity`, root, mount))
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, 409, errors.New("waiting for the linked filesystem"))
		return
	}
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	result, err := a.scanLinkedDirectory(dir, !req.ReviewOnly)
	if err != nil {
		writeErr(w, 422, fmt.Errorf("directory linked, but its folders could not be scanned: %w", err))
		return
	}
	u := currentUser(r)
	a.audit(u.ID, u.Username, "server_directory_linked", dir.Path, fmt.Sprintf("discovered %d servers", result.Added), remoteIP(r))
	writeJSON(w, 200, result)
}

func (a *App) handleDiscoverDirectory(w http.ResponseWriter, r *http.Request) {
	unlock, err := operations.WaitRuntimeLock(r.Context(), a.Home, 0, ".link.lock")
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer unlock()
	dir, err := a.directoryByRequest(r)
	if err != nil || !dir.Linked {
		writeErr(w, 404, errors.New("linked directory not found"))
		return
	}
	if !isReadMethod(r) && r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	result, err := a.scanLinkedDirectory(dir, r.Method == http.MethodPost)
	if err != nil {
		writeErr(w, 422, err)
		return
	}
	if isReadMethod(r) {
		projects, err := a.Instances.List()
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		missing := []map[string]any{}
		for _, project := range projects {
			if project.ExternalDirectory && errors.Is(a.checkStorage(project), errStorageUnavailable) {
				missing = append(missing, map[string]any{"id": project.ID, "display_name": project.DisplayName, "path": project.ServerDirectory})
			}
		}
		writeJSON(w, 200, struct {
			directoryDiscovery
			Missing []map[string]any `json:"missing_projects"`
		}{result, missing})
		return
	}
	writeJSON(w, 200, result)
}

func (a *App) handleLinkDirectoryProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Folder     string `json:"folder"`
		ServerType string `json:"server_type"`
		ProjectID  int64  `json:"project_id"`
		ConfirmNew bool   `json:"confirm_new"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, err)
		return
	}
	unlock, err := operations.WaitRuntimeLock(r.Context(), a.Home, 0, ".link.lock")
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer unlock()
	dir, err := a.directoryByRequest(r)
	if err != nil || !dir.Linked {
		writeErr(w, 404, errors.New("linked directory not found"))
		return
	}
	if err := a.checkLinkedRoot(dir); err != nil {
		writeErr(w, 409, err)
		return
	}
	path, info, err := a.directoryChild(dir, req.Folder)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	projects, err := a.Instances.ListIncludingUnlinked()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	if owner, _ := a.linkedFolderOwner(path, info, projects, req.ProjectID); owner != nil {
		writeErr(w, 409, errors.New("this folder overlaps an existing server"))
		return
	}

	var project *instance.Instance
	if req.ProjectID > 0 {
		project, err = a.relinkDirectoryProject(req.ProjectID, dir, path)
	} else {
		if !req.ConfirmNew || req.ServerType == "" {
			writeErr(w, 400, errors.New("choose a game for the new server"))
			return
		}
		profile, lookupErr := game.Lookup(req.ServerType)
		if lookupErr != nil {
			writeErr(w, 400, lookupErr)
			return
		}
		project, err = a.registerLinkedFolder(dir, req.Folder, path, profile)
	}
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	u := currentUser(r)
	a.auditServer(project.ID, u.ID, u.Username, "server_folder_linked", project.Slug, project.ServerType, remoteIP(r))
	writeJSON(w, 200, project)
}

func (a *App) relinkDirectoryProject(id int64, dir linkedDirectory, path string) (*instance.Instance, error) {
	unlock, err := operations.WaitServerLock(context.Background(), a.Home, id)
	if err != nil {
		return nil, err
	}
	defer unlock()
	offline, err := a.lockOffline(id)
	if err != nil {
		return nil, err
	}
	defer offline()
	project, err := a.Instances.ByID(id)
	if err != nil || !project.ExternalDirectory || !errors.Is(a.checkStorage(project), errStorageUnavailable) {
		return nil, errors.New("only a server with missing external storage can be relinked")
	}
	profile, err := game.Lookup(project.ServerType)
	if err != nil {
		return nil, err
	}
	if err := profile.CheckLinkedFiles(path); err != nil {
		return nil, err
	}
	if len(minecraft.FindRunningJavaIn(path)) != 0 {
		return nil, errors.New("stop the existing Java process before linking this folder")
	}
	project.ServerDirectory, project.ServerDirectoryID = path, dir.ID
	if err := a.recordMount(project); err != nil {
		return nil, err
	}
	return project, a.Instances.SetDirectory(project)
}

func (a *App) handleUnlinkDirectory(w http.ResponseWriter, r *http.Request) {
	unlock, err := operations.WaitRuntimeLock(r.Context(), a.Home, 0, ".link.lock")
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer unlock()
	dir, err := a.directoryByRequest(r)
	if err != nil || !dir.Linked {
		writeErr(w, 404, errors.New("linked directory not found"))
		return
	}
	projects, err := a.Instances.List()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	for _, project := range projects {
		if project.ServerDirectoryID != dir.ID {
			continue
		}
		release, err := operations.WaitServerLock(r.Context(), a.Home, project.ID)
		if err != nil {
			writeErr(w, 409, err)
			return
		}
		defer release()
		offline, err := a.lockOffline(project.ID)
		if err != nil {
			writeErr(w, 409, err)
			return
		}
		defer offline()
	}
	tx, err := a.DB.Begin()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	defer tx.Rollback()
	_, err = tx.Exec("UPDATE server_directories SET linked=0,unlinked_at=? WHERE id=?", time.Now().UTC().Format(time.RFC3339), dir.ID)
	if err == nil {
		_, err = tx.Exec("UPDATE active_instance SET instance_id=NULL WHERE instance_id IN (SELECT id FROM instances WHERE server_directory_id=?)", dir.ID)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	u := currentUser(r)
	a.audit(u.ID, u.Username, "server_directory_unlinked", dir.Path, "", remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// handleDismissDirectoryNotice hides an unlinked directory from the temporary
// 24-hour notice without deleting its record or changing any server data.
func (a *App) handleDismissDirectoryNotice(w http.ResponseWriter, r *http.Request) {
	unlock, err := operations.WaitRuntimeLock(r.Context(), a.Home, 0, ".link.lock")
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer unlock()

	dir, err := a.directoryByRequest(r)
	if err != nil || dir.Linked || dir.UnlinkedAt == "" {
		writeErr(w, 404, errors.New("unlinked directory notice not found"))
		return
	}
	result, err := a.DB.Exec("UPDATE server_directories SET unlinked_at=NULL WHERE id=? AND linked=0", dir.ID)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	changed, err := result.RowsAffected()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	if changed != 1 {
		writeErr(w, 404, errors.New("unlinked directory notice not found"))
		return
	}
	u := currentUser(r)
	a.audit(u.ID, u.Username, "server_directory_notice_dismissed", dir.Path, "", remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleChangeLinkedGame(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ServerType string `json:"server_type"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil || req.ServerType == "" {
		writeErr(w, 400, errors.New("choose a game"))
		return
	}
	profile, err := game.Lookup(req.ServerType)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	project, err := a.pathInstance(r)
	if err != nil || project.ServerDirectoryID == 0 {
		writeErr(w, 404, errors.New("linked server not found"))
		return
	}
	release, err := operations.WaitServerLock(r.Context(), a.Home, project.ID)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer release()
	offline, err := a.lockOffline(project.ID)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer offline()
	project, err = a.Instances.ByID(project.ID)
	if err != nil || project.ServerDirectoryID == 0 {
		writeErr(w, 404, errors.New("linked server not found"))
		return
	}
	if project.ServerType == profile.ID {
		writeJSON(w, 200, project)
		return
	}
	if err := a.checkStorage(project); err != nil {
		writeErr(w, 409, err)
		return
	}
	if err := profile.CheckLinkedFiles(project.ServerDirectory); err != nil {
		writeErr(w, 400, err)
		return
	}
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	managed, err := a.Playit.HasManagedTunnel(project.ID)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	if managed {
		writeErr(w, 409, errors.New("remove this server's managed Playit tunnel before changing its game"))
		return
	}
	script, modloader := linkedStartup(profile, project.ServerDirectory)
	_, err = a.DB.Exec(`UPDATE instances SET server_type=?,minecraft_version='',modloader=?,modloader_version='',startup_script=?,updated_at=?
		WHERE id=?`, profile.ID, modloader, script, time.Now().UTC().Format(time.RFC3339), project.ID)
	if err != nil {
		writeErr(w, 409, fmt.Errorf("could not change game: %w", err))
		return
	}
	u := currentUser(r)
	a.auditServer(project.ID, u.ID, u.Username, "server_game_changed", project.Slug, profile.ID, remoteIP(r))
	writeJSON(w, 200, map[string]string{"server_type": profile.ID})
}

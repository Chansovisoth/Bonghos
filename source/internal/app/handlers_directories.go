package app

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

type directoryCandidate struct {
	Folder    string  `json:"folder"`
	Suggested []int64 `json:"suggested_project_ids,omitempty"`
}

func canonicalDirectory(path string) (string, os.FileInfo, error) {
	if !filepath.IsAbs(path) {
		return "", nil, errors.New("enter an absolute path on the Bonghos host")
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(real)
	if err != nil {
		return "", nil, err
	}
	if !info.IsDir() {
		return "", nil, errors.New("path is not a directory")
	}
	return real, info, nil
}

func pathsOverlap(a, b string) bool {
	return security.WithinRoot(a, b) || security.WithinRoot(b, a)
}

func (a *App) externalDirectory(path string) (string, os.FileInfo, error) {
	real, info, err := canonicalDirectory(path)
	if err != nil {
		return "", nil, err
	}
	home, _, err := canonicalDirectory(a.Home)
	if err != nil {
		return "", nil, err
	}
	for _, protected := range []string{
		filepath.Join(home, config.DirSystem), filepath.Join(home, config.DirServers),
		filepath.Join(home, config.DirBackups), config.BackupRoot(home, a.Cfg),
		"/proc", "/sys", "/dev", "/etc",
	} {
		if resolved, err := filepath.EvalSymlinks(protected); err == nil {
			protected = resolved
		}
		if pathsOverlap(protected, real) {
			return "", nil, errors.New("the directory overlaps Bonghos storage or a protected system path")
		}
	}
	return real, info, nil
}

func resolvedProjectPath(project *instance.Instance, home string) string {
	path := filepath.Clean(project.AbsoluteDir(home))
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return path
}

type projectLocation struct {
	project *instance.Instance
	path    string
	info    os.FileInfo
	missing bool
}

func (a *App) projectLocations() ([]projectLocation, error) {
	projects, err := a.Instances.ListAll()
	if err != nil {
		return nil, err
	}
	locations := make([]projectLocation, 0, len(projects))
	for _, project := range projects {
		path := resolvedProjectPath(project, a.Home)
		info, err := os.Stat(path)
		_, linkErr := os.Lstat(project.AbsoluteDir(a.Home))
		locations = append(locations, projectLocation{project, path, info, os.IsNotExist(err) && os.IsNotExist(linkErr)})
	}
	return locations, nil
}

func conflictingProject(locations []projectLocation, path string, info os.FileInfo) *instance.Instance {
	for _, location := range locations {
		if pathsOverlap(location.path, path) || (location.info != nil && os.SameFile(location.info, info)) {
			return location.project
		}
	}
	return nil
}

func (a *App) acquireDirectoryChange() (func(), error) {
	release, err := a.OpLock.Acquire("server-directory")
	if err != nil {
		return nil, err
	}
	lifecycle, err := a.Runner.acquire("server-directory")
	if err != nil {
		release()
		return nil, err
	}
	return func() { lifecycle(); release() }, nil
}

func (a *App) handleDirectoryLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if readJSON(r, &req, 1<<16) != nil {
		writeErr(w, 400, errors.New("invalid directory request"))
		return
	}
	release, err := a.acquireDirectoryChange()
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer release()
	path, info, err := a.externalDirectory(strings.TrimSpace(req.Path))
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	dirs, err := a.Instances.Directories()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	for _, dir := range dirs {
		if dir.Path == path && !dir.Linked {
			continue
		}
		other, _ := os.Stat(dir.Path)
		if pathsOverlap(dir.Path, path) || (other != nil && os.SameFile(other, info)) {
			writeErr(w, 409, fmt.Errorf("directory is already registered or overlaps %s", dir.Path))
			return
		}
	}
	locations, err := a.projectLocations()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	var adopt []int64
	for _, location := range locations {
		if security.WithinRoot(location.path, path) || (location.info != nil && os.SameFile(location.info, info)) {
			writeErr(w, 409, fmt.Errorf("directory overlaps registered project %q", location.project.DisplayName))
			return
		}
		if location.project.ExternalDirectory && location.project.ServerDirectoryID == 0 &&
			filepath.Dir(location.path) == path && location.project.ServerDirectory == location.path {
			adopt = append(adopt, location.project.ID)
		}
	}
	dir, err := a.Instances.LinkDirectory(path, adopt)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	u := currentUser(r)
	a.audit(u.ID, u.Username, "server_directory_linked", strconv.FormatInt(dir.ID, 10), path, remoteIP(r))
	a.Hub.Broadcast("servers", "directory_changed", nil)
	writeJSON(w, 200, dir)
}

func (a *App) linkedDirectory(r *http.Request) (instance.ServerDirectory, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return instance.ServerDirectory{}, errors.New("linked directory not found")
	}
	dir, err := a.Instances.Directory(id)
	if err != nil || !dir.Linked {
		return instance.ServerDirectory{}, errors.New("linked directory not found")
	}
	return dir, nil
}

func (a *App) handleDirectoryUnlink(w http.ResponseWriter, r *http.Request) {
	release, err := a.acquireDirectoryChange()
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer release()
	dir, err := a.linkedDirectory(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	active, _ := a.activeInstance()
	inUse := active != nil && active.ServerDirectoryID == dir.ID && a.Runner.Online()
	if inUse || len(minecraft.FindRunningJavaIn(dir.Path)) > 0 {
		writeErr(w, 409, errors.New("stop servers in this directory before unlinking it"))
		return
	}
	if err := a.Instances.UnlinkDirectory(dir.ID); err != nil {
		writeErr(w, 500, err)
		return
	}
	u := currentUser(r)
	a.audit(u.ID, u.Username, "server_directory_unlinked", strconv.FormatInt(dir.ID, 10), dir.Path, remoteIP(r))
	a.broadcastStatus()
	a.schedulePlayitTunnelSync()
	a.Hub.Broadcast("servers", "directory_changed", nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func serverFolderMarker(path string) bool {
	for _, name := range []string{"server.properties", "eula.txt", "server.jar", "run.sh", "start.sh", "startserver.sh", "server-start.sh", "start-server.sh", "run.bat", "start.bat", "world/level.dat"} {
		marker := filepath.Join(path, name)
		if info, err := os.Lstat(marker); err == nil && info.Mode().IsRegular() {
			if resolved, err := filepath.EvalSymlinks(marker); err == nil && security.WithinRoot(path, resolved) {
				return true
			}
		}
	}
	return false
}

func (a *App) directoryChild(dir instance.ServerDirectory, folder string) (string, os.FileInfo, error) {
	if folder == "" || folder == "." || folder == ".." || filepath.Base(folder) != folder {
		return "", nil, errors.New("choose a direct subfolder of the linked directory")
	}
	path := filepath.Join(dir.Path, folder)
	real, info, err := a.externalDirectory(path)
	if err != nil {
		return "", nil, err
	}
	if real != path || !serverFolderMarker(real) {
		return "", nil, errors.New("the folder must be a real Minecraft server directory inside this link")
	}
	return real, info, nil
}

func suggestedProjects(folder string, locations []projectLocation) []int64 {
	var ids []int64
	for _, location := range locations {
		if location.missing && (strings.EqualFold(filepath.Base(location.path), folder) ||
			location.project.Slug == instance.GenerateSlug(folder)) {
			ids = append(ids, location.project.ID)
		}
	}
	return ids
}

func (a *App) handleDirectoryCandidates(w http.ResponseWriter, r *http.Request) {
	dir, err := a.linkedDirectory(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	real, _, err := a.externalDirectory(dir.Path)
	if err != nil || real != dir.Path {
		writeErr(w, 409, errors.New("the linked directory is unavailable; check that the drive is mounted"))
		return
	}
	root, err := os.Open(real)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer root.Close()
	const scanLimit = 2000
	entries, err := root.ReadDir(scanLimit + 1)
	if err != nil && err != io.EOF {
		writeErr(w, 409, err)
		return
	}
	if len(entries) > scanLimit {
		writeErr(w, 400, errors.New("this directory has too many entries; link a narrower directory"))
		return
	}
	locations, err := a.projectLocations()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	candidates := []directoryCandidate{}
	for _, entry := range entries {
		if r.Context().Err() != nil {
			return
		}
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(dir.Path, entry.Name())
		info, err := entry.Info()
		if err == nil && conflictingProject(locations, path, info) == nil && serverFolderMarker(path) {
			candidates = append(candidates, directoryCandidate{Folder: entry.Name(), Suggested: suggestedProjects(entry.Name(), locations)})
		}
	}
	type missingProject struct {
		ID   int64  `json:"id"`
		Name string `json:"display_name"`
		Path string `json:"path"`
	}
	missing := []missingProject{}
	for _, location := range locations {
		if location.missing {
			missing = append(missing, missingProject{location.project.ID, location.project.DisplayName, location.path})
		}
	}
	writeJSON(w, 200, map[string]any{"candidates": candidates, "missing_projects": missing})
}

func (a *App) handleDirectoryAddProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Folder      string `json:"folder"`
		DisplayName string `json:"display_name"`
		ProjectID   int64  `json:"project_id"`
		ConfirmNew  bool   `json:"confirm_new"`
	}
	if readJSON(r, &req, 1<<16) != nil || req.ProjectID < 0 {
		writeErr(w, 400, errors.New("invalid project link request"))
		return
	}
	release, err := a.acquireDirectoryChange()
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer release()
	dir, err := a.linkedDirectory(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	path, info, err := a.directoryChild(dir, req.Folder)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	locations, err := a.projectLocations()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	if duplicate := conflictingProject(locations, path, info); duplicate != nil {
		writeErr(w, 409, fmt.Errorf("folder is already registered to %q or overlaps its files", duplicate.DisplayName))
		return
	}
	if len(minecraft.FindRunningJavaIn(path)) > 0 {
		writeErr(w, 409, errors.New("stop the server in this folder before linking it"))
		return
	}
	var inst *instance.Instance
	action := "server_folder_linked"
	if req.ProjectID > 0 {
		for _, location := range locations {
			if location.project.ID == req.ProjectID && location.missing {
				inst = location.project
				break
			}
		}
		activeID, _ := a.Instances.ActiveID()
		if inst == nil || (activeID == req.ProjectID && a.Runner.Online()) {
			writeErr(w, 409, errors.New("the original project folder must be missing and the project must be stopped"))
			return
		}
		action = "server_folder_relinked"
		err = a.Instances.RelinkProject(inst.ID, path, dir.ID)
	} else {
		if !req.ConfirmNew && len(suggestedProjects(req.Folder, locations)) > 0 {
			writeErr(w, 409, errors.New("a missing project matches this folder; choose Relink or explicitly link as new"))
			return
		}
		name := strings.TrimSpace(req.DisplayName)
		if name == "" {
			name = req.Folder
		}
		inst, err = a.createExternalProject(name, "", path, dir.ID, locations)
	}
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	inst.ServerDirectory, inst.ServerDirectoryID, inst.ExternalDirectory = path, dir.ID, true
	u := currentUser(r)
	a.audit(u.ID, u.Username, action, inst.Slug, path, remoteIP(r))
	a.broadcastStatus()
	a.schedulePlayitTunnelSync()
	a.Hub.Broadcast("servers", "directory_changed", nil)
	writeJSON(w, 200, inst)
}

func (a *App) createExternalProject(name, slug, path string, directoryID int64, locations []projectLocation) (*instance.Instance, error) {
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return nil, errors.New("server name must be between 1 and 120 characters")
	}
	if slug == "" {
		base := instance.GenerateSlug(name)
		if base == "" {
			base = "server"
		}
		used := map[string]bool{}
		for _, loc := range locations {
			used[loc.project.Slug] = true
		}
		slug = base
		for n := 2; used[slug]; n++ {
			suffix := "-" + strconv.Itoa(n)
			slug = strings.TrimRight(base[:min(len(base), 64-len(suffix))], "-") + suffix
		}
	}
	inst := &instance.Instance{
		Slug: slug, DisplayName: name, SourceType: "external-directory-link",
		ServerType: "minecraft-java-modded", ServerDirectory: path, ExternalDirectory: true, ServerDirectoryID: directoryID,
	}
	if candidates, _ := minecraft.DetectStartupScripts(path, 3); len(candidates) > 0 {
		inst.StartupScript, inst.Modloader = candidates[0].Path, candidates[0].Modloader
	}
	if err := a.Instances.Create(inst); err != nil {
		return nil, err
	}
	a.refreshServerMetadata(inst)
	if active, _ := a.Instances.ActiveID(); active == 0 {
		_ = a.Instances.SetActive(inst.ID)
	}
	return a.Instances.ByID(inst.ID)
}

// The original single-folder import shares the same path reservations as
// directory groups. Existing clients can continue to link one server directly.
func (a *App) linkExistingProject(w http.ResponseWriter, r *http.Request, path, name, slug string) {
	release, err := a.acquireDirectoryChange()
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer release()
	path, info, err := a.externalDirectory(path)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	locations, err := a.projectLocations()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	if duplicate := conflictingProject(locations, path, info); duplicate != nil {
		writeErr(w, 409, fmt.Errorf("folder is already registered to %q or overlaps its files", duplicate.DisplayName))
		return
	}
	if len(suggestedProjects(filepath.Base(path), locations)) > 0 {
		writeErr(w, 409, errors.New("a missing project matches this folder; link its parent directory and choose Relink"))
		return
	}
	if len(minecraft.FindRunningJavaIn(path)) > 0 {
		writeErr(w, 409, errors.New("stop the server in this folder before linking it"))
		return
	}
	dirs, err := a.Instances.Directories()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	var directoryID int64
	for _, dir := range dirs {
		if !pathsOverlap(dir.Path, path) {
			continue
		}
		if !dir.Linked || filepath.Dir(path) != dir.Path {
			writeErr(w, 409, errors.New("choose a direct child of a linked directory"))
			return
		}
		directoryID = dir.ID
		break
	}
	inst, err := a.createExternalProject(name, slug, path, directoryID, locations)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	u := currentUser(r)
	a.audit(u.ID, u.Username, "server_folder_linked", inst.Slug, path, remoteIP(r))
	response := map[string]any{"server": inst}
	if operation, err := a.Operations.Create("import-directory", inst.ID, u.ID,
		map[string]string{"mode": "link", "display_name": inst.DisplayName}); err == nil {
		a.Operations.Finish(operation.ID, "completed", "")
		response["operation_id"] = operation.ID
	}
	a.broadcastStatus()
	a.schedulePlayitTunnelSync()
	a.Hub.Broadcast("servers", "installed", inst)
	writeJSON(w, 200, response)
}

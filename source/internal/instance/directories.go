package instance

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type ServerDirectory struct {
	ID         int64  `json:"id"`
	Path       string `json:"path"`
	Linked     bool   `json:"linked"`
	UnlinkedAt string `json:"unlinked_at,omitempty"`
}

// CheckDirectory requires an existing project folder. An external link must
// still point to the canonical location it was linked to.
func (i *Instance) CheckDirectory(home string) error {
	path := i.AbsoluteDir(home)
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("server folder unavailable: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("server folder is not a directory: %s", path)
	}
	if i.ExternalDirectory {
		real, err := filepath.EvalSymlinks(path)
		if err != nil || real != path {
			return fmt.Errorf("linked server folder no longer resolves to its registered path: %s", path)
		}
	}
	return nil
}

func (s *Store) Directories() ([]ServerDirectory, error) {
	rows, err := s.DB.Query(`SELECT id, path, linked, COALESCE(unlinked_at,'') FROM server_directories ORDER BY path COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := []ServerDirectory{}
	for rows.Next() {
		var d ServerDirectory
		if err := rows.Scan(&d.ID, &d.Path, &d.Linked, &d.UnlinkedAt); err != nil {
			return nil, err
		}
		all = append(all, d)
	}
	return all, rows.Err()
}

func (s *Store) Directory(id int64) (ServerDirectory, error) {
	var d ServerDirectory
	err := s.DB.QueryRow(`SELECT id, path, linked, COALESCE(unlinked_at,'') FROM server_directories WHERE id=?`, id).Scan(&d.ID, &d.Path, &d.Linked, &d.UnlinkedAt)
	return d, err
}

// LinkDirectory also groups pre-existing individually linked direct children.
func (s *Store) LinkDirectory(path string, adopt []int64) (ServerDirectory, error) {
	d := ServerDirectory{Path: path, Linked: true}
	tx, err := s.DB.Begin()
	if err != nil {
		return d, err
	}
	defer tx.Rollback()
	err = tx.QueryRow(`INSERT INTO server_directories(path) VALUES(?)
		ON CONFLICT(path) DO UPDATE SET linked=1, unlinked_at=NULL RETURNING id`, path).Scan(&d.ID)
	if err != nil {
		return d, err
	}
	for _, id := range adopt {
		if _, err := tx.Exec(`UPDATE instances SET server_directory_id=?
			WHERE id=? AND external_directory=1 AND server_directory_id IS NULL`, d.ID, id); err != nil {
			return d, err
		}
	}
	return d, tx.Commit()
}

// UnlinkDirectory detaches the group without deleting projects or their history.
func (s *Store) UnlinkDirectory(id int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE active_instance SET instance_id=NULL WHERE instance_id IN
		(SELECT id FROM instances WHERE server_directory_id=?)`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE server_directories SET linked=0, unlinked_at=? WHERE id=?`,
		time.Now().UTC().Format(time.RFC3339Nano), id); err != nil {
		return err
	}
	return tx.Commit()
}

// RelinkProject changes only the location, keeping all of the project's IDs,
// settings and history intact.
func (s *Store) RelinkProject(id int64, path string, directoryID int64) error {
	_, err := s.DB.Exec(`UPDATE instances SET server_directory=?, external_directory=1,
		server_directory_id=NULLIF(?,0), updated_at=? WHERE id=?`, path, directoryID, now(), id)
	return err
}

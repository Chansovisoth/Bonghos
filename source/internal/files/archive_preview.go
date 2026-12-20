package files

// ArchivePreview lists the source entries selected for an archive. An entry
// that is a directory represents its whole subtree.
type ArchivePreview struct {
	Root    string         `json:"root"`
	Entries []ArchiveEntry `json:"entries"`
}

type ArchiveEntry struct {
	Path  string `json:"path"`
	IsDir *bool  `json:"is_dir,omitempty"`
}

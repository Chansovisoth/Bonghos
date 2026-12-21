package security

import "os"

func openResolved(root, rel, path string) (*os.File, error) { return os.OpenInRoot(root, rel) }

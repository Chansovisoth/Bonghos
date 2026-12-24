//go:build !windows

package minecraft

// registryJavaHomes is Windows-only; other platforms discover JDKs from
// PATH, JAVA_HOME, common locations and the managed java folder.
func registryJavaHomes() []string { return nil }

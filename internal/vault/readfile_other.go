//go:build !windows

package vault

import "os"

// readFileShared reads a whole file. On Unix systems renaming over an open
// file is allowed, so a plain read is enough.
func readFileShared(path string) ([]byte, error) {
	return os.ReadFile(path)
}

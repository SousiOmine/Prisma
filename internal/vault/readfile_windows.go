//go:build windows

package vault

import (
	"io"
	"os"
	"syscall"
)

// readFileShared reads a whole file while letting other processes rename or
// delete it. Go's os.ReadFile opens files without FILE_SHARE_DELETE on
// Windows, so an atomic save (temp file + rename) fails with "Access is
// denied" whenever one of our own reads is in flight at the same moment.
func readFileShared(path string) ([]byte, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := syscall.CreateFile(
		p,
		syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil,
		syscall.OPEN_EXISTING,
		syscall.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(h), path)
	defer f.Close()
	return io.ReadAll(f)
}

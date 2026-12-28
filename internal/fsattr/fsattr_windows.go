//go:build windows

// Package fsattr tells whether a directory carries the hidden or system
// attribute. Folders hidden that way, such as sync tools' local caches,
// should not be treated as notebooks.
package fsattr

import (
	"io/fs"
	"syscall"
)

// HiddenDir reports whether Windows marks the directory hidden or system.
func HiddenDir(_ string, d fs.DirEntry) bool {
	info, err := d.Info()
	if err != nil {
		return false
	}
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return false
	}
	return data.FileAttributes&(syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM) != 0
}

//go:build !windows

// Package fsattr tells whether a directory carries the hidden or system
// attribute. Folders hidden that way, such as sync tools' local caches,
// should not be treated as notebooks.
package fsattr

import "io/fs"

// HiddenDir reports whether the OS marks the directory hidden. Outside
// Windows hidden folders are dot-prefixed and callers already skip those by
// name, so this always returns false.
func HiddenDir(string, fs.DirEntry) bool { return false }

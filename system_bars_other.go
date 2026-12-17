//go:build !android

package main

// setSystemBars is a no-op outside Android; desktop window chrome follows the
// system theme on its own.
func setSystemBars(bool) {}

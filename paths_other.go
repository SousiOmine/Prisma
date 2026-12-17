//go:build !android

package main

// prepareDeviceDirs is a no-op outside Android; folder locations come from
// the platform conventions and the PRISMA_* overrides.
func prepareDeviceDirs() {}

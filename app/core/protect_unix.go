//go:build !android && !windows

package core

// protect is needed on Android only.
func protect(Host) {}

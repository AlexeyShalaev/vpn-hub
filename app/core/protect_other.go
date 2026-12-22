//go:build !android

package core

// protect is needed on Android only.
func protect(Host) {}

// Elsewhere the core reads the DNS servers of the system itself.
func setSystemDNS([]string) {}

//go:build !android

package core

// Elsewhere the core reads the DNS servers of the system itself.
func setSystemDNS([]string) {}

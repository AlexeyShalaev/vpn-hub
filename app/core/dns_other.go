//go:build !darwin && (!linux || android)

package core

func networkDNS() []string { return nil } // the core finds them itself

//go:build !darwin

package core

func networkDNS() []string { return nil } // the core finds them itself

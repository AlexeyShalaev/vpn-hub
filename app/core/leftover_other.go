//go:build !darwin

package core

// AwaitOldCard is needed on a Mac only.
func AwaitOldCard() {}

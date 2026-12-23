//go:build !linux || android

package core

// keepRoutes is needed on Linux only.
func keepRoutes() (stop func()) { return func() {} }

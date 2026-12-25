//go:build android || ios

package core

import "errors"

// A phone has one VPN at a time and does not tell whose it is.
func nameCards([]neighbour)    {}
func endOther(neighbour) error { return errors.New("not on a phone") }

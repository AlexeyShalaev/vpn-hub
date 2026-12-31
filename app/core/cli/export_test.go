package cli

import (
	"context"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/athome"
)

// OpenPages takes the place of the browser of the person. For tests outside of this package, which use the service too.
func OpenPages(open func(string) error) (undo func()) {
	page, ask := openURL, askKeys
	openURL, askKeys = open, 10*time.Millisecond
	return func() { openURL, askKeys = page, ask }
}

// Servers takes the place of the servers people have.
func Servers(do func(context.Context, string) (string, error)) (undo func()) {
	usual, wait := doSetup, lookAgain
	doSetup, lookAgain = do, time.Millisecond
	return func() { doSetup, lookAgain = usual, wait }
}

// Homes takes the place of the hub on this computer.
func Homes(do func(context.Context, string) (string, error), keep func(context.Context, func() []athome.Remote) error) (undo func()) {
	usual, keeps, wait := doHome, keepHome, lookAgain
	doHome, keepHome, lookAgain = do, keep, time.Millisecond
	return func() { doHome, keepHome, lookAgain = usual, keeps, wait }
}

package cli

import "time"

// OpenPages takes the place of the browser of the person. For tests outside of this package, which use the service too.
func OpenPages(open func(string) error) (undo func()) {
	page, ask := openURL, askKeys
	openURL, askKeys = open, 10*time.Millisecond
	return func() { openURL, askKeys = page, ask }
}

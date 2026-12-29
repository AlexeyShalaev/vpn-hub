package core

import (
	"os"
	"runtime"
	"time"
)

// WriteFile replaces a file at once: a reader sees the old text or the new one. Windows refuses that while another program
// has the file open, and an antivirus opens every new file for a moment, so there it is tried for a second.
func WriteFile(path string, data []byte) error {
	next := path + ".new"
	if err := os.WriteFile(next, data, 0o600); err != nil {
		return err
	}
	err := os.Rename(next, path)
	for left := 20; err != nil && left > 0 && runtime.GOOS == "windows"; left-- {
		time.Sleep(50 * time.Millisecond)
		err = os.Rename(next, path)
	}
	return err
}

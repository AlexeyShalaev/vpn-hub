package core

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// hold opens a file as an antivirus does: nobody may replace it.
func hold(t *testing.T, path string) syscall.Handle {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestAFileThatIsOpenElsewhereIsReplacedLater(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	if err := WriteFile(path, []byte("old")); err != nil {
		t.Fatal(err)
	}
	h := hold(t, path)
	if err := os.WriteFile(path+".x", nil, 0o600); err != nil || os.Rename(path+".x", path) == nil {
		t.Fatal("the file is not held:", err)
	}
	time.AfterFunc(300*time.Millisecond, func() { _ = syscall.CloseHandle(h) })
	if err := WriteFile(path, []byte("new")); err != nil {
		t.Error(err)
	}
	if text, _ := os.ReadFile(path); string(text) != "new" {
		t.Errorf("%s", text)
	}

	h = hold(t, path)
	defer syscall.CloseHandle(h)
	if err := WriteFile(path, []byte("never")); err == nil {
		t.Error("a file that stays open must be an error")
	}
}

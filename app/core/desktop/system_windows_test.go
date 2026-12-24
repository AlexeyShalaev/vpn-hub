package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
	"golang.org/x/sys/windows"
)

// These run with the rights of an administrator, like all programs on the machines of GitHub.

func TestAFolderOfAnotherPersonIsNotUsed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "VPN Hub")
	if err := os.MkdirAll(filepath.Join(dir, "store"), 0o700); err != nil {
		t.Fatal(err)
	}
	everybody, err := windows.CreateWellKnownSid(windows.WinBuiltinUsersSid)
	if err != nil {
		t.Fatal(err)
	}
	// Windows lets an administrator name another owner only with this privilege
	if err := allowRestore(); err != nil {
		t.Skip(err)
	}
	if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION, everybody, nil, nil, nil); err != nil {
		t.Skip(err)
	}
	if got, err := closedDir(dir); err != nil || got != dir {
		t.Fatal(got, err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Error("the foreign folder is in use:", left)
	}
	access, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil || !client.OwnedBySystem(access) || !strings.Contains(access.String(), "D:P") {
		t.Error(access, err)
	}
	// the own folder stays with its files
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := closedDir(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "file")); err != nil {
		t.Error(err)
	}
}

func allowRestore() error {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token); err != nil {
		return err
	}
	defer token.Close()
	name, err := windows.UTF16PtrFromString("SeRestorePrivilege")
	if err != nil {
		return err
	}
	change := windows.Tokenprivileges{PrivilegeCount: 1}
	change.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
	if err := windows.LookupPrivilegeValue(nil, name, &change.Privileges[0].Luid); err != nil {
		return err
	}
	return windows.AdjustTokenPrivileges(token, false, &change, 0, nil, nil)
}

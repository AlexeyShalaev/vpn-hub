package desktop

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
	"unsafe"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
)

// People who are logged in at this computer may talk to the service, but not over the network, and they
// cannot pretend to be the service (0x12019b is reading and writing without creating a pipe of that name). The
// owner is what the other side looks at.
var pipeAccess = "O:BAD:P(D;;GA;;;NU)(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x12019b;;;IU)"

// Listen opens the place where the window finds the service.
func Listen() (net.Listener, error) {
	return winio.ListenPipe(client.Path, &winio.PipeConfig{SecurityDescriptor: pipeAccess})
}

// DataDir is where the service keeps its files. Only the system and administrators can open it.
func DataDir() (string, error) {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return "", err
	}
	return closedDir(filepath.Join(root, "VPN Hub"))
}

// closedDir makes the folder, or takes the one that it has made before. Every person can make folders next to
// it: one with this name would let them choose where the system writes, so it is moved away.
func closedDir(dir string) (string, error) {
	access, err := windows.SecurityDescriptorFromString("O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return "", err
	}
	if info, err := os.Lstat(dir); err == nil && !madeByUs(dir, info) {
		if err := os.Rename(dir, dir+".foreign-"+strconv.FormatInt(time.Now().UnixNano(), 36)); err != nil {
			return "", err
		}
	}
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return "", err
	}
	attributes := &windows.SecurityAttributes{SecurityDescriptor: access}
	attributes.Length = uint32(unsafe.Sizeof(*attributes))
	err = windows.CreateDirectory(name, attributes) // closed from the first moment
	if err == nil || !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return dir, err
	}
	if info, err := os.Lstat(dir); err != nil || !madeByUs(dir, info) {
		return "", errors.Join(errors.New("the folder of the service belongs to somebody else"), err)
	}
	return dir, nil
}

func madeByUs(dir string, info os.FileInfo) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok || !info.IsDir() || data.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return false
	}
	security, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	return err == nil && client.OwnedBySystem(security)
}

func osVersion() string {
	if windows.RtlGetVersion().BuildNumber >= 22000 {
		return "Windows 11"
	}
	return "Windows 10"
}

// sinceStart is how long the computer runs, with the time that it has slept.
func sinceStart() time.Duration { return windows.DurationSinceBoot() }

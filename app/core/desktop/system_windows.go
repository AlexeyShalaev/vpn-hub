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

	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
)

var socketPath = `\\.\pipe\vpnhub`

// People who are logged in at this computer may talk to the service, but not over the network, and they
// cannot pretend to be the service (0x12019b is reading and writing without creating a pipe of that name). The
// owner is what dial looks at.
const pipeAccess = "O:BAD:P(D;;GA;;;NU)(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x12019b;;;IU)"

// Listen opens the place where the window finds the service.
func Listen() (net.Listener, error) {
	return winio.ListenPipe(socketPath, &winio.PipeConfig{SecurityDescriptor: pipeAccess})
}

func dial() (net.Conn, error) {
	timeout := 2 * time.Second
	conn, err := winio.DialPipe(socketPath, &timeout)
	if err != nil {
		return nil, err
	}
	// while the service is down, another program could take its place and get the keys
	pipe, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		conn.Close()
		return nil, errNotTheService
	}
	info, err := windows.GetSecurityInfo(windows.Handle(pipe.Fd()), windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil || !ownedBySystem(info) {
		conn.Close()
		return nil, errors.Join(errNotTheService, err)
	}
	return conn, nil
}

var errNotTheService = errors.New("the pipe does not belong to the service")

func ownedBySystem(info *windows.SECURITY_DESCRIPTOR) bool {
	owner, _, err := info.Owner()
	return err == nil && owner != nil &&
		(owner.IsWellKnown(windows.WinLocalSystemSid) || owner.IsWellKnown(windows.WinBuiltinAdministratorsSid))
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
	return err == nil && ownedBySystem(security)
}

// seal encrypts with a key that Windows keeps for the account of the service.
func seal(open []byte) ([]byte, error) {
	return protected(open, func(in, out *windows.DataBlob) error {
		return windows.CryptProtectData(in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, out)
	})
}

func unseal(sealed []byte) ([]byte, error) {
	return protected(sealed, func(in, out *windows.DataBlob) error {
		return windows.CryptUnprotectData(in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, out)
	})
}

func protected(data []byte, do func(in, out *windows.DataBlob) error) ([]byte, error) {
	if len(data) == 0 {
		return nil, windows.ERROR_INVALID_DATA
	}
	in, out := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}, windows.DataBlob{}
	if err := do(&in, &out); err != nil {
		return nil, err
	}
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data))) }()
	return append([]byte{}, unsafe.Slice(out.Data, out.Size)...), nil
}

func osVersion() string {
	if windows.RtlGetVersion().BuildNumber >= 22000 {
		return "Windows 11"
	}
	return "Windows 10"
}

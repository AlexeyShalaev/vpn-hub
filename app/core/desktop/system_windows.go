package desktop

import (
	"net"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
)

var socketPath = `\\.\pipe\vpnhub`

// People who are logged in at this computer may talk to the service, but not over the network, and they
// cannot pretend to be the service (0x12019b is reading and writing without creating a pipe of that name).
const pipeAccess = "D:P(D;;GA;;;NU)(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x12019b;;;IU)"

// Listen opens the place where the window finds the service.
func Listen() (net.Listener, error) {
	return winio.ListenPipe(socketPath, &winio.PipeConfig{SecurityDescriptor: pipeAccess})
}

func dial() (net.Conn, error) {
	timeout := 2 * time.Second
	return winio.DialPipe(socketPath, &timeout)
}

// DataDir is where the service keeps its files. Only the system and administrators can open it.
func DataDir() (string, error) {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, "VPN Hub")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	access, err := windows.SecurityDescriptorFromString("O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return "", err
	}
	owner, _, err := access.Owner()
	if err != nil {
		return "", err
	}
	list, _, err := access.DACL()
	if err != nil {
		return "", err
	}
	return dir, windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		owner, nil, list, nil)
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

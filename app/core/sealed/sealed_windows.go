// Package sealed closes files with a key that the system keeps for the account that writes them.
package sealed

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

func Close(open []byte) ([]byte, error) {
	return protected(open, func(in, out *windows.DataBlob) error {
		return windows.CryptProtectData(in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, out)
	})
}

func Open(sealed []byte) ([]byte, error) {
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

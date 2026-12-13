package assistant

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// protect encrypts data so that only this Windows user can read it.
func protect(data []byte) ([]byte, error) {
	return dpapi(data, func(in, out *windows.DataBlob) error {
		return windows.CryptProtectData(in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, out)
	})
}

func unprotect(data []byte) ([]byte, error) {
	return dpapi(data, func(in, out *windows.DataBlob) error {
		return windows.CryptUnprotectData(in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, out)
	})
}

func dpapi(data []byte, call func(in, out *windows.DataBlob) error) ([]byte, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var out windows.DataBlob
	if err := call(&windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

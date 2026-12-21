//go:build windows

package main

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	ole32                      = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx         = ole32.NewProc("CoInitializeEx")
	procCoUninitialize         = ole32.NewProc("CoUninitialize")
	procCoCreateInstance       = ole32.NewProc("CoCreateInstance")
	clsidVirtualDesktopManager = comGUID{Data1: 0xaa509086, Data2: 0x5ca9, Data3: 0x4c25, Data4: [8]byte{0x8f, 0x95, 0x58, 0x9d, 0x3c, 0x07, 0xb4, 0x8a}}
	iidVirtualDesktopManager   = comGUID{Data1: 0xa5cd92ff, Data2: 0x29be, Data3: 0x454c, Data4: [8]byte{0x8d, 0x04, 0xd8, 0x28, 0x79, 0xfb, 0x3f, 0x1b}}
)

const (
	coinitApartmentThreaded = 0x2
	clsctxInprocServer      = 0x1
	rpcEChangedMode         = 0x80010106
)

// virtualDesktopManager is the COM interface IVirtualDesktopManager. The
// methods after IUnknown are IsWindowOnCurrentVirtualDesktop (3),
// GetWindowDesktopId (4) and MoveWindowToDesktop (5).
type virtualDesktopManager struct {
	vtbl *[6]uintptr
}

// isWindowOnCurrentDesktop reports whether a top-level window is on the
// virtual desktop the user is looking at now. It uses the public Windows 10
// and 11 IVirtualDesktopManager interface; callers fall back to their old
// behaviour when this returns an error.
func isWindowOnCurrentDesktop(hwnd uintptr) (bool, error) {
	if hwnd == 0 {
		return false, errors.New("ウィンドウハンドルがありません")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	if int32(hr) < 0 && uint32(hr) != rpcEChangedMode {
		return false, fmt.Errorf("CoInitializeEx: HRESULT 0x%08X", uint32(hr))
	}
	if int32(hr) >= 0 {
		defer procCoUninitialize.Call()
	}

	var mgr unsafe.Pointer
	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidVirtualDesktopManager)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidVirtualDesktopManager)),
		uintptr(unsafe.Pointer(&mgr)),
	)
	if int32(hr) < 0 || mgr == nil {
		return false, fmt.Errorf("CoCreateInstance: HRESULT 0x%08X", uint32(hr))
	}
	obj := (*virtualDesktopManager)(mgr)
	defer syscall.SyscallN(obj.vtbl[2], uintptr(mgr))

	var on int32
	hr, _, _ = syscall.SyscallN(obj.vtbl[3], uintptr(mgr), hwnd, uintptr(unsafe.Pointer(&on)))
	if int32(hr) < 0 {
		return false, fmt.Errorf("IsWindowOnCurrentVirtualDesktop: HRESULT 0x%08X", uint32(hr))
	}
	return on != 0, nil
}

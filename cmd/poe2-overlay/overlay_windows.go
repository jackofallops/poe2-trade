//go:build windows

package main

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/jackofallops/poe2-trade/internal/overlay"
)

var (
	user32              = windows.NewLazySystemDLL("user32.dll")
	procFindWindowW     = user32.NewProc("FindWindowW")
	procSetWindowPos    = user32.NewProc("SetWindowPos")
	procShowWindow      = user32.NewProc("ShowWindow")
	procIsWindowVisible = user32.NewProc("IsWindowVisible")
	procRegisterHotKey  = user32.NewProc("RegisterHotKey")
	procGetMessageW     = user32.NewProc("GetMessageW")
	procKeybdEvent      = user32.NewProc("keybd_event")
)

const (
	hwndTopMost   = ^uintptr(0) // -1
	hwndNoTopMost = ^uintptr(1) // -2
	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoActivate = 0x0010
	swpShowWindow = 0x0040
	swHide        = 0

	modAlt      = 0x0001
	modNoRepeat = 0x4000
	wmHotKey    = 0x0312
	vkE         = 0x45
	vkControl   = 0x11
	vkMenu      = 0x12 // Alt
	vkC         = 0x43
	keyeventfUp = 0x0002
)

type winMsg struct {
	HWND    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

func findOverlayHWND() uintptr {
	title, _ := syscall.UTF16PtrFromString("poe2-trade")
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(title)))
	return hwnd
}

func platformInit() {}

func platformHooks() overlay.PlatformHooks {
	return overlay.PlatformHooks{
		HotkeyLabel: "Alt+E",
		Elevate: func(enabled bool) {
			hwnd := findOverlayHWND()
			if hwnd == 0 {
				return
			}
			insertAfter := hwndNoTopMost
			if enabled {
				insertAfter = hwndTopMost
			}
			procSetWindowPos.Call(hwnd, insertAfter, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
		},
		ShowOverGame: func() {
			hwnd := findOverlayHWND()
			if hwnd == 0 {
				return
			}
			procSetWindowPos.Call(hwnd, hwndTopMost, 16, 16, 0, 0, swpNoSize|swpNoActivate|swpShowWindow)
		},
		Hide: func() {
			hwnd := findOverlayHWND()
			if hwnd == 0 {
				return
			}
			procShowWindow.Call(hwnd, swHide)
		},
		IsVisible: func() bool {
			hwnd := findOverlayHWND()
			if hwnd == 0 {
				return false
			}
			r, _, _ := procIsWindowVisible.Call(hwnd)
			return r != 0
		},
		RegisterHotkey: func(onTrigger func()) bool {
			ready := make(chan bool, 1)
			go func() {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				r, _, _ := procRegisterHotKey.Call(0, 1, modAlt|modNoRepeat, vkE)
				if r == 0 {
					ready <- false
					return
				}
				ready <- true
				var m winMsg
				for {
					ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
					if int32(ret) <= 0 {
						return
					}
					if m.Message == wmHotKey && m.WParam == 1 {
						onTrigger()
					}
				}
			}()
			return <-ready
		},
		SendCopy: func(useCmd bool) {
			if useCmd {
				return // Windows only uses Ctrl+C
			}
			// Release Alt first so PoE 2 receives clean Ctrl+C.
			procKeybdEvent.Call(vkMenu, 0, keyeventfUp, 0)
			procKeybdEvent.Call(vkControl, 0, 0, 0)
			procKeybdEvent.Call(vkC, 0, 0, 0)
			procKeybdEvent.Call(vkC, 0, keyeventfUp, 0)
			procKeybdEvent.Call(vkControl, 0, keyeventfUp, 0)
		},
	}
}

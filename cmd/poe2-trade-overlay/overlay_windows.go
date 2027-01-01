//go:build windows

package main

import (
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/jackofallops/poe2-trade/internal/overlay"
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	procFindWindowW      = user32.NewProc("FindWindowW")
	procSetWindowPos     = user32.NewProc("SetWindowPos")
	procShowWindow       = user32.NewProc("ShowWindow")
	procIsWindowVisible  = user32.NewProc("IsWindowVisible")
	procRegisterHotKey   = user32.NewProc("RegisterHotKey")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procKeybdEvent       = user32.NewProc("keybd_event")
	procGetCursorPos     = user32.NewProc("GetCursorPos")
	procGetSystemMetrics = user32.NewProc("GetSystemMetrics")
	procGetWindowLongPtr = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
	procGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")

	winQuickQuoteSeq atomic.Int64
)

const (
	hwndTopMost   = ^uintptr(0) // -1
	hwndNoTopMost = ^uintptr(1) // -2
	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoActivate = 0x0010
	swpShowWindow = 0x0040
	swHide        = 0

	gwlExStyle       = ^uintptr(19) // -20
	wsExLayered      = 0x00080000
	wsExTransparent  = 0x00000020
	smCxScreen       = 0
	smCyScreen       = 1

	modAlt      = 0x0001
	modNoRepeat = 0x4000
	wmHotKey    = 0x0312
	vkE         = 0x45
	vkControl   = 0x11
	vkMenu      = 0x12 // Alt
	vkC         = 0x43
	keyeventfUp = 0x0002
)

type winPoint struct{ X, Y int32 }

type winMsg struct {
	HWND    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
}

func findOverlayHWND() uintptr {
	title, _ := syscall.UTF16PtrFromString("poe2-trade")
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(title)))
	return hwnd
}

func setWinClickThrough(hwnd uintptr, enable bool) {
	ex, _, _ := procGetWindowLongPtr.Call(hwnd, gwlExStyle)
	if enable {
		ex |= wsExLayered | wsExTransparent
	} else {
		ex &^= wsExTransparent
	}
	procSetWindowLongPtr.Call(hwnd, gwlExStyle, ex)
}

func watchQuickQuoteDismiss(hwnd uintptr, seq int64) {
	// Grace period so the Ctrl+C trigger itself doesn't immediately dismiss.
	time.Sleep(250 * time.Millisecond)

	// Keys to watch: mouse buttons + common keyboard keys (never mouse movement).
	vks := []uintptr{0x01, 0x02, 0x04, 0x1B, 0x20, 0x09, 0x0D}
	for k := uintptr(0x30); k <= 0x5A; k++ {
		vks = append(vks, k)
	}
	// Clear prior pressed bits
	for _, vk := range vks {
		procGetAsyncKeyState.Call(vk)
	}

	ticker := time.NewTicker(30 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		if winQuickQuoteSeq.Load() != seq {
			return
		}
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			return
		}
		for _, vk := range vks {
			state, _, _ := procGetAsyncKeyState.Call(vk)
			if state&0x0001 != 0 {
				setWinClickThrough(hwnd, false)
				procShowWindow.Call(hwnd, swHide)
				return
			}
		}
	}
}

func platformInit() {}

func platformHooks() overlay.PlatformHooks {
	return overlay.PlatformHooks{
		HotkeyLabel: "Alt+E",
		CopyLabel:   "Ctrl+C",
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
		ShowFullUI: func(w, h int) {
			winQuickQuoteSeq.Add(1)
			hwnd := findOverlayHWND()
			if hwnd == 0 {
				return
			}
			setWinClickThrough(hwnd, false)
			procSetWindowPos.Call(hwnd, hwndTopMost, 16, 16, uintptr(w), uintptr(h), swpNoActivate|swpShowWindow)
		},
		ShowQuickQuote: func(w, h int) {
			seq := winQuickQuoteSeq.Add(1)
			hwnd := findOverlayHWND()
			if hwnd == 0 {
				return
			}
			var pt winPoint
			procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
			sw, _, _ := procGetSystemMetrics.Call(smCxScreen)
			sh, _, _ := procGetSystemMetrics.Call(smCyScreen)

			x := int(pt.X) + 20
			y := int(pt.Y) - 12
			if int(sw) > 0 && x+w+12 > int(sw) {
				x = int(pt.X) - w - 20
			}
			if x < 12 {
				x = 12
			}
			if int(sh) > 0 && y+h+12 > int(sh) {
				y = int(sh) - h - 12
			}
			if y < 12 {
				y = 12
			}

			setWinClickThrough(hwnd, true)
			procSetWindowPos.Call(hwnd, hwndTopMost, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoActivate|swpShowWindow)
			go watchQuickQuoteDismiss(hwnd, seq)
		},
		Hide: func() {
			winQuickQuoteSeq.Add(1)
			hwnd := findOverlayHWND()
			if hwnd == 0 {
				return
			}
			setWinClickThrough(hwnd, false)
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
				return
			}
			procKeybdEvent.Call(vkMenu, 0, keyeventfUp, 0)
			procKeybdEvent.Call(vkControl, 0, 0, 0)
			procKeybdEvent.Call(vkC, 0, 0, 0)
			procKeybdEvent.Call(vkC, 0, keyeventfUp, 0)
			procKeybdEvent.Call(vkControl, 0, keyeventfUp, 0)
		},
	}
}

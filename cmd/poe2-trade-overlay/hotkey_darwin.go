//go:build darwin

package main

import "C"

import "sync"

var (
	darwinHotkeyMu sync.RWMutex
	darwinHotkeyCb func()
)

//export goOnDarwinHotkey
func goOnDarwinHotkey() {
	darwinHotkeyMu.RLock()
	cb := darwinHotkeyCb
	darwinHotkeyMu.RUnlock()
	if cb != nil {
		cb()
	}
}

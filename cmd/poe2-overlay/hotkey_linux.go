//go:build linux

package main

import "C"

import "sync"

var (
	linuxHotkeyMu sync.RWMutex
	linuxHotkeyCb func()
)

//export goOnLinuxHotkey
func goOnLinuxHotkey() {
	linuxHotkeyMu.RLock()
	cb := linuxHotkeyCb
	linuxHotkeyMu.RUnlock()
	if cb != nil {
		cb()
	}
}

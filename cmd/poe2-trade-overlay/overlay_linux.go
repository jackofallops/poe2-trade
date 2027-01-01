//go:build linux

package main

/*
#cgo LDFLAGS: -lX11 -lXtst
#include <X11/Xlib.h>
#include <X11/keysym.h>
#include <X11/extensions/XTest.h>
#include <unistd.h>

extern void goOnLinuxHotkey(void);

static Display *gX11Display = NULL;

static int poe2LinuxInitX11(void) {
	if (gX11Display != NULL) return 1;
	XInitThreads();
	gX11Display = XOpenDisplay(NULL);
	return gX11Display != NULL ? 1 : 0;
}

static void poe2LinuxRunAltELoop(void) {
	if (!poe2LinuxInitX11()) return;

	Window root = DefaultRootWindow(gX11Display);
	KeyCode keyE = XKeysymToKeycode(gX11Display, XK_e);
	if (keyE == 0) return;

	// Grab Alt+E across NumLock (Mod2Mask) and CapsLock (LockMask) combinations.
	unsigned int masks[4] = {
		Mod1Mask,
		Mod1Mask | Mod2Mask,
		Mod1Mask | LockMask,
		Mod1Mask | Mod2Mask | LockMask
	};
	for (int i = 0; i < 4; i++) {
		XGrabKey(gX11Display, keyE, masks[i], root, False, GrabModeAsync, GrabModeAsync);
	}
	XSelectInput(gX11Display, root, KeyPressMask);
	XFlush(gX11Display);

	XEvent ev;
	while (1) {
		XNextEvent(gX11Display, &ev);
		if (ev.type == KeyPress && ev.xkey.keycode == keyE) {
			goOnLinuxHotkey();
		}
	}
}

static void poe2LinuxSendCtrlC(void) {
	Display *dpy = XOpenDisplay(NULL);
	if (!dpy) return;

	KeyCode alt = XKeysymToKeycode(dpy, XK_Alt_L);
	KeyCode ctrl = XKeysymToKeycode(dpy, XK_Control_L);
	KeyCode keyC = XKeysymToKeycode(dpy, XK_c);

	// Release Alt so the game sees a clean Ctrl+C.
	if (alt) XTestFakeKeyEvent(dpy, alt, False, CurrentTime);
	usleep(25000);
	if (ctrl && keyC) {
		XTestFakeKeyEvent(dpy, ctrl, True, CurrentTime);
		XTestFakeKeyEvent(dpy, keyC, True, CurrentTime);
		usleep(10000);
		XTestFakeKeyEvent(dpy, keyC, False, CurrentTime);
		XTestFakeKeyEvent(dpy, ctrl, False, CurrentTime);
	}
	XFlush(dpy);
	XCloseDisplay(dpy);
}
*/
import "C"

import "github.com/jackofallops/poe2-trade/internal/overlay"

func platformInit() {}

func platformHooks() overlay.PlatformHooks {
	return overlay.PlatformHooks{
		HotkeyLabel: "Alt+E",
		CopyLabel:   "Ctrl+C",
		RegisterHotkey: func(onTrigger func()) bool {
			if C.poe2LinuxInitX11() == 0 {
				return false
			}
			linuxHotkeyMu.Lock()
			linuxHotkeyCb = onTrigger
			linuxHotkeyMu.Unlock()
			go func() {
				C.poe2LinuxRunAltELoop()
			}()
			return true
		},
		SendCopy: func(useCmd bool) {
			if useCmd {
				return
			}
			C.poe2LinuxSendCtrlC()
		},
	}
}

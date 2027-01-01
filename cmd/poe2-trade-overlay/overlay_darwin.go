//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework Carbon -framework ApplicationServices -framework UniformTypeIdentifiers

#import <Cocoa/Cocoa.h>
#import <Carbon/Carbon.h>
#import <ApplicationServices/ApplicationServices.h>
#include <unistd.h>

extern void goOnDarwinHotkey(void);

static BOOL gOverlayPinned = YES;
static BOOL gAutoHide = YES;
static BOOL gQuickQuoteMode = NO;
static NSTimeInterval gLastShownAt = 0;
static id gMouseMonitor = nil;
static id gKeyMonitor = nil;
static EventHotKeyRef gHotKeyRef = NULL;

static NSWindow *poe2MainWindow(void) {
	// Skip NSStatusBarWindow (created by the macOS System Tray) and match our overlay window by title.
	for (NSWindow *w in [NSApp windows]) {
		if ([[w title] isEqualToString:@"poe2-trade"] && [w contentView] != nil) {
			return w;
		}
	}
	// Fallback for frameless windows if title is cleared by the OS: pick first non-status-bar window.
	for (NSWindow *w in [NSApp windows]) {
		NSString *cls = NSStringFromClass([w class]);
		if (![cls containsString:@"StatusBar"] && [w contentView] != nil) {
			return w;
		}
	}
	return nil;
}

static void poe2HandleGlobalInput(NSEvent *event) {
	NSWindow *win = poe2MainWindow();
	if (!win || ![win isVisible]) {
		return;
	}
	if ([[NSProcessInfo processInfo] systemUptime] - gLastShownAt < 0.25) {
		return;
	}

	// Quick-Quote is purely informational: dismiss on ANY mouse button click or key press (never mouse move).
	if (gQuickQuoteMode) {
		[win orderOut:nil];
		gQuickQuoteMode = NO;
		return;
	}

	// Full UI mode: dismiss only on mouse clicks outside the overlay frame when AutoHide is enabled.
	if (!gAutoHide) {
		return;
	}
	NSEventType t = [event type];
	if (t == NSEventTypeLeftMouseDown || t == NSEventTypeRightMouseDown || t == NSEventTypeOtherMouseDown) {
		NSPoint mouseLoc = [NSEvent mouseLocation];
		if (!NSPointInRect(mouseLoc, [win frame])) {
			[win orderOut:nil];
		}
	}
}

static OSStatus poe2HotKeyHandler(EventHandlerCallRef nextHandler, EventRef theEvent, void *userData) {
	goOnDarwinHotkey();
	return noErr;
}

static int poe2RegisterCmdE(void) {
	__block OSStatus status = -1;
	void (^registerBlock)(void) = ^{
		EventTypeSpec eventType;
		eventType.eventClass = kEventClassKeyboard;
		eventType.eventKind = kEventHotKeyPressed;

		InstallApplicationEventHandler(&poe2HotKeyHandler, 1, &eventType, NULL, NULL);

		EventHotKeyID hotKeyID;
		hotKeyID.signature = 'POE2';
		hotKeyID.id = 1;

		status = RegisterEventHotKey(
			kVK_ANSI_E,
			cmdKey,
			hotKeyID,
			GetApplicationEventTarget(),
			0,
			&gHotKeyRef
		);
	};

	if ([NSThread isMainThread]) {
		registerBlock();
	} else {
		dispatch_sync(dispatch_get_main_queue(), registerBlock);
	}
	return status == noErr ? 1 : 0;
}

static int poe2HasAccessibility(void) {
	return AXIsProcessTrusted() ? 1 : 0;
}

static void poe2SendCopyKey(int useCmd) {
	for (int i = 0; i < 15; i++) {
		CGEventFlags cur = CGEventSourceFlagsState(kCGEventSourceStateHIDSystemState);
		if ((cur & kCGEventFlagMaskCommand) == 0) {
			break;
		}
		usleep(15000);
	}

	CGEventSourceRef src = CGEventSourceCreate(kCGEventSourceStateHIDSystemState);
	if (!src) return;

	CGEventFlags flags = useCmd ? kCGEventFlagMaskCommand : kCGEventFlagMaskControl;
	CGEventRef keyDown = CGEventCreateKeyboardEvent(src, (CGKeyCode)kVK_ANSI_C, true);
	CGEventRef keyUp = CGEventCreateKeyboardEvent(src, (CGKeyCode)kVK_ANSI_C, false);
	if (keyDown && keyUp) {
		CGEventSetFlags(keyDown, flags);
		CGEventSetFlags(keyUp, flags);
		CGEventPost(kCGHIDEventTap, keyDown);
		usleep(10000);
		CGEventPost(kCGHIDEventTap, keyUp);
	}
	if (keyDown) CFRelease(keyDown);
	if (keyUp) CFRelease(keyUp);
	CFRelease(src);
}

static void poe2EnsureInputMonitor(void) {
	// Keep mouse-button and key-down monitors SEPARATE: macOS delivers global mouse-down
	// events without Accessibility permission, whereas combining NSEventMaskKeyDown into the
	// same monitor causes macOS to suppress ALL events when Accessibility isn't granted.
	if (gMouseMonitor == nil) {
		NSEventMask mouseMask = NSEventMaskLeftMouseDown | NSEventMaskRightMouseDown | NSEventMaskOtherMouseDown;
		gMouseMonitor = [NSEvent addGlobalMonitorForEventsMatchingMask:mouseMask
			handler:^(NSEvent *event) {
				dispatch_async(dispatch_get_main_queue(), ^{
					poe2HandleGlobalInput(event);
				});
			}];
	}
	if (gKeyMonitor == nil) {
		gKeyMonitor = [NSEvent addGlobalMonitorForEventsMatchingMask:NSEventMaskKeyDown
			handler:^(NSEvent *event) {
				dispatch_async(dispatch_get_main_queue(), ^{
					poe2HandleGlobalInput(event);
				});
			}];
	}
}

static NSScreen *poe2ActiveScreen(void) {
	NSPoint mouse = [NSEvent mouseLocation];
	for (NSScreen *scr in [NSScreen screens]) {
		if (NSPointInRect(mouse, [scr frame])) {
			return scr;
		}
	}
	return [NSScreen mainScreen];
}

static void poe2PositionTopLeft(NSWindow *win, CGFloat width, CGFloat height) {
	if (!win) return;
	NSScreen *target = poe2ActiveScreen();
	if (!target) return;
	NSRect vf = [target visibleFrame];
	const CGFloat margin = 16.0;
	CGFloat x = vf.origin.x + margin;
	CGFloat y = vf.origin.y + vf.size.height - height - margin;
	if (y < vf.origin.y) y = vf.origin.y;
	[win setFrame:NSMakeRect(x, y, width, height) display:YES animate:NO];
}

static void poe2PositionNearCursor(NSWindow *win, CGFloat width, CGFloat height) {
	if (!win) return;
	NSScreen *target = poe2ActiveScreen();
	if (!target) return;
	NSRect vf = [target visibleFrame];
	NSPoint mouse = [NSEvent mouseLocation];
	const CGFloat offset = 20.0;
	const CGFloat pad = 12.0;

	// Place to the right and slightly below the cursor; flip if near right/bottom screen edge.
	CGFloat x = mouse.x + offset;
	if (x + width + pad > vf.origin.x + vf.size.width) {
		x = mouse.x - width - offset;
	}
	if (x < vf.origin.x + pad) {
		x = vf.origin.x + pad;
	}

	CGFloat y = mouse.y - height + 24.0;
	if (y < vf.origin.y + pad) {
		y = vf.origin.y + pad;
	}
	if (y + height + pad > vf.origin.y + vf.size.height) {
		y = vf.origin.y + vf.size.height - height - pad;
	}

	[win setFrame:NSMakeRect(x, y, width, height) display:YES animate:NO];
}

static void poe2ApplyPanelLevel(NSWindow *win, BOOL pinned) {
	if (!win) return;
	if (pinned) {
		[win setLevel:NSScreenSaverWindowLevel];
		[win setCollectionBehavior:
			NSWindowCollectionBehaviorCanJoinAllSpaces |
			NSWindowCollectionBehaviorFullScreenAuxiliary |
			NSWindowCollectionBehaviorStationary |
			NSWindowCollectionBehaviorIgnoresCycle];
		[win setHidesOnDeactivate:NO];
	} else {
		[win setLevel:NSNormalWindowLevel];
		[win setCollectionBehavior:NSWindowCollectionBehaviorDefault];
	}
}

static void poe2SetAutoHide(int enabled) {
	dispatch_async(dispatch_get_main_queue(), ^{
		gAutoHide = (enabled != 0);
		poe2EnsureInputMonitor();
	});
}

static void poe2ElevateOverlay(int enabled) {
	dispatch_async(dispatch_get_main_queue(), ^{
		gOverlayPinned = (enabled != 0);
		poe2EnsureInputMonitor();
		NSWindow *win = poe2MainWindow();
		if (win) {
			poe2ApplyPanelLevel(win, gOverlayPinned);
			if (!gQuickQuoteMode) {
				NSRect f = [win frame];
				poe2PositionTopLeft(win, f.size.width, f.size.height);
			}
		}
	});
}

static void poe2ShowFullUI(int width, int height) {
	dispatch_async(dispatch_get_main_queue(), ^{
		poe2EnsureInputMonitor();
		NSWindow *win = poe2MainWindow();
		if (win) {
			gQuickQuoteMode = NO;
			[win setIgnoresMouseEvents:NO];
			poe2ApplyPanelLevel(win, gOverlayPinned);
			poe2PositionTopLeft(win, (CGFloat)width, (CGFloat)height);
			gLastShownAt = [[NSProcessInfo processInfo] systemUptime];
			if (![win isOnActiveSpace]) {
				[win orderOut:nil];
			}
			[win orderFrontRegardless];
		}
	});
}

static void poe2ShowQuickQuote(int width, int height) {
	dispatch_async(dispatch_get_main_queue(), ^{
		poe2EnsureInputMonitor();
		NSWindow *win = poe2MainWindow();
		if (win) {
			gQuickQuoteMode = YES;
			[win setIgnoresMouseEvents:YES];
			poe2ApplyPanelLevel(win, YES);
			poe2PositionNearCursor(win, (CGFloat)width, (CGFloat)height);
			gLastShownAt = [[NSProcessInfo processInfo] systemUptime];
			if (![win isOnActiveSpace]) {
				[win orderOut:nil];
			}
			[win orderFrontRegardless];
		}
	});
}

static void poe2HideOverlay(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		gQuickQuoteMode = NO;
		NSWindow *win = poe2MainWindow();
		if (win) {
			[win setIgnoresMouseEvents:NO];
			[win orderOut:nil];
		}
	});
}

static int poe2IsOverlayVisible(void) {
	__block int vis = 0;
	void (^check)(void) = ^{
		NSWindow *win = poe2MainWindow();
		vis = (win && [win isVisible]) ? 1 : 0;
	};
	if ([NSThread isMainThread]) {
		check();
	} else {
		dispatch_sync(dispatch_get_main_queue(), check);
	}
	return vis;
}

static long poe2PasteboardChangeCount(void) {
	@autoreleasepool {
		return (long)[[NSPasteboard generalPasteboard] changeCount];
	}
}
*/
import "C"

import (
	"github.com/jackofallops/poe2-trade/internal/overlay"
)

func platformInit() {}

func platformHooks() overlay.PlatformHooks {
	return overlay.PlatformHooks{
		HotkeyLabel: "Cmd+E",
		CopyLabel:   "Ctrl+C",
		ClipboardChangeCount: func() int64 {
			return int64(C.poe2PasteboardChangeCount())
		},
		Elevate: func(enabled bool) {
			if enabled {
				C.poe2ElevateOverlay(1)
			} else {
				C.poe2ElevateOverlay(0)
			}
		},
		SetAutoHide: func(enabled bool) {
			if enabled {
				C.poe2SetAutoHide(1)
			} else {
				C.poe2SetAutoHide(0)
			}
		},
		ShowFullUI: func(w, h int) {
			C.poe2ShowFullUI(C.int(w), C.int(h))
		},
		ShowQuickQuote: func(w, h int) {
			C.poe2ShowQuickQuote(C.int(w), C.int(h))
		},
		Hide: func() {
			C.poe2HideOverlay()
		},
		IsVisible: func() bool {
			return C.poe2IsOverlayVisible() != 0
		},
		RegisterHotkey: func(onTrigger func()) bool {
			darwinHotkeyMu.Lock()
			darwinHotkeyCb = onTrigger
			darwinHotkeyMu.Unlock()
			return C.poe2RegisterCmdE() != 0
		},
		SendCopy: func(useCmd bool) {
			if useCmd {
				C.poe2SendCopyKey(1)
			} else {
				C.poe2SendCopyKey(0)
			}
		},
		HasAccessibility: func() bool {
			return C.poe2HasAccessibility() != 0
		},
	}
}

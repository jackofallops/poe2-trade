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

@interface POE2OverlayPanel : NSPanel <NSWindowDelegate>
@end

static POE2OverlayPanel *gOverlayPanel = nil;
static BOOL gOverlayPinned = YES;
static BOOL gAutoHide = YES;
static NSTimeInterval gLastShownAt = 0;
static id gMouseMonitor = nil;
static EventHotKeyRef gHotKeyRef = NULL;

static void poe2AutoHideIfOutside(void) {
	if (!gAutoHide || !gOverlayPanel || ![gOverlayPanel isVisible]) {
		return;
	}
	if ([[NSProcessInfo processInfo] systemUptime] - gLastShownAt < 0.25) {
		return;
	}
	NSPoint mouseLoc = [NSEvent mouseLocation];
	if (!NSPointInRect(mouseLoc, [gOverlayPanel frame])) {
		[gOverlayPanel orderOut:nil];
	}
}

@implementation POE2OverlayPanel
- (BOOL)canBecomeKeyWindow {
	return YES;
}
- (BOOL)canBecomeMainWindow {
	return NO;
}
- (void)windowDidResignKey:(NSNotification *)notification {
	if (gAutoHide && gOverlayPanel && [gOverlayPanel isVisible]) {
		if ([[NSProcessInfo processInfo] systemUptime] - gLastShownAt >= 0.25) {
			[gOverlayPanel orderOut:nil];
		}
	}
}
- (void)windowWillClose:(NSNotification *)notification {
	[NSApp terminate:nil];
}
@end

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
	// Wait briefly if the user is still holding Cmd from Cmd+E so PoE 2 receives a clean copy chord.
	for (int i = 0; i < 15; i++) {
		CGEventFlags cur = CGEventSourceFlagsState(kCGEventSourceStateHIDSystemState);
		if ((cur & kCGEventFlagMaskCommand) == 0) {
			break;
		}
		usleep(15000); // 15ms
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

static void poe2InitDarwinApp(void) {
	[NSApplication sharedApplication];
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
}

static void poe2EnsureMouseMonitor(void) {
	if (gMouseMonitor != nil) return;
	gMouseMonitor = [NSEvent addGlobalMonitorForEventsMatchingMask:(NSEventMaskLeftMouseDown | NSEventMaskRightMouseDown)
		handler:^(NSEvent *event) {
			dispatch_async(dispatch_get_main_queue(), ^{
				poe2AutoHideIfOutside();
			});
		}];
}

static void poe2ApplyPanelLevel(BOOL pinned) {
	gOverlayPinned = pinned;
	if (!gOverlayPanel) return;
	if (pinned) {
		[gOverlayPanel setFloatingPanel:YES];
		[gOverlayPanel setLevel:NSScreenSaverWindowLevel];
		[gOverlayPanel setCollectionBehavior:
			NSWindowCollectionBehaviorCanJoinAllSpaces |
			NSWindowCollectionBehaviorFullScreenAuxiliary |
			NSWindowCollectionBehaviorStationary |
			NSWindowCollectionBehaviorIgnoresCycle];
		[gOverlayPanel setHidesOnDeactivate:NO];
	} else {
		[gOverlayPanel setFloatingPanel:NO];
		[gOverlayPanel setLevel:NSNormalWindowLevel];
		[gOverlayPanel setCollectionBehavior:NSWindowCollectionBehaviorDefault];
	}
}

static void poe2PositionTopLeft(NSWindow *win) {
	if (!win) return;
	// Pick the screen currently under the mouse cursor (active display in multi-monitor setups).
	NSPoint mouse = [NSEvent mouseLocation];
	NSScreen *target = [NSScreen mainScreen];
	for (NSScreen *scr in [NSScreen screens]) {
		if (NSPointInRect(mouse, [scr frame])) {
			target = scr;
			break;
		}
	}
	if (!target) return;
	NSRect vf = [target visibleFrame];
	NSRect f = [win frame];
	const CGFloat margin = 16.0;
	CGFloat x = vf.origin.x + margin;
	CGFloat y = vf.origin.y + vf.size.height - f.size.height - margin;
	if (y < vf.origin.y) y = vf.origin.y;
	[win setFrameOrigin:NSMakePoint(x, y)];
}

static void poe2EnsurePanel(void) {
	if (gOverlayPanel != nil) return;

	NSWindow *orig = nil;
	for (NSWindow *w in [NSApp windows]) {
		if (w != gOverlayPanel && [w contentView] != nil) {
			orig = w;
			break;
		}
	}
	if (!orig) return;

	NSRect frame = [orig frame];
	NSView *content = [orig contentView];
	[orig setContentView:[[NSView alloc] initWithFrame:NSZeroRect]];
	[orig orderOut:nil];

	NSWindowStyleMask mask =
		NSWindowStyleMaskTitled |
		NSWindowStyleMaskClosable |
		NSWindowStyleMaskResizable |
		NSWindowStyleMaskNonactivatingPanel;

	gOverlayPanel = [[POE2OverlayPanel alloc]
		initWithContentRect:frame
		styleMask:mask
		backing:NSBackingStoreBuffered
		defer:NO];

	[gOverlayPanel setTitle:@"poe2-trade"];
	[gOverlayPanel setAppearance:[NSAppearance appearanceNamed:NSAppearanceNameDarkAqua]];
	[gOverlayPanel setBackgroundColor:[NSColor colorWithRed:11.0/255.0 green:10.0/255.0 blue:12.0/255.0 alpha:0.96]];
	[gOverlayPanel setBecomesKeyOnlyIfNeeded:YES];
	[gOverlayPanel setDelegate:gOverlayPanel];
	[gOverlayPanel setContentView:content];

	poe2ApplyPanelLevel(gOverlayPinned);
	poe2PositionTopLeft(gOverlayPanel);
	poe2EnsureMouseMonitor();
	gLastShownAt = [[NSProcessInfo processInfo] systemUptime];
	[gOverlayPanel orderFrontRegardless];
}

static void poe2SetAutoHide(int enabled) {
	dispatch_async(dispatch_get_main_queue(), ^{
		gAutoHide = (enabled != 0);
	});
}

static void poe2ElevateOverlay(int enabled) {
	dispatch_async(dispatch_get_main_queue(), ^{
		gOverlayPinned = (enabled != 0);
		poe2EnsurePanel();
		poe2ApplyPanelLevel(gOverlayPinned);
	});
}

static void poe2ShowOverGame(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		poe2EnsurePanel();
		poe2ApplyPanelLevel(YES);
		if (gOverlayPanel) {
			poe2PositionTopLeft(gOverlayPanel);
			gLastShownAt = [[NSProcessInfo processInfo] systemUptime];
			if (![gOverlayPanel isOnActiveSpace]) {
				[gOverlayPanel orderOut:nil];
			}
			[gOverlayPanel orderFrontRegardless];
		}
	});
}

static void poe2HideOverlay(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (gOverlayPanel) {
			[gOverlayPanel orderOut:nil];
		}
	});
}

static int poe2IsOverlayVisible(void) {
	__block int vis = 0;
	if ([NSThread isMainThread]) {
		vis = (gOverlayPanel && [gOverlayPanel isVisible]) ? 1 : 0;
	} else {
		dispatch_sync(dispatch_get_main_queue(), ^{
			vis = (gOverlayPanel && [gOverlayPanel isVisible]) ? 1 : 0;
		});
	}
	return vis;
}
*/
import "C"

import (
	"github.com/jackofallops/poe2-trade/internal/overlay"
)

func platformInit() {
	C.poe2InitDarwinApp()
}

func platformHooks() overlay.PlatformHooks {
	return overlay.PlatformHooks{
		HotkeyLabel: "Cmd+E",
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
		ShowOverGame: func() {
			C.poe2ShowOverGame()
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

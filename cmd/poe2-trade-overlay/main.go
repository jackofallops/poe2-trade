package main

import (
	"embed"
	"io/fs"
	"log"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jackofallops/poe2-trade/internal/overlay"
	"github.com/jackofallops/poe2-trade/internal/version"
)

//go:embed all:frontend
var assets embed.FS

func main() {
	platformInit()

	frontendFS, err := fs.Sub(assets, "frontend")
	if err != nil {
		log.Fatalf("embed frontend: %v", err)
	}

	svc := overlay.NewService(platformHooks())

	app := application.New(application.Options{
		Name:        "poe2-trade",
		Description: "Cross-platform Path of Exile 2 Trade Overlay",
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(frontendFS),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.jackofallops.poe2-trade",
			AdditionalData: map[string]string{
				"version": version.Version,
			},
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				svc.ShowOverlay()
				if launched := data.AdditionalData["version"]; launched != "" && launched != version.Version {
					svc.NotifyVersionMismatch(launched)
				}
			},
		},
		Mac: application.MacOptions{
			ActivationPolicy: application.ActivationPolicyAccessory,
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "poe2-trade",
		Width:            680,
		Height:           740,
		MinWidth:         280,
		MinHeight:        140,
		Hidden:           true,
		Frameless:        true,
		AlwaysOnTop:      true,
		HideOnEscape:     true,
		BackgroundColour: application.NewRGBA(11, 10, 12, 245),
		URL:              "/",
		Mac: application.MacWindow{
			Appearance:  application.NSAppearanceNameDarkAqua,
			WindowClass: application.MacWindowClassPanel,
			WindowLevel: application.MacWindowLevelScreenSaver,
			CollectionBehavior: application.MacWindowCollectionBehaviorCanJoinAllSpaces |
				application.MacWindowCollectionBehaviorFullScreenAuxiliary |
				application.MacWindowCollectionBehaviorStationary |
				application.MacWindowCollectionBehaviorIgnoresCycle,
			PanelPreferences: application.MacPanelPreferences{
				FloatingPanel:          true,
				BecomesKeyOnlyIfNeeded: true,
				NonActivating:          true,
			},
		},
		Windows: application.WindowsWindow{
			Theme: application.Dark,
		},
	})

	svc.SetApp(app, win)

	// System Tray / Menu Bar icon across macOS, Windows, and Linux
	tray := app.SystemTray.New()
	tray.SetTooltip("poe2-trade v" + version.Version + " — Path of Exile 2 Trade Overlay")
	if runtime.GOOS == "darwin" {
		tray.SetTemplateIcon(makeTrayIconPNG(true))
	} else {
		tray.SetIcon(makeTrayIconPNG(false))
	}

	trayMenu := app.NewMenu()
	trayMenu.Add("poe2-trade v" + version.Version).SetEnabled(false)
	trayMenu.AddSeparator()
	trayMenu.Add("Show Overlay").OnClick(func(_ *application.Context) {
		svc.ShowOverlay()
	})
	trayMenu.Add("Hide Overlay").OnClick(func(_ *application.Context) {
		svc.HideOverlay()
	})
	trayMenu.Add("Sync GGG Metadata").OnClick(func(_ *application.Context) {
		go func() {
			_, _ = svc.SyncMetadata()
		}()
	})
	trayMenu.AddSeparator()
	trayMenu.Add("Quit poe2-trade").OnClick(func(_ *application.Context) {
		app.Quit()
	})
	tray.SetMenu(trayMenu)

	if err := app.Run(); err != nil {
		log.Fatalf("poe2-trade-overlay failed: %v", err)
	}
}

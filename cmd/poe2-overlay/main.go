package main

import (
	"embed"
	"io/fs"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jackofallops/poe2-trade/internal/overlay"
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
		Mac: application.MacOptions{
			ActivationPolicy: application.ActivationPolicyAccessory,
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "poe2-trade",
		Width:            680,
		Height:           740,
		MinWidth:         500,
		MinHeight:        480,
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

	if err := app.Run(); err != nil {
		log.Fatalf("poe2-overlay failed: %v", err)
	}
}

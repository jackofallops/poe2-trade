package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"github.com/jackofallops/poe2-trade/internal/overlay"
)

//go:embed all:frontend
var assets embed.FS

func main() {
	platformInit()
	svc := overlay.NewService(platformHooks())

	err := wails.Run(&options.App{
		Title:            "poe2-trade",
		Width:            680,
		Height:           740,
		MinWidth:         500,
		MinHeight:        480,
		AlwaysOnTop:      true,
		BackgroundColour: &options.RGBA{R: 17, G: 19, B: 24, A: 245},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:  svc.Startup,
		OnShutdown: svc.Shutdown,
		Bind: []any{
			svc,
		},
		Mac: &mac.Options{
			Appearance:           mac.NSAppearanceNameDarkAqua,
			WebviewIsTransparent: false,
		},
		Windows: &windows.Options{
			Theme: windows.Dark,
		},
	})
	if err != nil {
		log.Fatalf("poe2-overlay failed: %v", err)
	}
}

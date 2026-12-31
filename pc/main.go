package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app, err := NewApp()
	if err != nil {
		log.Fatalf("init PhoenixReader: %v", err)
	}

	err = wails.Run(&options.App{
		Title:            "PhoenixReader",
		Width:            1280,
		Height:           820,
		MinWidth:         760,
		MinHeight:        540,
		Frameless:        true,
		BackgroundColour: &options.RGBA{R: 28, G: 28, B: 30, A: 255},
		AssetServer: &assetserver.Options{
			Assets:  assets,
			Handler: app.assetHandler(),
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true,
			DisableWebViewDrop: false,
		},
		Windows: &windows.Options{
			Theme: windows.Dark,
		},
		Bind: []any{
			app,
		},
	})

	if err != nil {
		log.Fatalf("run PhoenixReader: %v", err)
	}
}

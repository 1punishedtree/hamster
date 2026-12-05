package main

import (
	"log"

	"github.com/15b883/hamster/internal/gui"
	"github.com/15b883/hamster/internal/services"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func main() {
	core := services.DefaultCore()
	app := application.New(application.Options{
		Name:        "Hamster",
		Description: "Synology DSM desktop client",
		Icon:        gui.IconBytes(),
		Services:    services.Services(core),
		Assets: application.AssetOptions{
			Handler: services.AssetHandler(core, application.BundledAssetFileServer(gui.Assets)),
		},
		Mac: application.MacOptions{
			// macOS convention: closing the last window keeps the app running.
			// Cmd+Q or Dock > Quit exits.
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:            "main",
		Title:           "Hamster",
		Width:           1120,
		Height:          740,
		MinWidth:        880,
		MinHeight:       560,
		EnableFileDrop:  true,
		URL:             "/",
		DevToolsEnabled: true,
		Mac: application.MacWindow{
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInsetUnified,
			InvisibleTitleBarHeight: 40,
		},
	})

	// The red close button hides the window instead of destroying it, so the
	// process, login session and caches survive. Clicking the Dock icon shows
	// it again (Wails re-shows hidden windows on applicationShouldHandleReopen).
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		window.Hide()
		event.Cancel()
	})
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		app.Event.Emit("hamster:files-dropped", map[string]any{
			"files": event.Context().DroppedFiles(),
		})
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

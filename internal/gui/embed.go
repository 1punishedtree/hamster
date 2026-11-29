package gui

import "embed"

// Assets is the desktop UI. The release binary serves these files itself;
// there is no frontend dev server.
//
//go:embed all:assets
var Assets embed.FS

// IconBytes returns the app icon for the Dock and About box.
func IconBytes() []byte {
	icon, err := Assets.ReadFile("app-icon.png")
	if err != nil {
		return nil
	}
	return icon
}

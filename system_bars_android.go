//go:build android

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// setSystemBars keeps the status-bar icons readable on the transparent bar:
// dark icons on the light theme, light icons on the dark theme. The Java
// bridge calls "dark" dark icons and "light" light icons.
func setSystemBars(dark bool) {
	style := "dark"
	if dark {
		style = "light"
	}
	application.Android.SetStatusBar(`{"style":"` + style + `"}`)
}

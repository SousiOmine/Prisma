//go:build android

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// watchSoftKeyboard turns on Wails' soft keyboard watcher. It emits
// "common:keyboard" with the keyboard height in device pixels whenever the
// keyboard or its candidate bar shows and hides. Android draws the window
// edge to edge and does not resize it for the keyboard, so the frontend needs
// the height to keep the bottom of the UI above it.
func watchSoftKeyboard() {
	application.Android.SetKeyboardWatch(true)
}

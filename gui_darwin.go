//go:build darwin && cgo

package main

import (
	"runtime"

	webview "github.com/webview/webview_go"
)

func init() { runtime.LockOSThread() } // Cocoa exige le fil principal

// openWindow affiche l'assistant dans une vraie fenêtre (moteur WebKit de macOS).
func openWindow(url string) bool {
	w := webview.New(false)
	if w == nil {
		return false
	}
	defer w.Destroy()
	w.SetTitle("WiFi Lycées BFC")
	w.SetSize(460, 700, webview.HintFixed)
	w.Navigate(url)
	w.Run()
	return true
}

//go:build windows

package main

import (
	"path/filepath"

	webview2 "github.com/jchv/go-webview2"
)

// openWindow affiche l'assistant dans une vraie fenêtre (moteur WebView2 de Windows).
// Renvoie false si WebView2 n'est pas disponible (on passera alors par le navigateur).
func openWindow(url string) bool {
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  filepath.Join(dataDir(), "fenetre"),
		WindowOptions: webview2.WindowOptions{
			Title: "WiFi Lycées BFC", Width: 460, Height: 700, Center: true, IconId: 1,
		},
	})
	if w == nil {
		return false
	}
	defer w.Destroy()
	w.SetSize(460, 700, webview2.HintFixed)
	w.Navigate(url)
	w.Run()
	return true
}

//go:build !windows && !(darwin && cgo)

package main

// Sans moteur de fenêtre intégré : l'assistant s'ouvre dans le navigateur.
func openWindow(string) bool { return false }

//go:build !windows

package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

func exeName() string { return appName }

func platformDataDir() string {
	h, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		return filepath.Join(h, "Library", "Application Support", appName)
	}
	if x := os.Getenv("XDG_DATA_HOME"); x != "" {
		return filepath.Join(x, appName)
	}
	return filepath.Join(h, ".local", "share", appName)
}

// Mac / Linux : fichier lisible uniquement par l'utilisateur (droits 600).
func encryptSecret(s string) (string, error) {
	return "b64:" + base64.StdEncoding.EncodeToString([]byte(s)), nil
}

func decryptSecret(s string) (string, error) {
	if !strings.HasPrefix(s, "b64:") {
		return "", errors.New("format inconnu")
	}
	b, err := base64.StdEncoding.DecodeString(s[4:])
	return string(b), err
}

func autostartFile() string {
	h, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		return filepath.Join(h, "Library", "LaunchAgents", "com.wifilyceesbfc.plist")
	}
	return filepath.Join(h, ".config", "autostart", "wifi-lycees-bfc.desktop")
}

func enableAutostart(exe string) error {
	p := autostartFile()
	os.MkdirAll(filepath.Dir(p), 0o755)
	var c string
	if runtime.GOOS == "darwin" {
		c = fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>com.wifilyceesbfc</string>
<key>ProgramArguments</key><array><string>%s</string><string>--background</string></array>
<key>RunAtLoad</key><true/>
</dict></plist>
`, exe)
	} else {
		c = fmt.Sprintf("[Desktop Entry]\nType=Application\nName=WiFi Lycées BFC\nExec=\"%s\" --background\nX-GNOME-Autostart-enabled=true\nNoDisplay=true\n", exe)
	}
	return os.WriteFile(p, []byte(c), 0o644)
}

func disableAutostart() { os.Remove(autostartFile()) }

func startDetached(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func openBrowser(url string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", url).Start()
	}
	return exec.Command("xdg-open", url).Start()
}

func showError(msg string) { fmt.Fprintln(os.Stderr, msg) }

// Mac / Linux : le système utilise déjà le DNS fourni par le réseau.
func networkDNSCandidates() []string { return nil }

// ---- ancienne version (« WiFiLycee ») ----------------------------------------

func legacyDataDir() string {
	return filepath.Join(filepath.Dir(platformDataDir()), legacyName)
}

func removeLegacyAutostart() {
	h, _ := os.UserHomeDir()
	os.Remove(filepath.Join(h, "Library", "LaunchAgents", "com.wifilycee.plist"))
	os.Remove(filepath.Join(h, ".config", "autostart", "wifi-lycee.desktop"))
}

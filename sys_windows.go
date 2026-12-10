package main

import (
	"encoding/base64"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func exeName() string { return appName + ".exe" }

func platformDataDir() string {
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return filepath.Join(d, appName)
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, "AppData", "Local", appName)
}

// Mot de passe chiffré avec le compte Windows de l'utilisateur (DPAPI).
func blob(b []byte) *windows.DataBlob {
	if len(b) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

func encryptSecret(s string) (string, error) {
	var out windows.DataBlob
	if err := windows.CryptProtectData(blob([]byte(s)), nil, nil, 0, nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return "dpapi:" + base64.StdEncoding.EncodeToString(unsafe.Slice(out.Data, out.Size)), nil
}

func decryptSecret(s string) (string, error) {
	if !strings.HasPrefix(s, "dpapi:") {
		return "", errors.New("format inconnu")
	}
	in, err := base64.StdEncoding.DecodeString(s[6:])
	if err != nil {
		return "", err
	}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(blob(in), nil, nil, 0, nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return string(unsafe.Slice(out.Data, out.Size)), nil
}

func enableAutostart(exe string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(appName, `"`+exe+`" --background`)
}

func disableAutostart() {
	if k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE); err == nil {
		k.DeleteValue(appName)
		k.Close()
	}
}

func startDetached(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true,
		CreationFlags: 0x00000008 | 0x00000200} // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func openBrowser(url string) error {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func showError(msg string) {
	t, _ := syscall.UTF16PtrFromString("WiFi Lycées BFC")
	m, _ := syscall.UTF16PtrFromString(msg)
	windows.MessageBox(0, m, t, windows.MB_ICONERROR)
}

// networkDNSCandidates : serveurs DNS, passerelles et serveurs DHCP des cartes
// réseau actives. Sert quand le DNS réglé sur le PC (1.1.1.1, 8.8.8.8, DNS chiffré…)
// ne connaît pas l'adresse du portail du lycée.
func networkDNSCandidates() []string {
	size := uint32(15000)
	var buf []byte
	var first *windows.IpAdapterAddresses
	for i := 0; i < 3; i++ {
		buf = make([]byte, size)
		first = (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_INET, windows.GAA_FLAG_INCLUDE_GATEWAYS, 0, first, &size)
		if err == nil {
			break
		}
		if err != windows.ERROR_BUFFER_OVERFLOW {
			return nil
		}
		first = nil
	}
	if first == nil {
		return nil
	}
	var out []string
	add := func(ip net.IP) {
		if ip != nil && !ip.IsUnspecified() && !ip.IsLoopback() {
			out = append(out, ip.String())
		}
	}
	for a := first; a != nil; a = a.Next {
		if a.OperStatus != windows.IfOperStatusUp || a.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK {
			continue
		}
		for g := a.FirstGatewayAddress; g != nil; g = g.Next {
			add(g.Address.IP())
		}
		if a.Dhcpv4Server.Sockaddr != nil {
			add(a.Dhcpv4Server.IP())
		}
		for d := a.FirstDnsServerAddress; d != nil; d = d.Next {
			add(d.Address.IP())
		}
	}
	return out
}

// ---- ancienne version (« WiFiLycee ») ----------------------------------------

func legacyDataDir() string {
	return filepath.Join(filepath.Dir(platformDataDir()), legacyName)
}

func removeLegacyAutostart() {
	if k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE); err == nil {
		k.DeleteValue(legacyName)
		k.Close()
	}
}

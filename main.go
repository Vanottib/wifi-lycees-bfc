// WiFi Lycées BFC — connexion automatique au portail WiFi (UCOPIA) des lycées
// de Bourgogne-Franche-Comté. Projet non officiel.
//
// Double-clic  : ouvre l'assistant d'installation (dans le navigateur).
// --background : mode arrière-plan (lancé automatiquement au démarrage du PC).
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	appName    = "WiFiLyceesBFC"
	portalHost = "controller.access.network"
	portalAPI  = "https://" + portalHost + "/portal_api.php"
	ctrlAddr   = "127.0.0.1:47823" // contrôle de l'instance en arrière-plan
	intervalOK = 20 * time.Second
	intervalAw = 60 * time.Second
)

type Config struct {
	Login     string `json:"login"`
	PassEnc   string `json:"password_enc"`
	Autostart bool   `json:"autostart"`
}

type Status struct {
	State   string `json:"state"` // ok, away, connecting, failed, starting
	Message string `json:"message"`
	Time    string `json:"time"`
}

func dataDir() string {
	d := platformDataDir()
	os.MkdirAll(d, 0o700)
	return d
}

func configPath() string { return filepath.Join(dataDir(), "config.json") }
func statusPath() string { return filepath.Join(dataDir(), "etat.json") }
func logPath() string    { return filepath.Join(dataDir(), "journal.log") }

func loadConfig() (*Config, string, error) {
	b, err := os.ReadFile(configPath())
	if err != nil {
		return nil, "", err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, "", err
	}
	pw, err := decryptSecret(c.PassEnc)
	if err != nil {
		return nil, "", err
	}
	return &c, pw, nil
}

func saveConfig(login, pw string, autostart bool) error {
	enc, err := encryptSecret(pw)
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(Config{login, enc, autostart}, "", "  ")
	tmp := configPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, configPath())
}

var lastLogged string

func writeStatus(state, msg string) {
	if state+msg != lastLogged && state != "connecting" { // on note chaque changement d'état
		lastLogged = state + msg
		log.Println("État :", msg)
	}
	b, _ := json.Marshal(Status{state, msg, time.Now().Format("15:04:05")})
	os.WriteFile(statusPath(), b, 0o600)
}

func readStatus() *Status {
	b, err := os.ReadFile(statusPath())
	if err != nil {
		return nil
	}
	var s Status
	if json.Unmarshal(b, &s) != nil {
		return nil
	}
	return &s
}

// journalTail renvoie les dernières lignes du journal.
func journalTail(n int) []string {
	b, err := os.ReadFile(logPath())
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

func setupLog() {
	p := logPath()
	if fi, err := os.Stat(p); err == nil && fi.Size() > 300_000 {
		os.Rename(p, p+".old")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		log.SetOutput(f)
	}
	log.SetFlags(log.Ldate | log.Ltime)
}

// ---- instance en arrière-plan ------------------------------------------------

func backgroundRunning() bool {
	c, err := net.DialTimeout("tcp", ctrlAddr, time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func stopBackground() {
	c, err := net.DialTimeout("tcp", ctrlAddr, time.Second)
	if err != nil {
		return
	}
	fmt.Fprintln(c, "quit")
	io.Copy(io.Discard, c)
	c.Close()
	for i := 0; i < 30 && backgroundRunning(); i++ {
		time.Sleep(100 * time.Millisecond)
	}
}

func runBackground() {
	setupLog()
	ln, err := net.Listen("tcp", ctrlAddr)
	if err != nil {
		return // déjà lancé
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				continue
			}
			line, _ := bufio.NewReader(c).ReadString('\n')
			if strings.TrimSpace(line) == "quit" {
				log.Println("Arrêt demandé")
				c.Close()
				os.Exit(0)
			}
			c.Close()
		}
	}()

	log.Println("Démarrage en arrière-plan")
	writeStatus("starting", "Démarrage…")
	fails := 0
	for {
		cfg, pw, err := loadConfig()
		if err != nil {
			writeStatus("failed", "Identifiants introuvables : relance l'installation.")
			time.Sleep(intervalAw)
			continue
		}
		if internetOK() {
			fails = 0
			writeStatus("ok", "Internet fonctionne.")
			time.Sleep(intervalOK)
			continue
		}
		if !atSchool() {
			writeStatus("away", "Portail du lycée introuvable : pas sur le WiFi du lycée ? En attente.")
			time.Sleep(intervalAw)
			continue
		}
		writeStatus("connecting", "Connexion au portail du lycée…")
		ok, msg := loginPortal(cfg.Login, pw)
		log.Println("Tentative de connexion :", msg)
		if ok {
			fails = 0
			writeStatus("ok", "Connecté au WiFi du lycée.")
			time.Sleep(intervalOK)
			continue
		}
		fails++
		wait := 15 * time.Second << min(fails, 6)
		if wait > 10*time.Minute {
			wait = 10 * time.Minute
		}
		writeStatus("failed", fmt.Sprintf("%s (nouvel essai dans %d s)", msg, int(wait.Seconds())))
		time.Sleep(wait)
	}
}

// ---- installation ------------------------------------------------------------

func installPath() string { return filepath.Join(dataDir(), exeName()) }

func copySelf() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	self, _ = filepath.EvalSymlinks(self)
	dst := installPath()
	if a, _ := filepath.Abs(self); strings.EqualFold(a, dst) {
		return dst, nil
	}
	in, err := os.Open(self)
	if err != nil {
		return "", err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return "", err
	}
	out.Close()
	os.Remove(dst)
	return dst, os.Rename(tmp, dst)
}

func install(login, pw string, autostart bool) error {
	stopBackground()
	exe, err := copySelf()
	if err != nil {
		return fmt.Errorf("copie du programme impossible : %v", err)
	}
	if err := saveConfig(login, pw, autostart); err != nil {
		return fmt.Errorf("enregistrement des identifiants impossible : %v", err)
	}
	if autostart {
		if err := enableAutostart(exe); err != nil {
			return fmt.Errorf("lancement automatique impossible : %v", err)
		}
	} else {
		disableAutostart()
	}
	os.Remove(statusPath())
	if err := startDetached(exe, "--background"); err != nil {
		return fmt.Errorf("démarrage impossible : %v", err)
	}
	return nil
}

func uninstall() {
	stopBackground()
	disableAutostart()
	os.Remove(configPath())
	os.Remove(statusPath())
	if self, _ := os.Executable(); !strings.EqualFold(self, installPath()) {
		os.Remove(installPath())
	}
}

const legacyName = "WiFiLycee" // nom de la première version

// migrateLegacy remplace proprement l'ancienne version « WiFiLycee » si elle est
// installée : reprend les identifiants, arrête l'ancien programme et le retire.
func migrateLegacy() {
	old := legacyDataDir()
	oldCfg := filepath.Join(old, "config.json")
	b, err := os.ReadFile(oldCfg)
	if err != nil {
		return
	}
	if _, err := os.Stat(configPath()); err != nil { // pas encore de config dans la nouvelle version
		os.WriteFile(configPath(), b, 0o600)
	}
	stopBackground() // l'ancienne version utilise le même port de contrôle
	removeLegacyAutostart()
	for i := 0; i < 10; i++ { // le .exe peut rester verrouillé un instant
		if os.RemoveAll(old) == nil {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if cfg, pw, err := loadConfig(); err == nil {
		install(cfg.Login, pw, cfg.Autostart)
	}
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--background":
			runBackground()
			return
		case "--uninstall":
			uninstall()
			fmt.Println("Désinstallé.")
			return
		}
	}
	migrateLegacy()
	runSetupUI()
}

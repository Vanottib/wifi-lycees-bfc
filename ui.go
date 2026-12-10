package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var indexHTML string

func runSetupUI() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		showError("Impossible d'ouvrir l'assistant : " + err.Error())
		return
	}
	host := ln.Addr().String()
	tb := make([]byte, 16)
	rand.Read(tb)
	token := hex.EncodeToString(tb)

	var mu sync.Mutex
	lastPing := time.Now().Add(10 * time.Minute) // délai pour que le navigateur s'ouvre
	done := make(chan struct{})
	var once sync.Once
	quit := func() { once.Do(func() { close(done) }) }

	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || r.URL.Query().Get("t") != token {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, strings.Replace(indexHTML, "__TOKEN__", token, 1))
	})
	api := func(path string, h func(w http.ResponseWriter, r *http.Request)) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" || r.Header.Get("X-Token") != token {
				http.Error(w, "interdit", 403)
				return
			}
			mu.Lock()
			lastPing = time.Now()
			mu.Unlock()
			h(w, r)
		})
	}
	api("/api/state", func(w http.ResponseWriter, r *http.Request) {
		cfg, _, err := loadConfig()
		st := map[string]any{"installed": err == nil, "running": backgroundRunning(), "status": readStatus()}
		if err == nil {
			st["login"] = cfg.Login
			st["autostart"] = cfg.Autostart
		}
		reply(w, st)
	})
	api("/api/install", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Login, Password   string
			Autostart, Accept bool
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			reply(w, map[string]any{"ok": false, "error": "requête invalide"})
			return
		}
		in.Login = strings.TrimSpace(in.Login)
		if in.Password == "" {
			if _, old, err := loadConfig(); err == nil { // garder l'ancien mot de passe
				in.Password = old
			}
		}
		if in.Login == "" || in.Password == "" || !in.Accept {
			reply(w, map[string]any{"ok": false, "error": "Remplis tous les champs et accepte les conditions."})
			return
		}
		if err := install(in.Login, in.Password, in.Autostart); err != nil {
			reply(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		reply(w, map[string]any{"ok": true})
	})
	api("/api/uninstall", func(w http.ResponseWriter, r *http.Request) {
		uninstall()
		reply(w, map[string]any{"ok": true})
	})
	api("/api/connect", func(w http.ResponseWriter, r *http.Request) {
		_, pw, err := loadConfig()
		if err != nil {
			reply(w, map[string]any{"ok": false, "lines": []string{"❌ Aucun identifiant enregistré"}})
			return
		}
		ok, msg, steps := loginPortalSteps(cfgLogin(), pw)
		if ok {
			writeStatus("ok", "Connecté au WiFi du lycée.")
		}
		log.Println("Connexion manuelle :", msg)
		reply(w, map[string]any{"ok": ok, "message": msg, "lines": steps})
	})
	api("/api/diag", func(w http.ResponseWriter, r *http.Request) {
		lines := diagnose()
		if t := journalTail(12); len(t) > 0 {
			lines = append(lines, "", "Journal :")
			lines = append(lines, t...)
		}
		reply(w, map[string]any{"lines": lines})
	})
	api("/api/ping", func(w http.ResponseWriter, r *http.Request) { reply(w, map[string]any{"ok": true}) })
	api("/api/quit", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"ok": true})
		go func() { time.Sleep(200 * time.Millisecond); os.Exit(0) }()
	})

	srv := &http.Server{Handler: hostGuard(host, mux)}
	go srv.Serve(ln)

	url := "http://" + host + "/?t=" + token
	// 1) vraie fenêtre de logiciel ; on quitte quand elle est fermée
	if openWindow(url + "&app=1") {
		srv.Close()
		os.Exit(0)
	}
	// 2) secours : navigateur
	if err := openBrowser(url); err != nil {
		showError("Ouvre cette adresse dans ton navigateur :\n" + url)
	}

	// on s'arrête quand la page est fermée (plus de signal depuis 45 s)
	tick := time.NewTicker(5 * time.Second)
	for {
		select {
		case <-done:
			time.Sleep(300 * time.Millisecond)
			srv.Close()
			os.Exit(0)
		case <-tick.C:
			mu.Lock()
			idle := time.Since(lastPing)
			mu.Unlock()
			if idle > 45*time.Second {
				quit()
			}
		}
	}
}

// hostGuard refuse les requêtes qui ne visent pas exactement notre adresse locale.
func hostGuard(host string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "interdit", 403)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func cfgLogin() string {
	if c, _, err := loadConfig(); err == nil {
		return c.Login
	}
	return ""
}

package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// DNS de secours : passerelle d'un réseau de lycée connu (sert seulement si rien d'autre ne répond).
var knownSchoolDNS = []string{"10.171.135.250"}

// ---- numéro du portail du lycée ---------------------------------------------
// Chaque lycée a son propre numéro de portail (ex. /104/portal/). Il est lu dans
// la redirection que fait le WiFi du lycée quand on n'est pas encore connecté,
// puis gardé en mémoire. 104 sert par défaut.

var (
	portalRe   = regexp.MustCompile(`https?://controller\.access\.network/(\d+)/portal`)
	portalMu   sync.Mutex
	portalID   string
	portalFile = func() string { return filepath.Join(dataDir(), "portail.txt") }
)

func portalPageURL() string {
	portalMu.Lock()
	defer portalMu.Unlock()
	if portalID == "" {
		if b, err := os.ReadFile(portalFile()); err == nil {
			if id := strings.TrimSpace(string(b)); regexp.MustCompile(`^\d+$`).MatchString(id) {
				portalID = id
			}
		}
		if portalID == "" {
			portalID = "104"
		}
	}
	return "https://" + portalHost + "/" + portalID + "/portal/"
}

// notePortal repère le numéro du portail dans une redirection ou une page.
func notePortal(s string) {
	m := portalRe.FindStringSubmatch(s)
	if m == nil {
		return
	}
	portalPageURL() // charge la valeur actuelle
	portalMu.Lock()
	defer portalMu.Unlock()
	if m[1] != portalID {
		portalID = m[1]
		os.WriteFile(portalFile(), []byte(portalID), 0o600)
		log.Println("Portail du lycée détecté : n°" + portalID)
	}
}

var checkClient = &http.Client{
	Timeout:       6 * time.Second,
	Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// internetOK : true si Internet passe (aucun portail captif n'intercepte).
func internetOK() bool {
	checks := []struct {
		url  string
		code int
		body string
	}{
		{"http://connectivitycheck.gstatic.com/generate_204", 204, ""},
		{"http://www.msftconnecttest.com/connecttest.txt", 200, "Microsoft Connect Test"},
		{"http://captive.apple.com/hotspot-detect.html", 200, "Success"},
	}
	for _, c := range checks {
		r, err := checkClient.Get(c.url)
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, 8192))
		r.Body.Close()
		notePortal(r.Header.Get("Location") + " " + string(b)) // redirection du WiFi du lycée
		if r.StatusCode == c.code && strings.Contains(string(b), c.body) {
			return true
		}
	}
	return false
}

// resolverVia interroge directement un serveur DNS précis.
func resolverVia(server string) *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		d := net.Dialer{Timeout: 3 * time.Second}
		return d.DialContext(ctx, "udp", net.JoinHostPort(server, "53"))
	}}
}

func dnsCandidates() []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range append(networkDNSCandidates(), knownSchoolDNS...) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

type portalAddr struct{ IP, Via string }

var (
	goodMu sync.Mutex
	goodIP string // dernière adresse du portail qui a répondu
)

// lookupPortal liste les adresses possibles du portail, dans l'ordre où les essayer :
//  1. la dernière adresse qui a marché ;
//  2. celles données par le DNS du réseau (passerelle, DHCP, DNS de la carte WiFi) :
//     le lycée y répond souvent par une adresse interne, seule joignable avant connexion ;
//  3. celle donnée par le DNS du PC (qui peut être 1.1.1.1, 8.8.8.8 ou un cache de la maison) ;
//  4. en dernier recours, la passerelle elle-même.
func lookupPortal() ([]portalAddr, error) {
	cands := dnsCandidates()
	type res struct {
		ips []string
		err error
	}
	results := make([]res, len(cands)+1) // dernier = DNS du PC
	var wg sync.WaitGroup
	for i, srv := range cands {
		wg.Add(1)
		go func(i int, srv string) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			ips, err := resolverVia(srv).LookupHost(ctx, portalHost)
			results[i] = res{ips, err}
		}(i, srv)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		ips, err := net.DefaultResolver.LookupHost(ctx, portalHost)
		results[len(cands)] = res{ips, err}
	}()
	wg.Wait()

	var out []portalAddr
	seen := map[string]bool{}
	add := func(ip, via string) {
		if ip != "" && !seen[ip] && net.ParseIP(ip).To4() != nil {
			seen[ip] = true
			out = append(out, portalAddr{ip, via})
		}
	}
	goodMu.Lock()
	g := goodIP
	goodMu.Unlock()
	for i, srv := range cands {
		for _, ip := range results[i].ips {
			add(ip, "DNS du réseau "+srv)
		}
	}
	for _, ip := range results[len(cands)].ips {
		add(ip, "DNS du PC")
	}
	if g != "" {
		if seen[g] { // la remettre en tête
			for i, a := range out {
				if a.IP == g {
					out = append([]portalAddr{a}, append(out[:i:i], out[i+1:]...)...)
					break
				}
			}
		} else {
			out = append([]portalAddr{{g, "dernière adresse qui a marché"}}, out...)
			seen[g] = true
		}
	}
	for _, gw := range cands {
		if ip := net.ParseIP(gw); ip != nil && ip.IsPrivate() { // jamais 8.8.8.8 & co
			add(gw, "passerelle du réseau")
		}
	}
	if len(out) == 0 {
		return nil, errors.New("adresse du portail introuvable")
	}
	return out, nil
}

// dialPortal ouvre une connexion vers le portail en essayant chaque adresse possible.
func dialPortal(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, _ := net.SplitHostPort(addr)
	if host != portalHost {
		d := &net.Dialer{Timeout: 5 * time.Second}
		return d.DialContext(ctx, network, addr)
	}
	addrs, err := lookupPortal()
	if err != nil {
		return nil, err
	}
	var last error
	for _, a := range addrs {
		d := &net.Dialer{Timeout: 3 * time.Second}
		c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(a.IP, port))
		if err == nil {
			goodMu.Lock()
			goodIP = a.IP
			goodMu.Unlock()
			return c, nil
		}
		last = fmt.Errorf("%s (%s) : %w", a.IP, a.Via, err)
	}
	return nil, last
}

// workingPortalAddr renvoie l'adresse du portail qui répond, et d'où elle vient.
func workingPortalAddr() (portalAddr, []portalAddr, error) {
	addrs, err := lookupPortal()
	if err != nil {
		return portalAddr{}, nil, err
	}
	var last error
	for _, a := range addrs {
		c, err := net.DialTimeout("tcp", net.JoinHostPort(a.IP, "443"), 3*time.Second)
		if err == nil {
			c.Close()
			goodMu.Lock()
			goodIP = a.IP
			goodMu.Unlock()
			return a, addrs, nil
		}
		last = err
	}
	return portalAddr{}, addrs, last
}

// atSchool : true si le serveur du portail répond (on est sur le WiFi du lycée).
func atSchool() bool {
	c, err := dialPortal(context.Background(), "tcp", net.JoinHostPort(portalHost, "443"))
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func portalClient() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{
		Timeout: 15 * time.Second,
		Jar:     jar,
		Transport: &http.Transport{Proxy: nil, DialContext: dialPortal,
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}},
	}
}

// explainErr traduit les erreurs réseau courantes en français.
func explainErr(err error) string {
	var ce *tls.CertificateVerificationError
	var ue x509.UnknownAuthorityError
	var he x509.HostnameError
	var ie x509.CertificateInvalidError
	switch {
	case errors.As(err, &ie) && ie.Reason == x509.Expired:
		return "certificat refusé : vérifie que la DATE et l'HEURE du PC sont justes"
	case errors.As(err, &ce), errors.As(err, &ue), errors.As(err, &he), errors.As(err, &ie):
		return "certificat refusé (heure du PC fausse, ou antivirus qui analyse les connexions HTTPS)"
	case strings.Contains(strings.ToLower(err.Error()), "timeout") || strings.Contains(err.Error(), "deadline exceeded"):
		return "pas de réponse à temps (réseau bloqué ou très lent)"
	case strings.Contains(err.Error(), "introuvable"):
		return err.Error()
	case strings.Contains(strings.ToLower(err.Error()), "forbidden by its access permissions"),
		strings.Contains(err.Error(), "actively refused"):
		return "connexion bloquée (pare-feu ou antivirus ?)"
	}
	return err.Error()
}

const ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) WiFiLyceesBFC/1.2"

// loginPortal envoie identifiant + mot de passe au portail UCOPIA.
func loginPortal(login, pw string) (bool, string) {
	ok, msg, _ := loginPortalSteps(login, pw)
	return ok, msg
}

// loginPortalSteps fait une vraie tentative de connexion et note chaque étape.
func loginPortalSteps(login, pw string) (ok bool, msg string, steps []string) {
	t0 := time.Now()
	step := func(f string, a ...any) { steps = append(steps, fmt.Sprintf(f, a...)) }
	defer func() { step("⏱ Durée : %.1f s", time.Since(t0).Seconds()) }()

	// 1. trouver le portail
	a, all, err := workingPortalAddr()
	if err != nil {
		var list []string
		for _, x := range all {
			list = append(list, x.IP+" ("+x.Via+")")
		}
		if len(list) == 0 {
			step("❌ Portail introuvable : tu n'es pas sur le WiFi du lycée ?")
		} else {
			step("❌ Aucune adresse du portail ne répond : %s", strings.Join(list, ", "))
		}
		return false, "portail du lycée injoignable", steps
	}
	step("✅ Portail joignable : %s (%s)", a.IP, a.Via)

	// 2. ouvrir la page (cookie de session)
	cl := portalClient()
	req, _ := http.NewRequest("GET", portalPageURL(), nil)
	req.Header.Set("User-Agent", ua)
	if r, err := cl.Do(req); err != nil {
		step("⚠️ Page de connexion : %s", explainErr(err))
	} else {
		io.Copy(io.Discard, r.Body)
		r.Body.Close()
		step("✅ Page de connexion ouverte (réponse %d)", r.StatusCode)
	}

	// 3. envoyer identifiant + mot de passe + conditions acceptées
	form := url.Values{
		"action":        {"authenticate"},
		"login":         {login},
		"password":      {pw},
		"policy_accept": {"true"}, // la case des conditions d'utilisation
		"from_ajax":     {"true"},
		"wispr_mode":    {"false"},
	}
	req, _ = http.NewRequest("POST", portalAPI, strings.NewReader(form.Encode()))
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Referer", portalPageURL())
	req.Header.Set("Origin", "https://"+portalHost)
	r, err := cl.Do(req)
	if err != nil {
		step("❌ Envoi des identifiants : %s", explainErr(err))
		return false, "portail injoignable : " + explainErr(err), steps
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	r.Body.Close()
	if r.StatusCode >= 400 {
		step("❌ Le portail a répondu %d : %s", r.StatusCode, short(string(body)))
		return false, fmt.Sprintf("le portail a répondu %d", r.StatusCode), steps
	}
	var js map[string]any
	if json.Unmarshal(body, &js) == nil {
		if e, has := js["error"]; has && e != nil && e != false && e != "" {
			m := fmt.Sprint(e)
			if mm, isMap := e.(map[string]any); isMap {
				if s, okS := mm["message"].(string); okS && s != "" {
					m = s
				} else if c, okC := mm["code"]; okC {
					m = "code " + fmt.Sprint(c)
				}
			}
			step("❌ Le portail refuse : %s", m)
			return false, "refusé par le portail : " + m, steps
		}
		step("✅ Identifiants envoyés, le portail a accepté")
	} else {
		step("⚠️ Réponse inattendue du portail : %s", short(string(body)))
	}

	// 4. vérifier qu'Internet passe
	for i := 0; i < 3; i++ {
		time.Sleep(time.Duration(1+i) * time.Second)
		if internetOK() {
			step("✅ Internet fonctionne")
			return true, "connecté", steps
		}
	}
	step("❌ Internet ne passe toujours pas (réponse du portail : %s)", short(string(body)))
	return false, "le portail a répondu mais Internet ne passe pas encore", steps
}

func short(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 160 {
		s = s[:160] + "…"
	}
	return s
}

// diagnose teste chaque étape et renvoie un rapport lisible.
func diagnose() []string {
	var out []string
	add := func(f string, a ...any) { out = append(out, fmt.Sprintf(f, a...)) }
	add("Date et heure du PC : %s", time.Now().Format("02/01/2006 15:04"))
	add("Portail utilisé : %s", portalPageURL())
	if internetOK() {
		add("✅ Internet fonctionne déjà")
	} else {
		add("❌ Internet bloqué (normal si pas encore connecté au portail)")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	ips, err := net.DefaultResolver.LookupHost(ctx, portalHost)
	cancel()
	if err == nil {
		add("✅ Adresse du portail (DNS du PC) : %s", strings.Join(ips, ", "))
	} else {
		add("❌ Adresse du portail (DNS du PC) : introuvable")
	}
	for _, s := range dnsCandidates() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		ips, err := resolverVia(s).LookupHost(ctx, portalHost)
		cancel()
		if err == nil {
			add("✅ Adresse du portail (DNS du réseau %s) : %s", s, strings.Join(ips, ", "))
		} else {
			add("➖ DNS du réseau %s : pas de réponse", s)
		}
	}

	if a, all, err := workingPortalAddr(); err != nil {
		var list []string
		for _, x := range all {
			list = append(list, x.IP)
		}
		add("❌ Connexion au portail : aucune adresse ne répond (%s)", strings.Join(list, ", "))
	} else {
		add("✅ Connexion au portail : %s (%s)", a.IP, a.Via)
		req, _ := http.NewRequest("GET", portalPageURL(), nil)
		req.Header.Set("User-Agent", ua)
		if r, err := portalClient().Do(req); err != nil {
			add("❌ Page du portail (HTTPS) : %s", explainErr(err))
		} else {
			r.Body.Close()
			add("✅ Page du portail (HTTPS) : réponse %d", r.StatusCode)
		}
	}

	if cfg, _, err := loadConfig(); err != nil {
		add("❌ Identifiants : non enregistrés ou illisibles")
	} else {
		add("✅ Identifiants enregistrés pour : %s", cfg.Login)
	}
	if backgroundRunning() {
		add("✅ Programme en arrière-plan : actif")
	} else {
		add("❌ Programme en arrière-plan : arrêté")
	}
	if s := readStatus(); s != nil {
		add("Dernier état (%s) : %s", s.Time, s.Message)
	}
	return out
}

// QRZ Viewer: kleines Programm zur Anzeige von QRZ.com-Daten.
// Die Oberfläche läuft in einem eigenen Edge-Fenster, die Daten liefert
// ein Mini-Server, der nur auf diesem PC (127.0.0.1) erreichbar ist.
package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFiles embed.FS

type config struct {
	Username string   `json:"username"`
	Password string   `json:"password"` // mit Windows DPAPI verschlüsselt
	Locator  string   `json:"locator"`
	History  []string `json:"history"`
	Theme    string   `json:"theme"` // system, light, dark

	UDPEnabled bool   `json:"udpEnabled"`
	UDPAddr    string `json:"udpAddr"`
	UDPPort    int    `json:"udpPort"`

	FwdEnabled bool   `json:"fwdEnabled"`
	FwdAddr    string `json:"fwdAddr"`
	FwdPort    int    `json:"fwdPort"`

	MQTTEnabled bool   `json:"mqttEnabled"`
	MQTTHost    string `json:"mqttHost"`
	MQTTPort    int    `json:"mqttPort"`
	MQTTTLS     bool   `json:"mqttTLS"`
	MQTTUser    string `json:"mqttUser"`
	MQTTPass    string `json:"mqttPass"` // mit Windows DPAPI verschlüsselt
	MQTTTopic   string `json:"mqttTopic"`

	UpdateRepo    string `json:"updateRepo"`
	UpdateOnStart bool   `json:"updateOnStart"`
}

func defaultConfig() config {
	return config{Theme: "system", UDPAddr: "127.0.0.1", UDPPort: 2333,
		FwdAddr: "127.0.0.1", FwdPort: 2334, MQTTPort: 1883, MQTTTopic: "qrzviewer/qso",
		UpdateRepo: defaultRepo, UpdateOnStart: true}
}

type app struct {
	mu      sync.Mutex
	cfg     config
	cfgPath string
	qrz     *qrzClient
	token   string
	host    string

	tileBase  string
	tileDir   string
	tileSlots chan struct{}

	subs     map[chan []byte]bool // offene Programmfenster
	lastGone time.Time

	udp    *udpListener
	bnetza *bnetzaClient

	updateAPI string
	mqttQueue chan qsoInfo

	lookupMu sync.Mutex
	lookups  map[string]cachedLookup
}

var (
	reCall    = regexp.MustCompile(`^[A-Z0-9/-]{3,20}$`)
	reLocator = regexp.MustCompile(`^[A-R]{2}[0-9]{2}([A-X]{2}([0-9]{2})?)?$`)
	reHost    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,253}$`)
)

func (a *app) load() error {
	b, err := os.ReadFile(a.cfgPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	err = json.Unmarshal(b, &a.cfg)
	if a.cfg.UpdateRepo == "" {
		a.cfg.UpdateRepo = defaultRepo
	}
	return err
}

// save muss mit gehaltenem Mutex aufgerufen werden.
func (a *app) save() error {
	if err := os.MkdirAll(filepath.Dir(a.cfgPath), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(a.cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := a.cfgPath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, a.cfgPath)
}

func (a *app) applyCredentials() error {
	a.mu.Lock()
	user, enc := a.cfg.Username, a.cfg.Password
	a.mu.Unlock()
	pass := ""
	if enc != "" {
		raw, err := base64.StdEncoding.DecodeString(enc)
		if err == nil {
			raw, err = unprotect(raw)
		}
		if err != nil {
			return errors.New("Das gespeicherte Passwort kann nicht entschlüsselt werden. Bitte neu eingeben.")
		}
		pass = string(raw)
	}
	a.qrz.setCredentials(user, pass)
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (a *app) publicSettings() map[string]any {
	ips := ownIPs()
	a.mu.Lock()
	defer a.mu.Unlock()
	h := a.cfg.History
	if h == nil {
		h = []string{}
	}
	return map[string]any{
		"fwdEnabled": a.cfg.FwdEnabled, "fwdAddr": a.cfg.FwdAddr, "fwdPort": a.cfg.FwdPort,
		"mqttEnabled": a.cfg.MQTTEnabled, "mqttHost": a.cfg.MQTTHost, "mqttPort": a.cfg.MQTTPort, "mqttTLS": a.cfg.MQTTTLS,
		"mqttUser": a.cfg.MQTTUser, "mqttHasPassword": a.cfg.MQTTPass != "", "mqttTopic": a.cfg.MQTTTopic,
		"updateRepo": a.cfg.UpdateRepo, "updateOnStart": a.cfg.UpdateOnStart, "ips": ips,
		"username": a.cfg.Username, "hasPassword": a.cfg.Password != "",
		"locator": a.cfg.Locator, "history": h, "version": appVersion,
		"theme": a.cfg.Theme, "udpEnabled": a.cfg.UDPEnabled, "udpAddr": a.cfg.UDPAddr, "udpPort": a.cfg.UDPPort,
	}
}

func (a *app) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, 200, a.publicSettings())
		return
	}
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"` // leer = unverändert
		Locator  string `json:"locator"`
		Delete   bool   `json:"delete"`
		Theme    string `json:"theme"`
		UDPAddr  string `json:"udpAddr"`
		UDPPort  int    `json:"udpPort"`

		FwdEnabled bool   `json:"fwdEnabled"`
		FwdAddr    string `json:"fwdAddr"`
		FwdPort    int    `json:"fwdPort"`

		MQTTEnabled  bool   `json:"mqttEnabled"`
		MQTTHost     string `json:"mqttHost"`
		MQTTPort     int    `json:"mqttPort"`
		MQTTTLS      bool   `json:"mqttTLS"`
		MQTTUser     string `json:"mqttUser"`
		MQTTPassword string `json:"mqttPassword"` // leer = unverändert
		MQTTTopic    string `json:"mqttTopic"`

		UpdateRepo    string `json:"updateRepo"`
		UpdateOnStart bool   `json:"updateOnStart"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&in) != nil {
		fail(w, 400, "Ungültige Eingabe")
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	in.Locator = strings.ToUpper(strings.TrimSpace(in.Locator))
	if in.Locator != "" && !reLocator.MatchString(in.Locator) {
		fail(w, 400, "Der Locator ist ungültig (Beispiel: JO31LK).")
		return
	}
	if !validTheme(in.Theme) {
		in.Theme = "system"
	}
	in.UDPAddr = strings.TrimSpace(in.UDPAddr)
	if ip := net.ParseIP(in.UDPAddr); ip == nil || ip.To4() == nil {
		fail(w, 400, "Die UDP-Adresse ist ungültig (Beispiele: 127.0.0.1, 0.0.0.0, 224.0.0.1).")
		return
	}
	if in.UDPPort < 1 || in.UDPPort > 65535 {
		fail(w, 400, "Der UDP-Port muss zwischen 1 und 65535 liegen.")
		return
	}
	in.FwdAddr = strings.TrimSpace(in.FwdAddr)
	if in.FwdEnabled {
		ip := net.ParseIP(in.FwdAddr).To4()
		if ip == nil || ip.IsUnspecified() {
			fail(w, 400, "Die Adresse der UDP-Weiterleitung ist ungültig (Beispiel: 192.168.1.20).")
			return
		}
		if in.FwdPort < 1 || in.FwdPort > 65535 {
			fail(w, 400, "Der Port der UDP-Weiterleitung muss zwischen 1 und 65535 liegen.")
			return
		}
		if forwardLoops(in.UDPAddr, in.UDPPort, ip, in.FwdPort) {
			fail(w, 400, "Die Weiterleitung zeigt auf den eigenen Empfang. Bitte einen anderen Port wählen.")
			return
		}
	}
	in.MQTTHost, in.MQTTUser, in.MQTTTopic = strings.TrimSpace(in.MQTTHost), strings.TrimSpace(in.MQTTUser), strings.TrimSpace(in.MQTTTopic)
	if in.MQTTTopic == "" {
		in.MQTTTopic = "qrzviewer/qso"
	}
	if in.MQTTPort == 0 {
		in.MQTTPort = 1883
	}
	if in.MQTTEnabled && !reHost.MatchString(in.MQTTHost) {
		fail(w, 400, "Bitte als MQTT-Server nur den Namen oder die IP-Adresse eintragen.")
		return
	}
	if in.MQTTPort < 1 || in.MQTTPort > 65535 {
		fail(w, 400, "Der MQTT-Port muss zwischen 1 und 65535 liegen.")
		return
	}
	if len(in.MQTTTopic) > 200 || strings.ContainsAny(in.MQTTTopic, "+#\x00") {
		fail(w, 400, "Das MQTT-Topic darf weder + noch # enthalten.")
		return
	}
	if len(in.MQTTUser) > 200 || len(in.MQTTPassword) > 500 {
		fail(w, 400, "MQTT-Benutzername oder -Passwort ist zu lang.")
		return
	}
	in.UpdateRepo = cleanRepo(in.UpdateRepo)
	if in.UpdateRepo != "" && !reRepo.MatchString(in.UpdateRepo) {
		fail(w, 400, "Das GitHub-Repository bitte in der Form name/projekt eintragen.")
		return
	}
	mqttEnc := ""
	if in.MQTTPassword != "" {
		p, err := protect([]byte(in.MQTTPassword))
		if err != nil {
			fail(w, 500, "Passwort konnte nicht verschlüsselt werden: "+err.Error())
			return
		}
		mqttEnc = base64.StdEncoding.EncodeToString(p)
	}
	enc := ""
	if in.Password != "" && !in.Delete {
		p, err := protect([]byte(in.Password))
		if err != nil {
			fail(w, 500, "Passwort konnte nicht verschlüsselt werden: "+err.Error())
			return
		}
		enc = base64.StdEncoding.EncodeToString(p)
	}
	a.mu.Lock()
	if in.Delete {
		a.cfg.Username, a.cfg.Password = "", ""
	} else {
		// Neuer Benutzer ohne neues Passwort: altes Passwort nicht weiterverwenden.
		if !strings.EqualFold(in.Username, a.cfg.Username) {
			a.cfg.Password = ""
		}
		a.cfg.Username = in.Username
		if enc != "" {
			a.cfg.Password = enc
		}
	}
	a.cfg.Locator = in.Locator
	// Neuer MQTT-Benutzer oder Server ohne neues Passwort: altes nicht weiterverwenden.
	if in.MQTTUser != a.cfg.MQTTUser || in.MQTTHost != a.cfg.MQTTHost {
		a.cfg.MQTTPass = ""
	}
	if mqttEnc != "" {
		a.cfg.MQTTPass = mqttEnc
	}
	a.cfg.FwdEnabled, a.cfg.FwdAddr, a.cfg.FwdPort = in.FwdEnabled, in.FwdAddr, in.FwdPort
	a.cfg.MQTTEnabled, a.cfg.MQTTHost, a.cfg.MQTTPort, a.cfg.MQTTTLS = in.MQTTEnabled, in.MQTTHost, in.MQTTPort, in.MQTTTLS
	a.cfg.MQTTUser, a.cfg.MQTTTopic = in.MQTTUser, in.MQTTTopic
	if in.UpdateRepo == "" {
		in.UpdateRepo = defaultRepo
	}
	a.cfg.UpdateRepo, a.cfg.UpdateOnStart = in.UpdateRepo, in.UpdateOnStart
	a.cfg.Theme, a.cfg.UDPAddr, a.cfg.UDPPort = in.Theme, in.UDPAddr, in.UDPPort
	udpOn := a.cfg.UDPEnabled
	err := a.save()
	a.mu.Unlock()
	if err != nil {
		fail(w, 500, "Einstellungen konnten nicht gespeichert werden: "+err.Error())
		return
	}
	a.udp.forward.configure(in.FwdEnabled, in.FwdAddr, in.FwdPort)
	a.udp.configure(udpOn, in.UDPAddr, in.UDPPort)
	if err := a.applyCredentials(); err != nil {
		fail(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, a.publicSettings())
}

func (a *app) handleTest(w http.ResponseWriter, r *http.Request) {
	if err := a.applyCredentials(); err != nil {
		fail(w, 400, err.Error())
		return
	}
	s, err := a.qrz.Test()
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"session": s})
}

// baseCall liefert bei Rufzeichen wie EA8/DL1ABC/P den eigentlichen Kern.
func baseCall(call string) string {
	best := ""
	for _, p := range strings.Split(call, "/") {
		if len(p) > len(best) {
			best = p
		}
	}
	return best
}

func (a *app) handleLookup(w http.ResponseWriter, r *http.Request) {
	call := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("call")))
	if !reCall.MatchString(call) {
		fail(w, 400, "Bitte ein gültiges Rufzeichen eingeben.")
		return
	}
	if err := a.applyCredentials(); err != nil {
		fail(w, 400, err.Error())
		return
	}
	notes := []string{}
	data, session, err := a.lookup(call)
	if errors.Is(err, errNotFound) {
		if b := baseCall(call); b != call && reCall.MatchString(b) {
			data, session, err = a.lookup(b)
			if err == nil {
				notes = append(notes, fmt.Sprintf("%s ist nicht eingetragen. Angezeigt wird %s.", call, b))
			}
		}
	}
	if errors.Is(err, errNotFound) {
		fail(w, 404, call+" wurde bei QRZ.com nicht gefunden.")
		return
	}
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	if m := session["Message"]; m != "" {
		notes = append(notes, "Hinweis von QRZ.com: "+m)
	}
	if strings.EqualFold(session["SubExp"], "non-subscriber") {
		notes = append(notes, "Dein QRZ-Konto hat kein XML-Abonnement. QRZ liefert deshalb nur einen Teil der Daten.")
	}
	if e := session["Error"]; e != "" {
		notes = append(notes, "QRZ.com meldet: "+e)
	}

	bio, bioErr := "", ""
	if n, _ := strconv.Atoi(data["bio"]); n > 0 || strings.Contains(data["bio"], "http") {
		bio, err = a.qrz.Bio(data["call"])
		if err != nil {
			bioErr = err.Error()
		}
	}

	h := a.addHistory(data["call"])

	writeJSON(w, 200, map[string]any{
		"data": data, "session": session, "notes": notes, "history": h,
		"bio": bioDocument(bio), "bioError": bioErr,
	})
}

type cachedLookup struct {
	data map[string]string
	at   time.Time
}

// lookup fragt QRZ.com ab und merkt sich die Antwort für die MQTT-Entfernung.
func (a *app) lookup(call string) (map[string]string, map[string]string, error) {
	data, session, err := a.qrz.Lookup(call)
	if err == nil {
		a.lookupMu.Lock()
		if len(a.lookups) > 200 {
			a.lookups = map[string]cachedLookup{}
		}
		a.lookups[call] = cachedLookup{data, time.Now()}
		a.lookupMu.Unlock()
	}
	return data, session, err
}

// stationData liefert die QRZ-Daten zum Rufzeichen oder nil.
func (a *app) stationData(call string) map[string]string {
	for _, c := range []string{call, baseCall(call)} {
		a.lookupMu.Lock()
		e, ok := a.lookups[c]
		a.lookupMu.Unlock()
		if ok && time.Since(e.at) < 10*time.Minute {
			return e.data
		}
		if a.applyCredentials() != nil {
			return nil
		}
		data, _, err := a.lookup(c)
		if err == nil {
			return data
		}
		if !errors.Is(err, errNotFound) || c == baseCall(call) {
			return nil
		}
	}
	return nil
}

func (a *app) mqttSettings() (mqttConfig, bool, error) {
	a.mu.Lock()
	c := a.cfg
	a.mu.Unlock()
	m := mqttConfig{Host: c.MQTTHost, Port: c.MQTTPort, TLS: c.MQTTTLS, User: c.MQTTUser, Topic: c.MQTTTopic}
	if c.MQTTPass != "" {
		raw, err := base64.StdEncoding.DecodeString(c.MQTTPass)
		if err == nil {
			raw, err = unprotect(raw)
		}
		if err != nil {
			return m, c.MQTTEnabled, errors.New("Das MQTT-Passwort kann nicht entschlüsselt werden. Bitte neu eingeben.")
		}
		m.Pass = string(raw)
	}
	return m, c.MQTTEnabled, nil
}

// mqttWorker sendet die QSOs nacheinander in der Reihenfolge des Empfangs.
func (a *app) mqttWorker() {
	for q := range a.mqttQueue {
		cfg, on, err := a.mqttSettings()
		if !on {
			continue
		}
		if err == nil {
			a.mu.Lock()
			own := a.cfg.Locator
			a.mu.Unlock()
			d := stationDistance(own, q.Grid, func() map[string]string { return a.stationData(q.Call) })
			err = mqttPublish(cfg, cfg.Topic, buildMessage(q, d))
		}
		if err != nil {
			a.publish(map[string]any{"type": "info", "error": true, "text": err.Error()})
		} else {
			a.publish(map[string]any{"type": "info", "text": "MQTT: " + q.Call + " gesendet"})
		}
	}
}

func (a *app) queueMQTT(q qsoInfo) {
	select {
	case a.mqttQueue <- q:
	default: // Server hängt: ältere Meldungen haben Vorrang
	}
}

// handleMQTTTest sendet eine Probe an "<topic>/test", damit angeschlossene
// Geräte nicht versehentlich schalten.
func (a *app) handleMQTTTest(w http.ResponseWriter, r *http.Request) {
	cfg, _, err := a.mqttSettings()
	if err == nil {
		d := 0
		err = mqttPublish(cfg, cfg.Topic+"/test", buildMessage(qsoInfo{Call: "TEST", FreqHz: 14074000, Mode: "FT8"}, &d))
	}
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"topic": cfg.Topic + "/test"})
}

func (a *app) handleUpdate(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	repo := a.cfg.UpdateRepo
	a.mu.Unlock()
	res, err := checkUpdate(a.updateAPI, repo)
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, res)
}

// addHistory setzt das Rufzeichen an den Anfang des Verlaufs.
func (a *app) addHistory(call string) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	h := []string{strings.ToUpper(call)}
	for _, c := range a.cfg.History {
		if c != h[0] && len(h) < 12 {
			h = append(h, c)
		}
	}
	a.cfg.History = h
	_ = a.save() // Verlauf ist nebensächlich
	return h
}

func (a *app) handleClearHistory(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	old := a.cfg.History
	a.cfg.History = nil
	err := a.save()
	if err != nil {
		a.cfg.History = old
	}
	a.mu.Unlock()
	if err != nil {
		fail(w, 500, "Verlauf konnte nicht gelöscht werden: "+err.Error())
		return
	}
	writeJSON(w, 200, a.publicSettings())
}

// handleTile holt Kartenkacheln von OpenStreetMap mit eindeutiger Kennung
// und hält sie sieben Tage im Zwischenspeicher (Nutzungsrichtlinie von OSM).
func (a *app) handleTile(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/tile/"), ".png"), "/")
	if len(parts) != 3 {
		http.NotFound(w, r)
		return
	}
	var n [3]int
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 {
			http.NotFound(w, r)
			return
		}
		n[i] = v
	}
	z, x, y := n[0], n[1], n[2]
	if z > 18 || x >= 1<<z || y >= 1<<z {
		http.NotFound(w, r)
		return
	}
	send := func(b []byte) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, max-age=604800")
		w.Write(b)
	}
	file := filepath.Join(a.tileDir, fmt.Sprintf("%d_%d_%d.png", z, x, y))
	cached, cacheErr := os.ReadFile(file)
	if st, err := os.Stat(file); cacheErr == nil && err == nil && time.Since(st.ModTime()) < 7*24*time.Hour {
		send(cached)
		return
	}
	a.tileSlots <- struct{}{}
	defer func() { <-a.tileSlots }()
	req, _ := http.NewRequestWithContext(r.Context(), "GET", fmt.Sprintf("%s/%d/%d/%d.png", a.tileBase, z, x, y), nil)
	req.Header.Set("User-Agent", "OVQRZViewer/"+appVersion+" (Windows desktop callsign viewer)")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == 200 {
			b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			if err == nil {
				if os.MkdirAll(a.tileDir, 0o700) == nil {
					_ = os.WriteFile(file, b, 0o600)
				}
				send(b)
				return
			}
		}
	}
	if cacheErr == nil {
		send(cached)
		return
	}
	http.Error(w, "Kachel nicht verfügbar", http.StatusBadGateway)
}

// publish schickt ein Ereignis an alle offenen Fenster.
func (a *app) publish(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for ch := range a.subs {
		select {
		case ch <- b:
		default: // Fenster reagiert nicht: Ereignis verwerfen
		}
	}
}

// handleAlive hält eine Verbindung offen, solange das Fenster existiert, und
// überträgt darüber die UDP-Ereignisse.
func (a *app) handleAlive(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	ch := make(chan []byte, 16)
	a.mu.Lock()
	a.subs[ch] = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.subs, ch)
		a.lastGone = time.Now()
		a.mu.Unlock()
	}()
	first, _ := json.Marshal(a.udp.status())
	fmt.Fprintf(w, "retry: 1000\ndata: %s\n\n", first)
	f.Flush()
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		var err error
		select {
		case <-r.Context().Done():
			return
		case b := <-ch:
			_, err = fmt.Fprintf(w, "data: %s\n\n", b)
		case <-t.C:
			_, err = fmt.Fprint(w, ": ping\n\n")
		}
		if err != nil {
			return
		}
		f.Flush()
	}
}

// handleUDP schaltet die Autosuche ein oder aus.
func (a *app) handleUDP(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&in) != nil {
		fail(w, 400, "Ungültige Eingabe")
		return
	}
	a.mu.Lock()
	a.cfg.UDPEnabled = in.Enabled
	addr, port := a.cfg.UDPAddr, a.cfg.UDPPort
	err := a.save()
	a.mu.Unlock()
	a.udp.configure(in.Enabled, addr, port)
	if err != nil {
		fail(w, 500, "Einstellung konnte nicht gespeichert werden: "+err.Error())
		return
	}
	writeJSON(w, 200, a.publicSettings())
}

func (a *app) cookieName() string {
	_, port, _ := net.SplitHostPort(a.host)
	return "qrzv" + port
}

func (a *app) equalToken(s string) bool {
	return subtle.ConstantTimeCompare([]byte(s), []byte(a.token)) == 1
}

// guard lässt nur das eigene Programmfenster an den Server.
func (a *app) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.host {
			http.Error(w, "verboten", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; connect-src 'self'; "+
			"style-src 'self' 'unsafe-inline' http: https:; img-src 'self' data: http: https:; "+
			"font-src data: http: https:; frame-src 'self'; frame-ancestors 'none'; base-uri 'self' https://www.qrz.com")
		if t := r.URL.Query().Get("t"); r.URL.Path == "/" && t != "" && a.equalToken(t) {
			http.SetCookie(w, &http.Cookie{Name: a.cookieName(), Value: a.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		c, err := r.Cookie(a.cookieName())
		if err != nil || !a.equalToken(c.Value) {
			http.Error(w, "Bitte das Programm QRZViewer neu starten.", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Header.Get("Origin") != "http://"+a.host {
			http.Error(w, "verboten", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	web, _ := fs.Sub(webFiles, "web")
	mux.Handle("/", http.FileServerFS(web))
	mux.HandleFunc("/api/settings", a.handleSettings)
	mux.HandleFunc("POST /api/test", a.handleTest)
	mux.HandleFunc("GET /api/lookup", a.handleLookup)
	mux.HandleFunc("GET /api/alive", a.handleAlive)
	mux.HandleFunc("POST /api/udp", a.handleUDP)
	mux.HandleFunc("POST /api/history/clear", a.handleClearHistory)
	mux.HandleFunc("GET /api/bnetza", a.handleBNetzA)
	mux.HandleFunc("GET /api/wildcard", a.handleWildcard)
	mux.HandleFunc("GET /bnetza", a.handleBNetzAPage)
	mux.HandleFunc("GET /tile/", a.handleTile)
	mux.HandleFunc("POST /api/mqtt/test", a.handleMQTTTest)
	mux.HandleFunc("GET /api/update", a.handleUpdate)
	return a.guard(mux)
}

func (a *app) watchWindow() {
	start := time.Now()
	for range time.Tick(time.Second) {
		a.mu.Lock()
		n, gone := len(a.subs), a.lastGone
		a.mu.Unlock()
		if n > 0 {
			continue
		}
		if gone.IsZero() && time.Since(start) > 3*time.Minute {
			os.Exit(0)
		}
		if !gone.IsZero() && time.Since(gone) > 15*time.Second {
			os.Exit(0)
		}
	}
}

func main() {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		showError("Benutzerverzeichnis nicht gefunden: " + err.Error())
		os.Exit(1)
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = os.TempDir()
	}
	endpoint, tiles := endpoints()
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		showError(err.Error())
		os.Exit(1)
	}
	a := &app{
		cfgPath: filepath.Join(cfgDir, "QRZViewer", "config.json"),
		qrz:     newQRZClient(endpoint), token: hex.EncodeToString(b),
		tileBase: tiles, tileDir: filepath.Join(cacheDir, "QRZViewer", "tiles"),
		tileSlots: make(chan struct{}, 2),
		cfg:       defaultConfig(), subs: map[chan []byte]bool{},
		updateAPI: updateAPIBase(), mqttQueue: make(chan qsoInfo, 32), lookups: map[string]cachedLookup{},
	}
	a.udp = newUDPListener(a.publish)
	a.udp.onQSO = a.queueMQTT
	go a.mqttWorker()
	a.bnetza = newBNetzAClient(bnetzaURL())
	a.bnetza.dump = filepath.Join(cacheDir, "QRZViewer", "bnetza-antwort.html")
	if err := a.load(); err != nil {
		showError("Die Einstellungsdatei ist beschädigt und wird beim nächsten Speichern ersetzt:\n" + a.cfgPath)
		a.cfg = defaultConfig()
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		showError("Das Programm konnte nicht starten: " + err.Error())
		os.Exit(1)
	}
	a.host = ln.Addr().String()
	a.udp.forward.configure(a.cfg.FwdEnabled, a.cfg.FwdAddr, a.cfg.FwdPort)
	a.udp.configure(a.cfg.UDPEnabled, a.cfg.UDPAddr, a.cfg.UDPPort)
	go a.watchWindow()
	go openWindow("http://" + a.host + "/?t=" + a.token)
	if err := http.Serve(ln, a.routes()); err != nil {
		showError(err.Error())
		os.Exit(1)
	}
}

// validTheme: erlaubte Designs außer "system".
func validTheme(t string) bool {
	switch t {
	case "light", "dark", "neono", "startrek", "gamer":
		return true
	}
	return false
}

// UDP-Weiterleitung, MQTT, eigene IP-Adressen und Updateprüfung.
package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- eigene IP-Adressen ----------

type localIP struct {
	IP   string `json:"ip"`
	Name string `json:"name"`
}

// ownIPs liefert die IPv4-Adressen aller aktiven Netzwerkadapter.
func ownIPs() []localIP {
	out := []localIP{}
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				if ip := n.IP.To4(); ip != nil && !ip.IsLinkLocalUnicast() {
					out = append(out, localIP{ip.String(), i.Name})
				}
			}
		}
	}
	return out
}

// ---------- UDP-Weiterleitung ----------

// forwardLoops meldet Ziele, bei denen das Programm seine eigenen Pakete
// wieder empfangen würde.
func forwardLoops(listenAddr string, listenPort int, target net.IP, port int) bool {
	if port != listenPort {
		return false
	}
	if target.IsLoopback() || target.IsUnspecified() || target.String() == listenAddr || target[len(target)-1] == 255 {
		return true
	}
	for _, o := range ownIPs() {
		if o.IP == target.String() {
			return true
		}
	}
	return false
}

type forwarder struct {
	mu     sync.Mutex
	conn   *net.UDPConn
	target *net.UDPAddr
}

func (f *forwarder) configure(enabled bool, addr string, port int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.target = nil
	ip := net.ParseIP(addr).To4()
	if !enabled || ip == nil || port < 1 || port > 65535 {
		return
	}
	if f.conn == nil {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{})
		if err != nil {
			return
		}
		f.conn = c
	}
	f.target = &net.UDPAddr{IP: ip, Port: port}
}

// send leitet ein Paket unverändert weiter.
func (f *forwarder) send(b []byte, from *net.UDPAddr) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.target == nil {
		return nil
	}
	// Schutz vor Schleifen: eigene weitergeleitete Pakete nicht erneut senden.
	if from != nil && from.Port == f.conn.LocalAddr().(*net.UDPAddr).Port {
		if from.IP.IsLoopback() {
			return nil
		}
		for _, o := range ownIPs() {
			if o.IP == from.IP.String() {
				return nil
			}
		}
	}
	_, err := f.conn.WriteToUDP(b, f.target)
	return err
}

// ---------- MQTT 3.1.1 (nur Senden, QoS 0) ----------

type mqttConfig struct {
	Host, User, Pass, Topic string
	Port                    int
	TLS                     bool
}

func mqttString(s string) []byte {
	return append([]byte{byte(len(s) >> 8), byte(len(s))}, s...)
}

func mqttPacket(kind byte, body []byte) []byte {
	out := []byte{kind}
	n := len(body)
	for {
		d := byte(n % 128)
		n /= 128
		if n > 0 {
			d |= 128
		}
		out = append(out, d)
		if n == 0 {
			break
		}
	}
	return append(out, body...)
}

func mqttPublish(c mqttConfig, topic string, payload []byte) error {
	if c.Host == "" {
		return errors.New("kein MQTT-Server eingetragen")
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	d := &net.Dialer{Timeout: 6 * time.Second}
	var conn net.Conn
	var err error
	if c.TLS {
		conn, err = tls.DialWithDialer(d, "tcp", addr, &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12})
	} else {
		conn, err = d.Dial("tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("MQTT-Server %s nicht erreichbar (%v)", addr, err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(8 * time.Second))

	id := make([]byte, 5)
	rand.Read(id)
	flags := byte(0x02) // saubere Sitzung
	login := mqttString("qrzv-" + hex.EncodeToString(id))
	if c.User != "" {
		flags |= 0x80
		login = append(login, mqttString(c.User)...)
		if c.Pass != "" {
			flags |= 0x40
			login = append(login, mqttString(c.Pass)...)
		}
	}
	body := append(mqttString("MQTT"), 4, flags, 0, 30)
	if _, err := conn.Write(mqttPacket(0x10, append(body, login...))); err != nil {
		return fmt.Errorf("MQTT: Senden fehlgeschlagen (%v)", err)
	}
	ack := make([]byte, 4)
	if _, err := io.ReadFull(bufio.NewReader(conn), ack); err != nil || ack[0] != 0x20 || ack[1] != 2 {
		return errors.New("MQTT: keine gültige Antwort vom Server (Port oder TLS-Einstellung prüfen)")
	}
	switch ack[3] {
	case 0:
	case 4:
		return errors.New("MQTT: Benutzername oder Passwort falsch")
	case 5:
		return errors.New("MQTT: nicht berechtigt")
	default:
		return fmt.Errorf("MQTT: Verbindung abgelehnt (Code %d)", ack[3])
	}
	if _, err := conn.Write(mqttPacket(0x30, append(mqttString(topic), payload...))); err != nil {
		return fmt.Errorf("MQTT: Senden fehlgeschlagen (%v)", err)
	}
	_, err = conn.Write([]byte{0xE0, 0})
	return err
}

// ---------- Nachricht aufbauen ----------

// qsoMessage ist die per MQTT gesendete Nachricht. Unbekannte Werte sind null.
type qsoMessage struct {
	Call      string   `json:"rufzeichen"`
	Frequency *float64 `json:"frequenz_mhz"`
	Operating *string  `json:"betriebsart"` // Phone, CW, Digital
	Distance  *int     `json:"entfernung_km"`
	Mode      *string  `json:"mode"`
}

func operatingMode(mode string) string {
	switch strings.ToUpper(mode) {
	case "":
		return ""
	case "CW", "CW-R", "CWR":
		return "CW"
	case "SSB", "USB", "LSB", "FM", "AM", "PHONE", "DV", "DIGITALVOICE", "DSTAR", "C4FM", "DMR", "FREEDV":
		return "Phone"
	}
	return "Digital"
}

// gridPos liefert die Mitte eines Locator-Feldes.
func gridPos(loc string) (lat, lon float64, ok bool) {
	loc = strings.ToUpper(loc)
	if len(loc) > 8 {
		loc = loc[:8]
	}
	if !reLocator.MatchString(loc) {
		return 0, 0, false
	}
	lon = float64(loc[0]-'A')*20 - 180 + float64(loc[2]-'0')*2
	lat = float64(loc[1]-'A')*10 - 90 + float64(loc[3]-'0')
	w, h := 2.0, 1.0
	if len(loc) >= 6 {
		w, h = 2.0/24, 1.0/24
		lon += float64(loc[4]-'A') * w
		lat += float64(loc[5]-'A') * h
		if len(loc) == 8 {
			w, h = w/10, h/10
			lon += float64(loc[6]-'0') * w
			lat += float64(loc[7]-'0') * h
		}
	}
	return lat + h/2, lon + w/2, true
}

func distanceKm(lat1, lon1, lat2, lon2 float64) int {
	const r = math.Pi / 180
	h := math.Pow(math.Sin((lat2-lat1)*r/2), 2) +
		math.Cos(lat1*r)*math.Cos(lat2*r)*math.Pow(math.Sin((lon2-lon1)*r/2), 2)
	return int(math.Round(2 * 6371 * math.Asin(math.Min(1, math.Sqrt(h)))))
}

// stationDistance: genauer Locator aus dem Paket, sonst Position aus QRZ.com,
// sonst grober Locator aus dem Paket. qrzData darf nil liefern.
func stationDistance(own, packetGrid string, qrzData func() map[string]string) *int {
	olat, olon, ok := gridPos(own)
	if !ok {
		return nil
	}
	to := func(lat, lon float64) *int { d := distanceKm(olat, olon, lat, lon); return &d }
	plat, plon, packet := gridPos(packetGrid)
	if packet && len(packetGrid) >= 6 {
		return to(plat, plon)
	}
	if d := qrzData(); d != nil {
		switch d["geoloc"] {
		case "dxcc", "state", "none": // nur Gebietsmitte: zu ungenau
		default:
			lat, e1 := strconv.ParseFloat(d["lat"], 64)
			lon, e2 := strconv.ParseFloat(d["lon"], 64)
			if e1 == nil && e2 == nil && (lat != 0 || lon != 0) {
				return to(lat, lon)
			}
			if lat, lon, ok := gridPos(d["grid"]); ok {
				return to(lat, lon)
			}
		}
	}
	if packet {
		return to(plat, plon)
	}
	return nil
}

func buildMessage(q qsoInfo, distance *int) []byte {
	m := qsoMessage{Call: q.Call, Distance: distance}
	if q.FreqHz > 0 {
		f := float64(q.FreqHz) / 1e6
		m.Frequency = &f
	}
	mode := q.Submode
	if mode == "" {
		mode = q.Mode
	}
	if mode != "" {
		m.Mode = &mode
		o := operatingMode(q.Mode)
		if q.Mode == "" {
			o = operatingMode(mode)
		}
		m.Operating = &o
	}
	b, _ := json.Marshal(m)
	return b
}

// ---------- Updateprüfung über GitHub ----------

var reRepo = regexp.MustCompile(`^[A-Za-z0-9-]{1,39}/[A-Za-z0-9._-]{1,100}$`)

// cleanRepo akzeptiert "name/projekt" oder die vollständige GitHub-Adresse.
func cleanRepo(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "github.com/")
	return strings.TrimSuffix(strings.Trim(s, "/"), ".git")
}

func versionParts(v string) []int {
	v = strings.TrimLeft(strings.TrimSpace(v), "vV")
	out := []int{}
	for _, p := range strings.Split(v, ".") {
		i := 0
		for i < len(p) && p[i] >= '0' && p[i] <= '9' {
			i++
		}
		if i == 0 {
			break
		}
		n, _ := strconv.Atoi(p[:i])
		out = append(out, n)
		if i < len(p) {
			break
		}
	}
	return out
}

// newerVersion vergleicht Zahl für Zahl: 0.10 ist neuer als 0.9.
func newerVersion(latest, current string) bool {
	a, b := versionParts(latest), versionParts(current)
	for i := 0; i < len(a) || i < len(b); i++ {
		x, y := 0, 0
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

type updateResult struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Newer   bool   `json:"newer"`
	URL     string `json:"url"`
}

func checkUpdate(apiBase, repo string) (*updateResult, error) {
	if !reRepo.MatchString(repo) {
		return nil, errors.New("Kein GitHub-Repository eingetragen (Form: name/projekt).")
	}
	req, err := http.NewRequest("GET", apiBase+"/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", agentName)
	resp, err := (&http.Client{Timeout: 12 * time.Second}).Do(req)
	if err != nil {
		return nil, errors.New("GitHub ist nicht erreichbar.")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 200:
	case 404:
		return nil, errors.New("Keine Veröffentlichung gefunden (Repository privat, falsch geschrieben oder ohne Release).")
	case 403, 429:
		return nil, errors.New("GitHub begrenzt gerade die Anfragen. Bitte später erneut versuchen.")
	default:
		return nil, fmt.Errorf("GitHub antwortet mit HTTP %d.", resp.StatusCode)
	}
	var in struct {
		Tag string `json:"tag_name"`
		URL string `json:"html_url"`
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || json.NewDecoder(bytes.NewReader(b)).Decode(&in) != nil || len(versionParts(in.Tag)) == 0 {
		return nil, errors.New("Die Antwort von GitHub enthält keine Versionsnummer.")
	}
	page := "https://github.com/" + repo + "/releases/latest"
	if strings.HasPrefix(strings.ToLower(in.URL), strings.ToLower("https://github.com/"+repo+"/")) {
		page = in.URL
	}
	return &updateResult{Current: appVersion, Latest: in.Tag, Newer: newerVersion(in.Tag, appVersion), URL: page}, nil
}

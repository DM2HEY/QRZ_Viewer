// UDP-Empfang: Rufzeichen aus den Meldungen von Logbuchprogrammen lesen.
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"html"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const wsjtxMagic = 0xadbccbda

var (
	reADIFCall = regexp.MustCompile(`(?i)<call:(\d{1,3})(?::[a-z])?>`)
	reN1MM     = regexp.MustCompile(`(?i)<contact(?:info|replace)[\s>]`)
	reXMLCall  = regexp.MustCompile(`(?i)<call>([^<]*)</call>`)
)

// cleanCall prüft, ob es sich um ein plausibles Rufzeichen handelt.
func cleanCall(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if !reCall.MatchString(s) || !strings.ContainsAny(s, "0123456789") || !strings.ContainsAny(s, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		return ""
	}
	return s
}

// adifCall liefert das Rufzeichen des letzten Datensatzes.
func adifCall(b []byte) string {
	call := ""
	for _, m := range reADIFCall.FindAllSubmatchIndex(b, -1) {
		n, _ := strconv.Atoi(string(b[m[2]:m[3]]))
		if end := m[1] + n; end <= len(b) {
			if c := cleanCall(string(b[m[1]:end])); c != "" {
				call = c
			}
		}
	}
	return call
}

// qtString liest eine Zeichenkette im Format von QDataStream.
func qtString(b []byte) (s, rest []byte, ok bool) {
	if len(b) < 4 {
		return nil, nil, false
	}
	n := binary.BigEndian.Uint32(b)
	b = b[4:]
	if n == 0xffffffff {
		return nil, b, true
	}
	if uint64(n) > uint64(len(b)) {
		return nil, nil, false
	}
	return b[:n], b[n:], true
}

// qsoInfo sind die Angaben eines per UDP gemeldeten QSOs.
type qsoInfo struct {
	Call, Source        string
	FreqHz              int64
	Mode, Submode, Grid string
}

var (
	reADIFField = regexp.MustCompile(`(?i)<(freq|mode|submode|gridsquare|gridsquare_ext):(\d{1,3})(?::[a-z])?>`)
	reXMLField  = regexp.MustCompile(`(?i)<(txfreq|rxfreq|mode|gridsquare)>([^<]*)</`)
	reModeName  = regexp.MustCompile(`^[A-Z0-9 +/_-]{1,16}$`)
)

func cleanMode(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if !reModeName.MatchString(s) {
		return ""
	}
	return s
}

func cleanGrid(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if len(s) > 8 {
		s = s[:8]
	}
	if !reLocator.MatchString(s) {
		return ""
	}
	return s
}

// adifInfo liest Rufzeichen, Frequenz, Betriebsart und Locator des letzten Datensatzes.
func adifInfo(b []byte) qsoInfo {
	call := adifCall(b)
	q := qsoInfo{Call: call}
	if call == "" {
		return q
	}
	// Nur Felder aus dem Datensatz mit diesem Rufzeichen verwenden.
	rec := b
	low := bytes.ToLower(b)
	if m := reADIFCall.FindAllIndex(b, -1); len(m) > 0 {
		at := m[len(m)-1][0]
		start := 0
		for _, tag := range [][]byte{[]byte("<eor>"), []byte("<eoh>")} {
			if i := bytes.LastIndex(low[:at], tag); i >= 0 && i+len(tag) > start {
				start = i + len(tag)
			}
		}
		end := len(b)
		if i := bytes.Index(low[at:], []byte("<eor>")); i >= 0 {
			end = at + i
		}
		rec = b[start:end]
	}
	for _, m := range reADIFField.FindAllSubmatchIndex(rec, -1) {
		n, _ := strconv.Atoi(string(rec[m[4]:m[5]]))
		if m[1]+n > len(rec) {
			continue
		}
		v := string(rec[m[1] : m[1]+n])
		switch strings.ToLower(string(rec[m[2]:m[3]])) {
		case "freq":
			q.FreqHz = mhzToHz(v)
		case "mode":
			q.Mode = cleanMode(v)
		case "submode":
			q.Submode = cleanMode(v)
		case "gridsquare":
			q.Grid = cleanGrid(v)
		}
	}
	return q
}

func mhzToHz(s string) int64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || !(f > 0 && f < 1e6) {
		return 0
	}
	return int64(f*1e6 + 0.5)
}

// wsjtxCall wertet "QSO Logged" (5) und "Logged ADIF" (12) aus. Alle anderen
// Meldungen (Status, Decodes, ...) lösen bewusst keine Suche aus.
func wsjtxCall(b []byte) qsoInfo {
	var none qsoInfo
	if len(b) < 12 {
		return none
	}
	kind := binary.BigEndian.Uint32(b[8:])
	_, rest, ok := qtString(b[12:]) // Kennung des Programms
	if !ok {
		return none
	}
	switch kind {
	case 12:
		if adif, _, ok := qtString(rest); ok {
			return adifInfo(adif)
		}
	case 5:
		// QDateTime: Tag (8), Millisekunden (4), Zeitbezug (1), ggf. Versatz (4)
		if len(rest) < 13 {
			return none
		}
		skip := 13
		switch rest[12] {
		case 0, 1:
		case 2:
			skip += 4
		default:
			return none
		}
		if len(rest) < skip {
			return none
		}
		call, rest, ok := qtString(rest[skip:])
		if !ok {
			return none
		}
		q := qsoInfo{Call: cleanCall(string(call))}
		// danach: Locator, Sendefrequenz (Hz, 8 Byte), Betriebsart
		if grid, r, ok := qtString(rest); ok && len(r) >= 8 {
			q.Grid = cleanGrid(string(grid))
			if f := binary.BigEndian.Uint64(r); f < 1e12 {
				q.FreqHz = int64(f)
			}
			if mode, _, ok := qtString(r[8:]); ok {
				q.Mode = cleanMode(string(mode))
			}
		}
		return q
	}
	return none
}

// parseDatagram erkennt das Format und liest die Angaben zum QSO.
func parseDatagram(b []byte) qsoInfo {
	if len(b) >= 4 && binary.BigEndian.Uint32(b) == wsjtxMagic {
		q := wsjtxCall(b)
		q.Source = "WSJT-X"
		return q
	}
	if reN1MM.Match(b) {
		q := qsoInfo{Source: "N1MM-XML"}
		if m := reXMLCall.FindSubmatch(b); m != nil {
			q.Call = cleanCall(html.UnescapeString(string(m[1])))
		}
		var rx int64
		for _, m := range reXMLField.FindAllSubmatch(b, -1) {
			v := html.UnescapeString(string(m[2]))
			// N1MM gibt Frequenzen in Schritten von 10 Hz an.
			n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			if n < 0 || n > 1e11 {
				n = 0
			}
			switch strings.ToLower(string(m[1])) {
			case "txfreq":
				q.FreqHz = n * 10
			case "rxfreq":
				rx = n * 10
			case "mode":
				q.Mode = cleanMode(v)
			case "gridsquare":
				q.Grid = cleanGrid(v)
			}
		}
		if q.FreqHz == 0 {
			q.FreqHz = rx
		}
		return q
	}
	if bytes.IndexByte(b, '<') >= 0 {
		q := adifInfo(b)
		q.Source = "ADIF"
		return q
	}
	return qsoInfo{}
}

type udpStatus struct {
	Type      string `json:"type"`
	Enabled   bool   `json:"enabled"`
	Listening bool   `json:"listening"`
	Error     bool   `json:"error"`
	Text      string `json:"text"`
}

type udpListener struct {
	mu      sync.Mutex
	publish func(any)
	enabled bool
	addr    string
	port    int
	conns   []*net.UDPConn
	state   udpStatus

	lastCall string
	lastAt   time.Time

	forward *forwarder
	onQSO   func(qsoInfo) // für MQTT
	seen    map[string]time.Time
}

func newUDPListener(publish func(any)) *udpListener {
	u := &udpListener{publish: publish, state: udpStatus{Type: "status", Text: "aus"},
		forward: &forwarder{}, seen: map[string]time.Time{}}
	go func() { // belegter Port: später erneut versuchen
		for range time.Tick(4 * time.Second) {
			u.mu.Lock()
			retry := u.enabled && len(u.conns) == 0
			if retry {
				u.open()
				retry = len(u.conns) > 0
			}
			st := u.state
			u.mu.Unlock()
			if retry {
				u.publish(st)
			}
		}
	}()
	return u
}

func (u *udpListener) status() udpStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.state
}

// configure übernimmt neue Einstellungen. Ohne Änderung bleibt alles offen.
func (u *udpListener) configure(enabled bool, addr string, port int) {
	u.mu.Lock()
	if enabled != u.enabled || addr != u.addr || port != u.port {
		for _, c := range u.conns {
			c.Close()
		}
		u.conns = nil
		u.enabled, u.addr, u.port = enabled, addr, port
		if enabled {
			u.open()
		} else {
			u.state = udpStatus{Type: "status", Text: "aus"}
		}
	}
	st := u.state
	u.mu.Unlock()
	u.publish(st)
}

// open muss mit gehaltenem Mutex aufgerufen werden.
func (u *udpListener) open() {
	ip := net.ParseIP(u.addr)
	var err error
	switch {
	case ip == nil || ip.To4() == nil:
		err = errors.New("ungültige Adresse")
	case ip.IsMulticast():
		// Auf allen Schnittstellen beitreten (auch Loopback).
		group := &net.UDPAddr{IP: ip, Port: u.port}
		ifaces, _ := net.Interfaces()
		for i := range ifaces {
			if ifaces[i].Flags&net.FlagUp == 0 {
				continue
			}
			if c, e := net.ListenMulticastUDP("udp4", &ifaces[i], group); e == nil {
				u.conns = append(u.conns, c)
			} else {
				err = e
			}
		}
		if len(u.conns) == 0 {
			if c, e := net.ListenMulticastUDP("udp4", nil, group); e == nil {
				u.conns = append(u.conns, c)
			} else {
				err = e
			}
		}
	default:
		var c *net.UDPConn
		if c, err = net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: u.port}); err == nil {
			u.conns = append(u.conns, c)
		}
	}
	where := net.JoinHostPort(u.addr, strconv.Itoa(u.port))
	if len(u.conns) == 0 {
		u.state = udpStatus{Type: "status", Enabled: true, Error: true,
			Text: fmt.Sprintf("%s kann nicht geöffnet werden. Port belegt oder Adresse falsch? (%v)", where, err)}
		return
	}
	u.state = udpStatus{Type: "status", Enabled: true, Listening: true, Text: "lauscht auf " + where}
	for _, c := range u.conns {
		go u.read(c)
	}
}

func (u *udpListener) read(c *net.UDPConn) {
	buf := make([]byte, 65536)
	for {
		n, from, err := c.ReadFromUDP(buf)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		if u.copyOfMulticast(buf[:n], from) {
			continue
		}
		if err := u.forward.send(buf[:n], from); err != nil {
			u.publish(map[string]any{"type": "info", "error": true, "text": "UDP-Weiterleitung fehlgeschlagen: " + err.Error()})
		}
		q := parseDatagram(buf[:n])
		if q.Call == "" {
			continue
		}
		// Programme senden ein QSO oft doppelt (z. B. WSJT-X Typ 5 und 12).
		u.mu.Lock()
		dup := q.Call == u.lastCall && time.Since(u.lastAt) < 10*time.Second
		u.lastCall, u.lastAt = q.Call, time.Now()
		u.mu.Unlock()
		if !dup {
			u.publish(map[string]string{"type": "call", "call": q.Call, "source": q.Source})
			if u.onQSO != nil {
				u.onQSO(q)
			}
		}
	}
}

// copyOfMulticast erkennt Doppel, wenn eine Multicast-Gruppe über mehrere
// Netzwerkadapter abonniert ist und dasselbe Paket mehrfach ankommt.
func (u *udpListener) copyOfMulticast(b []byte, from *net.UDPAddr) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.conns) < 2 {
		return false
	}
	now := time.Now()
	for k, t := range u.seen {
		if now.Sub(t) > 150*time.Millisecond {
			delete(u.seen, k)
		}
	}
	key := strconv.Itoa(from.Port) + "/" + string(b)
	_, dup := u.seen[key]
	u.seen[key] = now
	return dup
}

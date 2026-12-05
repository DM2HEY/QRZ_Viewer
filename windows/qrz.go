// Zugriff auf die XML-Schnittstelle von QRZ.com (Spezifikation 1.34).
package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	appVersion = "0.91"
	// defaultRepo: GitHub-Repository für die Updateprüfung ("name/projekt").
	defaultRepo = "DM2HEY/QRZ_Viewer"
	agentName   = "QRZViewer" + appVersion
)

type qrzClient struct {
	mu       sync.Mutex
	endpoint string
	http     *http.Client
	user     string
	pass     string
	key      string
}

func newQRZClient(endpoint string) *qrzClient {
	return &qrzClient{endpoint: endpoint, http: &http.Client{Timeout: 25 * time.Second}}
}

type qrzResponse struct {
	Session  map[string]string
	Callsign map[string]string
}

// latin1Reader wandelt ISO-8859-1 / Windows-1252 nach UTF-8.
func latin1Reader(charset string, in io.Reader) (io.Reader, error) {
	switch strings.ToLower(charset) {
	case "utf-8", "us-ascii":
		return in, nil
	case "iso-8859-1", "iso8859-1", "latin1", "windows-1252":
		b, err := io.ReadAll(in)
		if err != nil {
			return nil, err
		}
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		return strings.NewReader(string(r)), nil
	}
	return nil, fmt.Errorf("unbekannter Zeichensatz %q", charset)
}

// parseResponse liest die Antwort tolerant: unbekannte Felder schaden nicht.
func parseResponse(body []byte) (*qrzResponse, error) {
	d := xml.NewDecoder(bytes.NewReader(body))
	d.CharsetReader = latin1Reader
	d.Strict = false
	res := &qrzResponse{Session: map[string]string{}, Callsign: map[string]string{}}
	var section map[string]string
	var field string
	var text strings.Builder
	rootSeen := false
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("Antwort von QRZ.com nicht lesbar: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch {
			case t.Name.Local == "QRZDatabase":
				rootSeen = true
			case t.Name.Local == "Session":
				section = res.Session
			case t.Name.Local == "Callsign":
				section = res.Callsign
			case section != nil:
				field = t.Name.Local
				text.Reset()
			}
		case xml.CharData:
			if field != "" {
				text.Write(t)
			}
		case xml.EndElement:
			switch {
			case t.Name.Local == "Session" || t.Name.Local == "Callsign" && field == "":
				section = nil
			case field != "" && t.Name.Local == field:
				if section != nil {
					section[field] = strings.TrimSpace(text.String())
				}
				field = ""
			}
		}
	}
	if !rootSeen {
		return nil, errors.New("Unerwartete Antwort von QRZ.com (kein XML der Datenbank)")
	}
	return res, nil
}

func (c *qrzClient) post(params url.Values) ([]byte, error) {
	req, err := http.NewRequest("POST", c.endpoint, strings.NewReader(params.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", agentName)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("QRZ.com nicht erreichbar. Internetverbindung prüfen. (%v)", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("QRZ.com antwortet mit HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 12<<20))
}

func (c *qrzClient) setCredentials(user, pass string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if user != c.user || pass != c.pass {
		c.user, c.pass, c.key = user, pass, ""
	}
}

func sessionError(s map[string]string) error {
	msg := strings.TrimSpace(s["Error"])
	if m := strings.TrimSpace(s["Message"]); m != "" {
		if msg != "" {
			msg += " – "
		}
		msg += m
	}
	if msg == "" {
		msg = "keine Sitzung erhalten"
	}
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "password incorrect"):
		return fmt.Errorf("Anmeldung fehlgeschlagen: Benutzername oder Passwort falsch. (QRZ: %s)", msg)
	case strings.Contains(low, "connection refused"):
		return fmt.Errorf("QRZ.com hat die Anmeldung gesperrt (mindestens 24 Stunden). (QRZ: %s)", msg)
	}
	return fmt.Errorf("QRZ.com meldet: %s", msg)
}

// login muss mit gehaltenem Mutex aufgerufen werden.
func (c *qrzClient) login() (map[string]string, error) {
	if c.user == "" || c.pass == "" {
		return nil, errors.New("Keine Zugangsdaten gespeichert. Bitte in den Einstellungen eintragen.")
	}
	body, err := c.post(url.Values{"username": {c.user}, "password": {c.pass}, "agent": {agentName}})
	if err != nil {
		return nil, err
	}
	r, err := parseResponse(body)
	if err != nil {
		return nil, err
	}
	if r.Session["Key"] == "" {
		return nil, sessionError(r.Session)
	}
	c.key = r.Session["Key"]
	return r.Session, nil
}

// Test meldet sich frisch an und liefert die Sitzungsdaten (ohne Schlüssel).
func (c *qrzClient) Test() (map[string]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.key = ""
	s, err := c.login()
	if err != nil {
		return nil, err
	}
	delete(s, "Key")
	return s, nil
}

// request führt eine Anfrage mit Sitzungsschlüssel aus und meldet sich bei
// abgelaufener Sitzung genau einmal neu an.
func (c *qrzClient) request(param, value string) ([]byte, *qrzResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for attempt := 0; ; attempt++ {
		fresh := false
		if c.key == "" {
			if _, err := c.login(); err != nil {
				return nil, nil, err
			}
			fresh = true
		}
		body, err := c.post(url.Values{"s": {c.key}, param: {value}})
		if err != nil {
			return nil, nil, err
		}
		var r *qrzResponse
		switch {
		case param == "html":
			// QRZ stellt der Bio einen XML-Kopf ohne schließendes Element voran.
			// Deshalb darf die Antwort nicht als Ganzes als XML gelesen werden.
			html, session := splitBio(body)
			if len(html) > 0 || session == nil {
				return html, nil, nil
			}
			r, err = parseResponse(session)
		case looksLikeQRZXML(body):
			r, err = parseResponse(body)
		default:
			return nil, nil, errors.New("Unerwartete Antwort von QRZ.com")
		}
		if err != nil {
			return nil, nil, err
		}
		if r.Session["Key"] == "" {
			c.key = ""
			if attempt == 0 && !fresh {
				continue
			}
			return nil, nil, sessionError(r.Session)
		}
		c.key = r.Session["Key"]
		return body, r, nil
	}
}

func looksLikeQRZXML(b []byte) bool {
	head := b
	if len(head) > 600 {
		head = head[:600]
	}
	t := bytes.TrimSpace(bytes.TrimPrefix(head, []byte("\xef\xbb\xbf")))
	return bytes.HasPrefix(t, []byte("<?xml")) && bytes.Contains(t, []byte("<QRZDatabase")) ||
		bytes.HasPrefix(t, []byte("<QRZDatabase"))
}

var (
	reXMLDecl  = regexp.MustCompile(`(?s)^\s*<\?xml.*?\?>`)
	reRootOpen = regexp.MustCompile(`^\s*<QRZDatabase\b[^>]*>`)
	reSession  = regexp.MustCompile(`(?s)<Session\b[^>]*>.*?</Session>`)
)

// splitBio trennt die Antwort auf html= in das HTML der Bio und (falls
// vorhanden) einen Sitzungsblock, als eigenständiges XML.
func splitBio(body []byte) (html, session []byte) {
	rest := bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	if !looksLikeQRZXML(rest) {
		return bytes.TrimSpace(rest), nil
	}
	rest = reXMLDecl.ReplaceAll(rest, nil)
	rest = reRootOpen.ReplaceAll(rest, nil)
	if s := reSession.Find(rest); s != nil {
		session = []byte("<QRZDatabase>" + string(s) + "</QRZDatabase>")
		rest = bytes.Replace(rest, s, nil, 1)
	}
	rest = bytes.TrimSpace(rest)
	rest = bytes.TrimSpace(bytes.TrimSuffix(rest, []byte("</QRZDatabase>")))
	return rest, session
}

var errNotFound = errors.New("nicht gefunden")

func (c *qrzClient) Lookup(call string) (data, session map[string]string, err error) {
	_, r, err := c.request("callsign", call)
	if err != nil {
		return nil, nil, err
	}
	delete(r.Session, "Key")
	if r.Callsign["call"] == "" {
		if strings.HasPrefix(strings.ToLower(r.Session["Error"]), "not found") {
			return nil, r.Session, errNotFound
		}
		return nil, r.Session, sessionError(r.Session)
	}
	return r.Callsign, r.Session, nil
}

func (c *qrzClient) Bio(call string) (string, error) {
	body, r, err := c.request("html", call)
	if err != nil {
		return "", err
	}
	if r != nil { // XML statt HTML bedeutet: keine Bio bzw. Fehler
		if e := r.Session["Error"]; e != "" {
			return "", fmt.Errorf("QRZ.com meldet: %s", e)
		}
		return "", nil
	}
	if !utf8.Valid(body) {
		rd, _ := latin1Reader("latin1", bytes.NewReader(body))
		body, _ = io.ReadAll(rd)
	}
	return string(body), nil
}

var reMeta = regexp.MustCompile(`(?is)<meta\b[^>]*http-equiv[^>]*>|<base\b[^>]*>`)

// bioDocument bereitet die Bio für den abgeschotteten Rahmen vor.
func bioDocument(bio string) string {
	if strings.TrimSpace(bio) == "" {
		return ""
	}
	return `<!doctype html><meta charset="utf-8"><base href="https://www.qrz.com/" target="_blank">` +
		`<style>html{background:#fff;color:#111}body{font:14px "Segoe UI",Arial,sans-serif;margin:14px;overflow-wrap:break-word}img{max-width:100%;height:auto}</style>` +
		reMeta.ReplaceAllString(bio, "")
}

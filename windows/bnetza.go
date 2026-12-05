// Prüfung deutscher Rufzeichen im Verzeichnis der Bundesnetzagentur.
// Der Eintrag wird nur angezeigt (wenn QRZ.com nichts liefert) und höchstens
// eine Stunde im Arbeitsspeicher gehalten, nie auf der Festplatte.
package main

import (
	"errors"
	"fmt"
	"html"
	"html/template"
	"io"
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

const bnetzaNotFound = "Kein Rufzeichen zu Ihrer Abfrage gefunden"

var (
	reGerman = regexp.MustCompile(`^D[A-R]\d{1,4}[A-Z]{1,7}$`)
	reInput  = regexp.MustCompile(`(?is)<input\b[^>]*>`)
	reAttr   = regexp.MustCompile(`(?is)\s(type|name|value)\s*=\s*"([^"]*)"`)
	reTable  = regexp.MustCompile(`(?is)<table\b[^>]*\sid\s*=\s*["']?DG_RZ\b.*?</table>`)
	reRow    = regexp.MustCompile(`(?i)<tr\b`)
	reCell   = regexp.MustCompile(`(?is)<td\b[^>]*>(.*?)</td>`)
	reBreak  = regexp.MustCompile(`(?i)<br\s*/?>`)
	reTags   = regexp.MustCompile(`(?s)<[^>]*>`)
)

// bnetzaData ist eine Zeile der Ergebnistabelle.
type bnetzaData struct {
	Class    string `json:"class"`
	Personal string `json:"personal"`
	Holder   string `json:"holder"`
	Location string `json:"location"`
}

type bnetzaEntry struct {
	data *bnetzaData // nil = nicht eingetragen
	at   time.Time
}

type bnetzaClient struct {
	url   string
	http  *http.Client
	mu    sync.Mutex
	cache map[string]bnetzaEntry
	dump  string // Datei für nicht auswertbare Antworten
}

func newBNetzAClient(u string) *bnetzaClient {
	jar, _ := cookiejar.New(nil)
	return &bnetzaClient{url: u, http: &http.Client{Timeout: 20 * time.Second, Jar: jar}, cache: map[string]bnetzaEntry{}}
}

func (b *bnetzaClient) do(req *http.Request) (string, error) {
	// Der Server richtet sein HTML nach der Browserkennung.
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36 "+agentName)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "de-DE,de;q=0.9")
	resp, err := b.http.Do(req)
	if err != nil {
		return "", errors.New("Bundesnetzagentur nicht erreichbar")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Bundesnetzagentur antwortet mit HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return string(body), err
}

// form lädt die Suchseite und liefert die Formularfelder für eine Abfrage.
func (b *bnetzaClient) form(call string) (url.Values, error) {
	req, err := http.NewRequest("GET", b.url, nil)
	if err != nil {
		return nil, err
	}
	page, err := b.do(req)
	if err != nil {
		return nil, err
	}
	v := url.Values{}
	for _, tag := range reInput.FindAllString(page, -1) {
		attr := map[string]string{}
		for _, m := range reAttr.FindAllStringSubmatch(tag, -1) {
			attr[strings.ToLower(m[1])] = html.UnescapeString(m[2])
		}
		if strings.EqualFold(attr["type"], "hidden") && attr["name"] != "" {
			v.Set(attr["name"], attr["value"])
		}
	}
	if v.Get("__VIEWSTATE") == "" {
		return nil, errors.New("die Suchseite der Bundesnetzagentur hat sich geändert")
	}
	v.Set("Text1", call)
	v.Set("Bt_Suche", "Suche starten")
	return v, nil
}

// cellText macht aus dem HTML einer Zelle reinen Text.
func cellText(s string) string {
	s = reBreak.ReplaceAllString(s, ", ")
	s = html.UnescapeString(reTags.ReplaceAllString(s, ""))
	return strings.Trim(strings.Join(strings.Fields(s), " "), " ,;")
}

// bnetzaResult wertet die Ergebnisseite aus. Nur eine eindeutige Antwort zählt,
// sonst gilt die Prüfung als nicht möglich. Verglichen wird der reine Text der
// ersten Spalte, weil der Server je nach Browser zusätzliche Formatierungen
// (z. B. <font>) in die Zellen schreibt. Ergebnis nil = nicht eingetragen.
func bnetzaResult(page, call string) (*bnetzaData, error) {
	for _, row := range reRow.Split(reTable.FindString(page), -1) {
		var cells [5]string
		for i, m := range reCell.FindAllStringSubmatch(row, len(cells)) {
			cells[i] = cellText(m[1])
		}
		if strings.EqualFold(cells[0], call) {
			return &bnetzaData{Class: cells[1], Personal: cells[2], Holder: cells[3], Location: cells[4]}, nil
		}
	}
	if strings.Contains(strings.Join(strings.Fields(reTags.ReplaceAllString(page, " ")), " "), bnetzaNotFound) {
		return nil, nil
	}
	return nil, errors.New("unerwartete Antwort der Bundesnetzagentur")
}

// keep legt eine nicht auswertbare Antwort zur Fehlersuche ab.
func (b *bnetzaClient) keep(page string) string {
	if b.dump == "" || os.MkdirAll(filepath.Dir(b.dump), 0o700) != nil || os.WriteFile(b.dump, []byte(page), 0o600) != nil {
		return ""
	}
	return b.dump
}

// queryPage schickt eine Suche ab und liefert die Ergebnisseite.
func (b *bnetzaClient) queryPage(q string) (string, error) {
	v, err := b.form(q)
	if err != nil {
		return "", err
	}
	return b.post(v, q)
}

// post schickt die Formularfelder mit dem Suchbegriff ab (die Felder lassen sich wiederverwenden).
func (b *bnetzaClient) post(fields url.Values, q string) (string, error) {
	v := url.Values{}
	for k, x := range fields {
		v[k] = append([]string{}, x...)
	}
	v.Set("Text1", q)
	req, err := http.NewRequest("POST", b.url, strings.NewReader(v.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", b.url)
	return b.do(req)
}

// Check liefert den Eintrag zum Rufzeichen oder nil, wenn es keinen gibt.
func (b *bnetzaClient) Check(call string) (*bnetzaData, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if e, ok := b.cache[call]; ok && time.Since(e.at) < time.Hour {
		return e.data, nil
	}
	v, err := b.form(call)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest("POST", b.url, strings.NewReader(v.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", b.url)
	page, err := b.do(req)
	if err != nil {
		return nil, err
	}
	data, err := bnetzaResult(page, call)
	if err == nil {
		b.cache[call] = bnetzaEntry{data, time.Now()}
	} else if file := b.keep(page); file != "" {
		err = fmt.Errorf("%w (gespeichert in %s)", err, file)
	}
	return data, err
}

func germanParam(r *http.Request) string {
	call := strings.ToUpper(r.URL.Query().Get("call"))
	if !reGerman.MatchString(call) {
		return ""
	}
	return call
}

func (a *app) handleBNetzA(w http.ResponseWriter, r *http.Request) {
	call := germanParam(r)
	if call == "" {
		fail(w, 400, "Kein deutsches Rufzeichen")
		return
	}
	data, err := a.bnetza.Check(call)
	switch {
	case err != nil:
		writeJSON(w, 200, map[string]any{"status": "unknown", "error": err.Error()})
	case data != nil:
		writeJSON(w, 200, map[string]any{"status": "found", "entry": data, "history": a.addHistory(call)})
	default:
		writeJSON(w, 200, map[string]any{"status": "notfound"})
	}
}

var bnetzaPage = template.Must(template.New("bnetza").Parse(`<!doctype html><html lang="de"><meta charset="utf-8">
<title>Bundesnetzagentur</title><p>Öffne die Abfrage bei der Bundesnetzagentur …</p>
<form method="post" action="{{.URL}}">{{range $name, $values := .Fields}}{{range $values}}<input type="hidden" name="{{$name}}" value="{{.}}">{{end}}{{end}}</form>
<script src="bnetza.js"></script></html>`))

// handleBNetzAPage öffnet die Seite der Bundesnetzagentur mit ausgeführter
// Suche. Klappt das nicht, wird die leere Suchseite aufgerufen.
func (a *app) handleBNetzAPage(w http.ResponseWriter, r *http.Request) {
	call := germanParam(r)
	var fields url.Values
	err := errors.New("kein Rufzeichen")
	if call != "" {
		fields, err = a.bnetza.form(call)
	}
	if err != nil {
		http.Redirect(w, r, a.bnetza.url, http.StatusSeeOther)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = bnetzaPage.Execute(w, map[string]any{"URL": a.bnetza.url, "Fields": fields})
}

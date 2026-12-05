// Wildcard-Suche (z. B. DL*ABC): Kandidaten kommen aus dem Verzeichnis der
// Bundesnetzagentur, die Treffer werden danach bei QRZ.com abgeglichen.
// Die Bundesnetzagentur kennt nur "*" als Joker für genau ein Zeichen; deshalb
// werden "*" (beliebig viele Zeichen) auf mehrere Abfragen mit Einzel-Jokern verteilt.
package main

import (
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
)

const (
	wildMaxStar     = 5   // höchstens so viele Zeichen für ein "*"
	wildMaxStarTwo  = 3   // bei zwei "*"
	wildMaxQueries  = 100 // Abfragen bei der Bundesnetzagentur je Suche
	wildWorkers     = 8
	wildMaxResults  = 60 // angezeigte Treffer
	wildQRZChecks   = 20 // Treffer, die bei QRZ.com abgeglichen werden
	wildMinFixed    = 3  // mindestens so viele feste Zeichen
	germanMinLen    = 4
	germanMaxLen    = 13
	wildErrGeneral  = "Das Muster ist zu allgemein. Bitte mehr feste Zeichen oder weniger Platzhalter verwenden."
	wildErrGerman   = "Die Wildcard-Suche gilt für deutsche Rufzeichen (DA bis DR), z. B. DL*ABC oder DK1?? ."
	wildErrNoLetter = "Bitte ein Muster mit mindestens drei festen Zeichen eingeben."
)

var reWildInput = regexp.MustCompile(`^[A-Z0-9*?]{3,13}$`)

// isWildcard sagt, ob die Eingabe ein Muster ist.
func isWildcard(s string) bool { return strings.ContainsAny(s, "*?") }

// wildNormalize prüft das Muster und liefert es in Großschreibung.
func wildNormalize(q string) (string, error) {
	p := strings.ToUpper(strings.TrimSpace(strings.ReplaceAll(q, "Ø", "0")))
	if !reWildInput.MatchString(p) || p[0] != 'D' || (p[1] != '*' && p[1] != '?' && (p[1] < 'A' || p[1] > 'R')) {
		return "", errors.New(wildErrGerman)
	}
	fixed := 0
	for _, c := range p {
		if c != '*' && c != '?' {
			fixed++
		}
	}
	if fixed < wildMinFixed {
		return "", errors.New(wildErrNoLetter)
	}
	return p, nil
}

// wildRegexp ist das Muster als regulärer Ausdruck für die Nachprüfung der Treffer.
func wildRegexp(p string) *regexp.Regexp {
	var b strings.Builder
	b.WriteString("^")
	for _, c := range p {
		switch c {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		default:
			b.WriteRune(c)
		}
	}
	b.WriteString("$")
	return regexp.MustCompile(b.String())
}

var rePrefix = regexp.MustCompile(`^D(?:[A-R](?:\d{1,4}(?:[A-Z]{1,7})?)?)?$`)

const wildAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// wildQueries verteilt das Muster auf Abfragen für die Bundesnetzagentur.
// Deren Suche erlaubt genau einen Joker "*", der kein oder ein Zeichen ersetzt.
// Jedes "*" des Musters wird daher auf 0 bis 5 Zeichen ausgedehnt; alle Stellen
// bis auf die letzte unbekannte werden Zeichen für Zeichen durchprobiert.
// incomplete = wegen der Obergrenze fehlen längere Rufzeichen.
func wildQueries(p string) (queries []string, incomplete bool, err error) {
	stars := strings.Count(p, "*")
	if stars > 2 {
		return nil, false, errors.New(wildErrGeneral)
	}
	limit := wildMaxStar
	if stars == 2 {
		limit = wildMaxStarTwo
	}
	// Varianten mit festen Zeichen und "?" (genau ein Zeichen), nach Länge geordnet
	type variant struct {
		items []byte
		extra int
	}
	var variants []variant
	var rec func(i int, acc []int)
	rec = func(i int, acc []int) {
		if i < stars {
			for k := 0; k <= limit; k++ {
				rec(i+1, append(append([]int{}, acc...), k))
			}
			return
		}
		var items []byte
		extra, s := 0, 0
		for _, c := range []byte(p) {
			switch c {
			case '*':
				items = append(items, []byte(strings.Repeat("?", acc[s]))...)
				extra += acc[s]
				s++
			default:
				items = append(items, c)
			}
		}
		if len(items) >= germanMinLen && len(items) <= germanMaxLen {
			variants = append(variants, variant{items, extra})
		}
	}
	rec(0, nil)
	if len(variants) == 0 {
		return nil, false, errors.New(wildErrGerman)
	}
	sort.SliceStable(variants, func(i, j int) bool { return variants[i].extra < variants[j].extra })
	seen := map[string]bool{}
	for _, v := range variants {
		cands := wildExpand(v.items)
		var fresh []string
		for _, c := range cands {
			if !seen[c] {
				fresh = append(fresh, c)
			}
		}
		if len(queries)+len(fresh) > wildMaxQueries {
			if len(queries) == 0 {
				return nil, false, errors.New(wildErrGeneral)
			}
			return queries, true, nil
		}
		for _, c := range fresh {
			seen[c] = true
			queries = append(queries, c)
		}
	}
	return queries, false, nil
}

// wildExpand erzeugt zu einem Muster aus festen Zeichen und "?" die Abfragen mit
// höchstens einem Joker: nur die letzte unbekannte Stelle bleibt Joker.
func wildExpand(items []byte) []string {
	var pos []int
	for i, c := range items {
		if c == '?' {
			pos = append(pos, i)
		}
	}
	if len(pos) == 0 {
		return []string{string(items)}
	}
	var out []string
	cur := append([]byte{}, items...)
	last := pos[len(pos)-1]
	var dfs func(n int)
	dfs = func(n int) {
		if n == len(pos)-1 {
			cur[last] = '*'
			s := string(cur)
			ok := false
			for _, r := range []string{"A", "1", ""} {
				if reGerman.MatchString(strings.Replace(s, "*", r, 1)) {
					ok = true
				}
			}
			if ok {
				out = append(out, s)
			}
			return
		}
		for _, c := range []byte(wildAlphabet) {
			cur[pos[n]] = c
			end := pos[n+1] // bekannter Anfang bis zur nächsten unbekannten Stelle
			if rePrefix.Match(cur[:end]) {
				dfs(n + 1)
			}
		}
		cur[pos[n]] = '?'
	}
	dfs(0)
	return out
}

// wildRow ist ein Treffer der Wildcard-Suche.
type wildRow struct {
	Call     string `json:"call"`
	Class    string `json:"class"`
	Personal string `json:"personal"`
	Holder   string `json:"holder"`
	Location string `json:"location"`
	QRZ      string `json:"qrz"`               // found, missing, unknown, skipped
	QRZName  string `json:"qrzName,omitempty"` // Name laut QRZ.com
	QRZPlace string `json:"qrzPlace,omitempty"`
}

// bnetzaRows liest alle Zeilen der Ergebnistabelle.
func bnetzaRows(page string) ([]wildRow, error) {
	var rows []wildRow
	for _, row := range reRow.Split(reTable.FindString(page), -1) {
		var cells [5]string
		for i, m := range reCell.FindAllStringSubmatch(row, len(cells)) {
			cells[i] = cellText(m[1])
		}
		c := strings.ToUpper(cells[0])
		if reGerman.MatchString(c) {
			rows = append(rows, wildRow{Call: c, Class: cells[1], Personal: cells[2], Holder: cells[3], Location: cells[4]})
		}
	}
	if len(rows) > 0 {
		return rows, nil
	}
	if strings.Contains(strings.Join(strings.Fields(reTags.ReplaceAllString(page, " ")), " "), bnetzaNotFound) {
		return nil, nil
	}
	return nil, errors.New("unerwartete Antwort der Bundesnetzagentur")
}

// Search liefert die Treffer des Musters aus dem Verzeichnis der Bundesnetzagentur.
// Fehlgeschlagene Teilabfragen werden gezählt (failed); schlagen alle fehl, ist es ein Fehler.
func (b *bnetzaClient) Search(p string) (rows []wildRow, failed int, incomplete bool, err error) {
	queries, incomplete, err := wildQueries(p)
	if err != nil {
		return nil, 0, false, err
	}
	re := wildRegexp(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	base, err := b.form("")
	if err != nil {
		return nil, 0, false, err
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, wildWorkers)
	seen := map[string]bool{}
	var lastErr error
	for _, q := range queries {
		wg.Add(1)
		sem <- struct{}{}
		go func(q string) {
			defer wg.Done()
			defer func() { <-sem }()
			page, e := b.post(base, q)
			var got []wildRow
			if e == nil {
				if got, e = bnetzaRows(page); e != nil {
					if f := b.keep(page); f != "" {
						e = errors.New(e.Error() + " (gespeichert in " + f + ")")
					}
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if e != nil {
				failed++
				lastErr = e
				return
			}
			for _, r := range got {
				if re.MatchString(r.Call) && !seen[r.Call] {
					seen[r.Call] = true
					rows = append(rows, r)
				}
			}
		}(q)
	}
	wg.Wait()
	if failed == len(queries) {
		return nil, failed, incomplete, lastErr
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Call < rows[j].Call })
	return rows, failed, incomplete, nil
}

// qrzCheck gleicht die ersten Treffer mit QRZ.com ab.
func qrzCheck(rows []wildRow, lookup func(call string) (map[string]string, error), ready bool) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, 3)
	for i := range rows {
		rows[i].QRZ = "skipped"
		if !ready {
			rows[i].QRZ = "unknown"
			continue
		}
		if i >= wildQRZChecks {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(r *wildRow) {
			defer wg.Done()
			defer func() { <-sem }()
			d, err := lookup(r.Call)
			switch {
			case err == nil:
				r.QRZ = "found"
				r.QRZName = strings.TrimSpace(d["fname"] + " " + d["name"])
				r.QRZPlace = strings.TrimSpace(strings.Join(nonEmpty(d["addr2"], d["country"]), ", "))
			case errors.Is(err, errNotFound):
				r.QRZ = "missing"
			default:
				r.QRZ = "unknown"
			}
		}(&rows[i])
	}
	wg.Wait()
}

func nonEmpty(s ...string) []string {
	var o []string
	for _, v := range s {
		if strings.TrimSpace(v) != "" {
			o = append(o, strings.TrimSpace(v))
		}
	}
	return o
}

func (a *app) handleWildcard(w http.ResponseWriter, r *http.Request) {
	p, err := wildNormalize(r.URL.Query().Get("q"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	rows, failed, incomplete, err := a.bnetza.Search(p)
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	total := len(rows)
	if total > wildMaxResults {
		rows = rows[:wildMaxResults]
	}
	ready := a.applyCredentials() == nil
	qrzCheck(rows, func(c string) (map[string]string, error) {
		d, _, e := a.lookup(c)
		return d, e
	}, ready)
	writeJSON(w, 200, map[string]any{
		"pattern": p, "results": rows, "total": total, "failed": failed, "incomplete": incomplete,
		"qrzReady": ready, "qrzChecked": min(len(rows), wildQRZChecks),
	})
}

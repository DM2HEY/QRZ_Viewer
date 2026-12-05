package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestWildQueries(t *testing.T) {
	q, inc, err := wildQueries("DL1A*")
	if err != nil || len(q) != 28 || !inc || q[0] != "DL1A" || q[1] != "DL1A*" {
		t.Fatal(len(q), inc, err, q)
	}
	has := func(qs []string, s string) bool {
		for _, x := range qs {
			if x == s {
				return true
			}
		}
		return false
	}
	if !has(q, "DL1AB*") || !has(q, "DL1AZ*") {
		t.Fatal(q)
	}
	for _, x := range q {
		if strings.Count(x, "*") > 1 {
			t.Fatal("mehr als ein Joker:", x)
		}
	}
	q, _, _ = wildQueries("DL*KYF")
	if !has(q, "DL*KYF") || !has(q, "DL1*KYF") || !has(q, "DL9*KYF") || len(q) > 20 {
		t.Fatal(q)
	}
	q, inc, _ = wildQueries("DK1??")
	if inc || !has(q, "DK1A*") || !has(q, "DK1Z*") || len(q) != 36 {
		t.Fatal(len(q), q)
	}
	for _, bad := range []string{"W1*AW", "D*", "*KYF", "DL*K*Y*F", "DL"} {
		p, err := wildNormalize(bad)
		if err == nil {
			_, _, err = wildQueries(p)
		}
		if err == nil {
			t.Errorf("%s sollte abgelehnt werden", bad)
		}
	}
	re := wildRegexp("DL*KYF")
	if !re.MatchString("DL1KYF") || re.MatchString("DL1KYG") || !re.MatchString("DL12KYF") {
		t.Fatal("regexp")
	}
}

// fakeBNetzA: Joker "*" = genau ein Zeichen, Datenbank mit wenigen Rufzeichen.
func TestSearch(t *testing.T) {
	db := [][]string{
		{"DL1ABC", "A", "ja", "Max Muster; Weg 1, 12345 Ort", "Ort"},
		{"DL2ABC", "E", "ja", "Eva Beispiel", "Stadt"},
		{"DL10ABC", "A", "ja", "Lang Lang", "Dorf"},
		{"DK1ABC", "A", "ja", "Falsche Vorwahl", "X"},
		{"DL1ABD", "A", "ja", "Falscher Schluss", "X"},
		{"DL1A", "A", "ja", "Kurz", "X"},
		{"DL1AB", "A", "ja", "Zwei Buchstaben", "X"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			fmt.Fprint(w, `<form><input type="hidden" name="__VIEWSTATE" value="x"><input name="Text1"></form>`)
			return
		}
		r.ParseForm()
		pat := "^" + regexp.QuoteMeta(strings.ToUpper(r.Form.Get("Text1"))) + "$"
		if strings.Count(pat, `\*`) > 1 {
			pat = "^$"
		}
		pat = strings.ReplaceAll(pat, `\*`, ".?")
		re := regexp.MustCompile(pat)
		var b strings.Builder
		b.WriteString(`<table id="DG_RZ"><tr><th>Rufzeichen</th></tr>`)
		n := 0
		for _, row := range db {
			if re.MatchString(row[0]) {
				n++
				b.WriteString("<tr>")
				for _, c := range row {
					b.WriteString("<td>" + c + "</td>")
				}
				b.WriteString("</tr>")
			}
		}
		b.WriteString("</table>")
		if n == 0 {
			b.Reset()
			b.WriteString("<p>" + bnetzaNotFound + "</p>")
		}
		fmt.Fprint(w, b.String())
	}))
	defer srv.Close()
	c := newBNetzAClient(srv.URL)
	rows, failed, _, err := c.Search("DL*ABC")
	if err != nil || failed != 0 || len(rows) != 3 || rows[0].Call != "DL10ABC" || rows[1].Call != "DL1ABC" || rows[2].Call != "DL2ABC" {
		t.Fatal(rows, failed, err)
	}
	rows, _, _, err = c.Search("DL1A*")
	if err != nil || len(rows) != 4 || rows[0].Call != "DL1A" || rows[1].Call != "DL1AB" || rows[2].Call != "DL1ABC" || rows[3].Call != "DL1ABD" {
		t.Fatal(rows, err)
	}
	rows, _, _, _ = c.Search("DL?ABC")
	if len(rows) != 2 {
		t.Fatal(rows)
	}
	qrzCheck(rows, func(call string) (map[string]string, error) {
		if call == "DL1ABC" {
			return map[string]string{"fname": "Max", "name": "Muster", "addr2": "Ort", "country": "Germany"}, nil
		}
		return nil, errNotFound
	}, true)
	if rows[0].QRZ != "found" || rows[0].QRZName != "Max Muster" || rows[1].QRZ != "missing" {
		t.Fatal(rows)
	}
}

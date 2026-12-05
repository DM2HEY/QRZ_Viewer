"use strict";
const $ = id => document.getElementById(id);
let settings = {};
let busy = false;
let pending = null; // per UDP empfangen, während noch eine Abfrage läuft

function el(tag, text, attrs = {}) {
  const e = document.createElement(tag);
  if (text != null) e.textContent = text;
  for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v);
  return e;
}

async function api(path, body) {
  let r;
  try {
    r = await fetch(path, body === undefined ? {} : {
      method: "POST", headers: {"Content-Type": "application/json"}, body: JSON.stringify(body)
    });
  } catch {
    throw new Error("Keine Verbindung zum Programm. Bitte die App neu starten.");
  }
  const j = await r.json().catch(() => ({error: "Fehler " + r.status + ". Bitte die App neu starten."}));
  if (!r.ok) throw Object.assign(new Error(j.error || "Unbekannter Fehler"), {status: r.status});
  return j;
}

function status(text, isError) {
  $("status").hidden = !text;
  $("status").textContent = text || "";
  $("status").classList.toggle("error", !!isError);
}

/* ---------- Formatierung ---------- */
const yesNo = v => ({"1": "ja", "Y": "ja", "0": "nein", "N": "nein"})[(v || "").toUpperCase()] || "";
const date = v => {
  const m = /^(\d{4})-(\d\d)-(\d\d)(.*)$/.exec(v || "");
  if (!m) return v || "";
  return m[1] === "0000" ? "" : `${m[3]}.${m[2]}.${m[1]}${m[4]}`;
};

const geoNames = {
  user: "vom Funkamateur selbst eingetragen", geocode: "aus der Anschrift ermittelt",
  grid: "aus dem Locator (ungefähr)", zip: "aus der Postleitzahl (ungefähr)",
  state: "nur Mitte des Bundeslands/Staats (grob)", dxcc: "nur Mitte des DXCC-Gebiets (sehr grob)", none: "unbekannt"
};

function locatorToPos(loc) {
  loc = (loc || "").toUpperCase();
  if (!/^[A-R]{2}\d{2}([A-X]{2}(\d{2})?)?/.test(loc)) return null;
  const A = 65;
  let lon = (loc.charCodeAt(0) - A) * 20 - 180 + Number(loc[2]) * 2;
  let lat = (loc.charCodeAt(1) - A) * 10 - 90 + Number(loc[3]);
  let w = 2, h = 1;
  if (/^.{4}[A-X]{2}/.test(loc)) {
    w = 2 / 24; h = 1 / 24;
    lon += (loc.charCodeAt(4) - A) * w; lat += (loc.charCodeAt(5) - A) * h;
    if (/^.{6}\d\d/.test(loc)) { w /= 10; h /= 10; lon += Number(loc[6]) * w; lat += Number(loc[7]) * h; }
  }
  return {lat: lat + h / 2, lon: lon + w / 2};
}

function distance(a, b) {
  const R = 6371, r = Math.PI / 180;
  const p1 = a.lat * r, p2 = b.lat * r, dl = (b.lon - a.lon) * r;
  const h = Math.sin((p2 - p1) / 2) ** 2 + Math.cos(p1) * Math.cos(p2) * Math.sin(dl / 2) ** 2;
  const km = 2 * R * Math.asin(Math.min(1, Math.sqrt(h)));
  const az = Math.atan2(Math.sin(dl) * Math.cos(p2), Math.cos(p1) * Math.sin(p2) - Math.sin(p1) * Math.cos(p2) * Math.cos(dl)) / r;
  return {km, az: (az + 360) % 360, longKm: 2 * Math.PI * R - km};
}

function fillList(dl, rows) {
  dl.replaceChildren();
  for (const [k, v] of rows) {
    if (!v) continue;
    const dd = el("dd");
    dd.append(v);
    dl.append(el("dt", k), dd);
  }
  return dl.childElementCount > 0;
}

function link(text, href) {
  return el("a", text, {href, target: "_blank", rel: "noopener noreferrer"});
}
function webURL(v) {
  if (!v) return null;
  if (!/^[a-z][a-z0-9+.-]*:/i.test(v)) v = "http://" + v;
  try { const u = new URL(v); return /^https?:$/.test(u.protocol) ? u.href : null; } catch { return null; }
}

/* ---------- Karte ---------- */
const map = {pos: null, center: null, zoom: 11, home: 11, imgs: new Map()};
const project = (p, z) => {
  const n = 256 * 2 ** z, s = Math.sin(Math.max(-85, Math.min(85, p.lat)) * Math.PI / 180);
  return {x: (p.lon + 180) / 360 * n, y: (0.5 - Math.log((1 + s) / (1 - s)) / (4 * Math.PI)) * n};
};
const unproject = (x, y, z) => {
  const n = 256 * 2 ** z;
  return {lon: x / n * 360 - 180, lat: Math.atan(Math.sinh(Math.PI * (1 - 2 * y / n))) * 180 / Math.PI};
};

function drawMap() {
  const box = $("map"), w = box.clientWidth, h = box.clientHeight;
  if (!map.pos || !w) return;
  const z = map.zoom, c = project(map.center, z), left = Math.round(c.x - w / 2), top = Math.round(c.y - h / 2);
  const max = 2 ** z, used = new Set();
  for (let ty = Math.floor(top / 256); ty * 256 < top + h; ty++) {
    if (ty < 0 || ty >= max) continue;
    for (let tx = Math.floor(left / 256); tx * 256 < left + w; tx++) {
      const key = `${z}/${tx}/${ty}`;
      used.add(key);
      let img = map.imgs.get(key);
      if (!img) {
        img = el("img", null, {alt: "", src: `tile/${z}/${((tx % max) + max) % max}/${ty}.png`});
        img.onerror = () => { img.style.visibility = "hidden"; };
        map.imgs.set(key, img);
        $("tiles").append(img);
      }
      img.style.left = tx * 256 - left + "px";
      img.style.top = ty * 256 - top + "px";
    }
  }
  map.imgs.forEach((img, key) => { if (!used.has(key)) { img.remove(); map.imgs.delete(key); } });
  const m = project(map.pos, z);
  $("marker").style.left = m.x - left + "px";
  $("marker").style.top = m.y - top + "px";
}

function zoomMap(step, px, py) {
  const z = Math.max(2, Math.min(18, map.zoom + step));
  if (z === map.zoom || !map.pos) return;
  const box = $("map");
  const dx = px === undefined ? 0 : px - box.clientWidth / 2, dy = py === undefined ? 0 : py - box.clientHeight / 2;
  const c = project(map.center, map.zoom);
  const target = unproject(c.x + dx, c.y + dy, map.zoom);
  const t = project(target, z);
  map.center = unproject(t.x - dx, t.y - dy, z);
  map.zoom = z;
  drawMap();
}

(() => {
  const box = $("map");
  let last = null, wheelAt = 0;
  box.addEventListener("pointerdown", e => {
    if (e.target.closest("button, a")) return;
    last = {x: e.clientX, y: e.clientY};
    box.setPointerCapture(e.pointerId);
    box.classList.add("drag");
  });
  box.addEventListener("pointermove", e => {
    if (!last) return;
    const c = project(map.center, map.zoom);
    map.center = unproject(c.x - (e.clientX - last.x), c.y - (e.clientY - last.y), map.zoom);
    last = {x: e.clientX, y: e.clientY};
    drawMap();
  });
  const end = () => { last = null; box.classList.remove("drag"); };
  box.addEventListener("pointerup", end);
  box.addEventListener("pointercancel", end);
  box.addEventListener("wheel", e => {
    e.preventDefault();
    if (Date.now() - wheelAt < 200) return;
    wheelAt = Date.now();
    const r = box.getBoundingClientRect();
    zoomMap(e.deltaY < 0 ? 1 : -1, e.clientX - r.left, e.clientY - r.top);
  }, {passive: false});
  $("zin").onclick = () => zoomMap(1);
  $("zout").onclick = () => zoomMap(-1);
  $("zhome").onclick = () => { if (map.pos) { map.center = {...map.pos}; map.zoom = map.home; drawMap(); } };
  new ResizeObserver(drawMap).observe(box);
})();

/* ---------- Ergebnis ---------- */
let current = null;

function render(res) {
  current = res;
  const d = res.data, v = k => d[k] || "";
  $("empty").hidden = true;
  $("result").hidden = false;
  $("notes").replaceChildren(...res.notes.map(n => el("div", n, {class: "note"})));

  $("rCall").textContent = v("call").toUpperCase();
  let name = v("name_fmt") || [v("fname"), v("name")].filter(Boolean).join(" ");
  if (v("nickname") && !name.includes(v("nickname"))) name += ` („${v("nickname")}“)`;
  $("rName").textContent = name;
  const region = [v("zip"), v("addr2")].filter(Boolean).join(" ");
  $("rAddr").textContent = [v("attn") && "z. Hd. " + v("attn"), v("addr1"), region, v("state"), v("country")].filter(Boolean).join("\n");

  const chips = [
    v("grid") && "Locator " + v("grid"),
    v("class") && "Klasse " + v("class"),
    v("cqzone") && "CQ " + v("cqzone"), v("ituzone") && "ITU " + v("ituzone"),
    yesNo(v("lotw")) === "ja" && "LoTW ✓", yesNo(v("eqsl")) === "ja" && "eQSL ✓", yesNo(v("mqsl")) === "ja" && "Papier-QSL ✓"
  ].filter(Boolean);
  $("chips").replaceChildren(...chips.map(c => el("span", c, {class: "chip"})));
  placeBN();

  const links = [link("Seite auf QRZ.com", "https://www.qrz.com/db/" + encodeURI(v("call")))];
  const home = webURL(v("url"));
  if (home) links.push(link("Webseite", home));
  if (/^[^\s@?&]+@[^\s@?&]+$/.test(v("email"))) links.push(el("a", "E-Mail: " + v("email"), {href: "mailto:" + v("email")}));
  $("links").replaceChildren(...links);

  const groups = [
    ["QSL", [["QSL-Info / Manager", v("qslmgr")], ["LoTW", yesNo(v("lotw"))], ["eQSL", yesNo(v("eqsl"))], ["Papier-QSL", yesNo(v("mqsl"))]]],
    ["Station und Lizenz", [["Rufzeichen", v("call").toUpperCase()], ["Weitere Rufzeichen", v("aliases")],
      ["Früheres Rufzeichen", v("p_call")], ["Verweis von", v("xref")], ["Lizenzklasse", v("class")], ["Lizenzcodes", v("codes")],
      ["Gültig ab", date(v("efdate"))], ["Gültig bis", date(v("expdate"))], ["Geburtsjahr", v("born") === "0" ? "" : v("born")],
      ["Verwaltet von", v("user")]]],
    ["Gebiet und Zeit", [["DXCC-Land", v("land")], ["DXCC-Nummer", v("dxcc")], ["CQ-Zone", v("cqzone")], ["ITU-Zone", v("ituzone")],
      ["IOTA", v("iota")], ["County", v("county")], ["FIPS", v("fips")], ["MSA", v("MSA")], ["Vorwahlgebiet", v("AreaCode")],
      ["Zeitzone", v("TimeZone")], ["UTC-Abweichung", v("GMTOffset")], ["Sommerzeit üblich", yesNo(v("DST"))]]],
    ["QRZ-Eintrag", [["Aufrufe", v("u_views") && Number(v("u_views")).toLocaleString("de-DE")], ["Geändert", date(v("moddate"))],
      ["Seriennummer", v("serial")], ["Abfragen in 24 h", res.session.Count], ["XML-Abo bis", res.session.SubExp]]]
  ];
  $("groups").replaceChildren();
  for (const [title, rows] of groups) {
    const card = el("div", null, {class: "card"}), dl = el("dl");
    if (!fillList(dl, rows)) continue;
    card.append(el("h3", title), dl);
    $("groups").append(card);
  }

  // Standort
  let lat = parseFloat(v("lat")), lon = parseFloat(v("lon")), source = geoNames[v("geoloc")] || v("geoloc");
  let pos = Number.isFinite(lat) && Number.isFinite(lon) && !(lat === 0 && lon === 0) ? {lat, lon} : null;
  if (!pos) { pos = locatorToPos(v("grid")); if (pos) source = "aus dem Locator (ungefähr)"; }
  map.pos = pos;
  $("map").hidden = !pos;
  $("noMap").hidden = !!pos;
  const own = locatorToPos(settings.locator);
  const rows = [["Locator", v("grid")], ["Koordinaten", pos && `${pos.lat.toFixed(5)}, ${pos.lon.toFixed(5)}`], ["Genauigkeit", pos && source]];
  if (pos && own) {
    const x = distance(own, pos);
    rows.push(["Entfernung", `${Math.round(x.km).toLocaleString("de-DE")} km ab ${settings.locator}`]);
    if (x.km >= 1) rows.push(["Antennenrichtung", `${Math.round(x.az) % 360}° (langer Weg ${Math.round(x.az + 180) % 360}°, ${Math.round(x.longKm).toLocaleString("de-DE")} km)`]);
  }
  if (pos) rows.push(["Große Karte", link("Auf OpenStreetMap öffnen", `https://www.openstreetmap.org/?mlat=${pos.lat}&mlon=${pos.lon}#map=12/${pos.lat}/${pos.lon}`)]);
  fillList($("geo"), rows);
  if (pos) {
    map.center = {...pos};
    map.home = map.zoom = ({dxcc: 4, state: 6, zip: 11, grid: 11})[v("geoloc")] || 12;
    drawMap();
  }

  renderPhoto(webURL(v("image")));

  $("bioDate").textContent = v("biodate") ? "· Stand " + date(v("biodate")) : "";
  $("bio").hidden = !res.bio;
  $("bio").srcdoc = res.bio || "";
  $("noBio").hidden = !!res.bio;
  $("noBio").textContent = res.bioError ? "Bio konnte nicht geladen werden: " + res.bioError : "Keine Biografie hinterlegt.";
  window.scrollTo(0, 0);
}

function renderPhoto(url) {
  $("photoBtn").hidden = true;
  $("photo").removeAttribute("src");
  if (!url) return;
  $("photo").referrerPolicy = "no-referrer";
  $("photo").onload = () => { $("photoBtn").hidden = false; };
  $("photo").src = url;
  $("photoBtn").onclick = () => {
    $("lbImg").referrerPolicy = "no-referrer";
    $("lbImg").src = url;
    $("lbOpen").href = url;
    $("lightbox").showModal();
  };
}
$("lbClose").onclick = () => $("lightbox").close();

/* ---------- BNetzA ---------- */
let bn = null; // Prüfung zum aktuell angezeigten Rufzeichen

// Liefert den deutschen Teil eines Rufzeichens (DA bis DR), z. B. aus EA8/DL1ABC/P.
function germanCall(call) {
  return call.split("/").find(p => /^D[A-R]\d{1,4}[A-Z]{1,7}$/.test(p)) || null;
}

function placeBN() {
  document.querySelectorAll("a.bn").forEach(a => a.remove());
  if (!bn) return;
  const [mark, title] = {
    pending: ["…", "Prüfung läuft"],
    found: ["✔", `${bn.call} steht im Rufzeichenverzeichnis der Bundesnetzagentur`],
    notfound: ["✘", `${bn.call} steht nicht im Rufzeichenverzeichnis der Bundesnetzagentur`],
    unknown: ["?", "Prüfung nicht möglich: " + bn.error]
  }[bn.status];
  const a = el("a", "BNetzA", {
    class: "chip bn " + ({found: "ok", notfound: "fail"}[bn.status] || ""),
    href: "bnetza?call=" + encodeURIComponent(bn.call), target: "_blank", rel: "noopener",
    title: title + ". Klicken öffnet die Abfrage bei der Bundesnetzagentur."
  });
  a.append(el("b", mark));
  $($("solo").hidden ? "chips" : "soloChips").prepend(a);
  if (!$("solo").hidden) renderSolo();
}

// Ansicht ohne QRZ.com-Daten: zeigt den Eintrag der Bundesnetzagentur.
function renderSolo() {
  const e = (bn && bn.status === "found" && bn.entry) || null;
  // "Name; Anschrift" - bei Widerspruch des Inhabers steht nur der Name da.
  const [name, ...addr] = e ? e.holder.split(";") : [""];
  $("soloName").textContent = name.trim();
  fillList($("soloData"), e ? [
    ["Klasse", e.class], ["Anschrift", addr.join(";").trim()], ["Betriebsort", e.location],
    ["Pers. Rufzeichen", e.personal]
  ] : []);
  $("soloSource").hidden = !e;
  const missing = !!bn && bn.qrzMissing;
  $("soloNote").hidden = !(e || missing);
  $("soloNote").textContent = "Keine QRZ.com-Daten gefunden";
  // Die allgemeine Meldung entfällt, wenn der Vermerk sie ersetzt.
  // Andere Fehler (z. B. Anmeldung) bleiben sichtbar.
  if (missing) status("");
}

// Läuft parallel zur QRZ-Abfrage.
function checkBN(call) {
  const german = germanCall(call);
  const mine = bn = german ? {call: german, status: "pending"} : null;
  placeBN(); // entfernt auch das Feld der vorigen Abfrage
  if (!mine) return;
  api("api/bnetza?call=" + encodeURIComponent(german))
    .then(r => { Object.assign(mine, r); if (bn === mine && r.history) renderHistory(r.history); })
    .catch(e => Object.assign(mine, {status: "unknown", error: e.message}))
    .finally(() => { if (bn === mine) placeBN(); });
}

/* ---------- Suche ---------- */
function renderHistory(list) {
  settings.history = list;
  $("history").hidden = !list.length;
  $("history").replaceChildren(el("span", "Zuletzt:"), ...list.map(c => {
    const b = el("button", c, {type: "button"});
    b.onclick = () => lookup(c);
    return b;
  }));
}

async function lookup(call) {
  call = call.trim().toUpperCase().replace(/Ø/g, "0");
  if (!call) return;
  if (busy) return;
  if (/[*?]/.test(call)) return wildcard(call);
  $("wild").hidden = true;
  busy = true;
  $("go").disabled = true;
  $("call").value = call;
  status(`Frage ${call} bei QRZ.com ab …`);
  // alte Anzeige ausblenden, damit das BNetzA-Ergebnis nicht beim falschen Rufzeichen steht
  $("result").hidden = true;
  $("solo").hidden = true;
  $("empty").hidden = true;
  current = null;
  checkBN(call);
  try {
    const res = await api("api/lookup?call=" + encodeURIComponent(call));
    status("");
    renderHistory(res.history);
    render(res);
  } catch (e) {
    status(e.message, true);
    if (bn) { // deutsche Rufzeichen auch ohne QRZ-Daten anzeigen
      $("soloCall").textContent = bn.call;
      $("solo").hidden = false;
      bn.qrzMissing = e.status === 404;
      placeBN();
    } else {
      $("empty").hidden = false;
    }
  } finally {
    busy = false;
    $("go").disabled = false;
    $("call").select();
    const next = pending;
    pending = null;
    if (next && next !== call) lookup(next);
  }
}
/* ---------- Wildcard-Suche ---------- */
async function wildcard(pattern) {
  busy = true;
  $("go").disabled = true;
  $("call").value = pattern;
  status(`Suche ${pattern} im Verzeichnis der Bundesnetzagentur und bei QRZ.com …`);
  for (const id of ["result", "solo", "empty", "wild"]) $(id).hidden = true;
  current = null;
  bn = null;
  placeBN();
  try {
    const r = await api("api/wildcard?q=" + encodeURIComponent(pattern));
    status("");
    renderWildcard(r);
  } catch (e) {
    status(e.message, true);
    $("empty").hidden = false;
  } finally {
    busy = false;
    $("go").disabled = false;
    $("call").select();
  }
}

function renderWildcard(r) {
  $("wildPattern").textContent = r.pattern;
  const rows = r.results;
  const lines = [];
  if (!rows.length) lines.push("Keine Treffer im Verzeichnis der Bundesnetzagentur.");
  else lines.push(`${r.total} Treffer im Verzeichnis der Bundesnetzagentur` +
    (r.total > rows.length ? `, angezeigt werden die ersten ${rows.length}. Bitte das Muster genauer fassen.` : "."));
  if (rows.length && r.qrzReady) lines.push(`Bei QRZ.com abgeglichen: ${r.qrzChecked}${r.qrzChecked < rows.length ? " (die übrigen per Klick)" : ""}.`);
  if (rows.length && !r.qrzReady) lines.push("Der Abgleich mit QRZ.com ist nicht möglich: Bitte Benutzername und Passwort in den Einstellungen eintragen.");
  if (r.incomplete) lines.push("Rufzeichen mit sehr langen Endungen werden bei so allgemeinen Mustern nicht erfasst. Mit mehr festen Zeichen wird die Suche vollständiger.");
  if (r.failed) lines.push("Hinweis: Ein Teil der Abfragen bei der Bundesnetzagentur ist fehlgeschlagen, die Liste kann unvollständig sein.");
  $("wildInfo").textContent = lines.join(" ");
  const mark = (cls, sym, title) => { const s = el("span", sym, {class: "mk " + cls, title}); return s; };
  const qrzMark = row => ({
    found: mark("ok", "✔", "Bei QRZ.com eingetragen" + (row.qrzName ? ": " + row.qrzName : "")),
    missing: mark("fail", "✘", "Bei QRZ.com nicht eingetragen"),
    unknown: mark("", "?", "Abgleich mit QRZ.com nicht möglich"),
    skipped: mark("", "–", "Nicht abgeglichen. Beim Anklicken wird bei QRZ.com abgefragt.")
  })[row.qrz];
  const body = $("wildTable").tBodies[0];
  body.replaceChildren(...rows.map(row => {
    const tr = el("tr");
    const b = el("button", row.call, {type: "button", class: "wcall", title: "Rufzeichen abfragen"});
    b.onclick = () => { $("call").value = row.call; lookup(row.call); };
    const holder = row.holder.split(";")[0].trim();
    const td = (...c) => { const t = el("td"); t.append(...c); return t; };
    tr.append(td(b), td(row.qrzName || holder), td(row.qrzPlace || row.location), td(row.class),
      td(mark("ok", "✔", "Im Rufzeichenverzeichnis der Bundesnetzagentur")), td(qrzMark(row)));
    return tr;
  }));
  $("wildTable").hidden = !rows.length;
  $("wild").hidden = false;
}

$("search").onsubmit = e => { e.preventDefault(); lookup($("call").value); };

/* ---------- Freitextsuche ---------- */
// Die XML-Schnittstelle kennt nur Rufzeichen. Name/Adresse und Biografie
// durchsucht QRZ.com nur auf der Webseite (Anmeldung im Browser des Geräts).
$("openFind").onclick = () => { $("find").showModal(); $("fText").select(); };
$("fClose").onclick = () => $("find").close();
$("findForm").onsubmit = e => {
  e.preventDefault();
  const query = $("fText").value.trim();
  if (!query) return;
  const mode = document.querySelector("input[name=fMode]:checked").value;
  Android.search(query, mode); // öffnet den Browser des Geräts
  $("find").close();
};

/* ---------- Einstellungen ---------- */
const systemDark = matchMedia("(prefers-color-scheme: dark)");
const THEMES = {light: "#ffffff", dark: "#1b212a", neono: "#17151a", startrek: "#000000", gamer: "#2a0f45"};
function applyTheme(theme) {
  const name = theme in THEMES ? theme : (systemDark.matches ? "dark" : "light");
  document.documentElement.dataset.theme = name;
  $("themeColor").content = THEMES[name];
}
systemDark.addEventListener("change", () => applyTheme(settings.theme));
function showHistoryCount(n) {
  $("sHistoryCount").textContent = n ? `${n} Rufzeichen gespeichert` : "Verlauf ist leer";
  $("sClearHistory").disabled = !n;
}
function showSettings(s) {
  settings = s;
  applyTheme(s.theme);
  $("sTheme").value = s.theme;
  $("sKeepOn").checked = s.keepScreenOn;
  $("sUdpAddr").value = s.udpAddr;
  $("sUdpPort").value = s.udpPort;
  $("udpOn").checked = s.udpEnabled;
  showHistoryCount(s.history.length);
  $("sIPs").textContent = s.ips.length ? s.ips.map(i => `${i.ip} (${i.name})`).join(", ") : "keine Netzwerkverbindung";
  $("sFwdOn").checked = s.fwdEnabled;
  $("sFwdAddr").value = s.fwdAddr;
  $("sFwdPort").value = s.fwdPort;
  $("sMqttOn").checked = s.mqttEnabled;
  $("sMqttHost").value = s.mqttHost;
  $("sMqttPort").value = s.mqttPort;
  $("sMqttTLS").checked = s.mqttTLS;
  $("sMqttUser").value = s.mqttUser;
  $("sMqttPass").value = "";
  $("sMqttPass").placeholder = s.mqttHasPassword ? "gespeichert" : "";
  $("sMqttTopic").value = s.mqttTopic;
  $("sRepo").value = s.updateRepo;
  $("sUpdStart").checked = s.updateOnStart;
  $("sVersion").textContent = "Installiert: Version " + s.version;
  $("sUser").value = s.username;
  $("sPass").value = "";
  $("sPass").placeholder = s.hasPassword ? "gespeichert – leer lassen, um es zu behalten" : "";
  $("sLoc").value = s.locator;
  $("emptyHint").textContent = s.hasPassword ? "" : "Trage zuerst oben rechts unter „Einstellungen“ deine QRZ.com-Zugangsdaten ein.";
}
function message(text, isError) {
  $("sMsg").textContent = text;
  $("sMsg").classList.toggle("error", !!isError);
}
async function saveSettings(remove) {
  const s = await api("api/settings", {
    username: $("sUser").value, password: $("sPass").value, locator: $("sLoc").value, delete: !!remove,
    theme: $("sTheme").value, udpAddr: $("sUdpAddr").value, udpPort: Number($("sUdpPort").value),
    keepScreenOn: $("sKeepOn").checked,
    fwdEnabled: $("sFwdOn").checked, fwdAddr: $("sFwdAddr").value, fwdPort: Number($("sFwdPort").value),
    mqttEnabled: $("sMqttOn").checked, mqttHost: $("sMqttHost").value, mqttPort: Number($("sMqttPort").value),
    mqttTLS: $("sMqttTLS").checked, mqttUser: $("sMqttUser").value, mqttPassword: $("sMqttPass").value,
    mqttTopic: $("sMqttTopic").value, updateRepo: $("sRepo").value, updateOnStart: $("sUpdStart").checked
  });
  showSettings(s);
  if (current) render(current);
}
function showTab(name) {
  document.querySelectorAll("#settings .tabs button").forEach(b => b.classList.toggle("active", b.dataset.tab === name));
  document.querySelectorAll("#settings .tab").forEach(p => { p.hidden = p.dataset.panel !== name; });
}
document.querySelectorAll("#settings .tabs button").forEach(b => { b.onclick = () => showTab(b.dataset.tab); });
$("openSettings").onclick = () => { showTab("general"); showSettings(settings); message(""); $("settings").showModal(); };
$("sClearHistory").onclick = async () => {
  try {
    // nur den Verlauf übernehmen, nicht gespeicherte Eingaben bleiben stehen
    settings = await api("api/history/clear", {});
    renderHistory(settings.history);
    showHistoryCount(0);
    message("Verlauf gelöscht.");
  } catch (e) {
    message(e.message, true);
  }
};
$("sClose").onclick = () => $("settings").close();
$("sTheme").onchange = () => applyTheme($("sTheme").value); // Vorschau
$("settings").addEventListener("close", () => applyTheme(settings.theme));
$("sShow").onchange = () => { $("sPass").type = $("sShow").checked ? "text" : "password"; };
$("settingsForm").onsubmit = async e => {
  e.preventDefault();
  try { await saveSettings(); message("Gespeichert."); } catch (err) { message(err.message, true); }
};
$("sTest").onclick = async () => {
  $("sTest").disabled = true;
  try {
    await saveSettings();
    message("Gespeichert. Anmeldung läuft …");
    const {session} = await api("api/test", {});
    const sub = session.SubExp === "non-subscriber" ? "kein XML-Abonnement (eingeschränkte Daten)" : "XML-Abo bis " + (session.SubExp || "unbekannt");
    message(`Anmeldung erfolgreich: ${sub}.` + (session.Message ? " " + session.Message : ""));
  } catch (err) {
    message(err.message, true);
  } finally {
    $("sTest").disabled = false;
  }
};
$("sDelete").onclick = async () => {
  try { await saveSettings(true); message("Zugangsdaten gelöscht."); } catch (err) { message(err.message, true); }
};

$("sMqttTest").onclick = async () => {
  $("sMqttTest").disabled = true;
  try {
    await saveSettings();
    message("Gespeichert. MQTT wird getestet …");
    const r = await api("api/mqtt/test", {});
    message(`MQTT-Testnachricht an „${r.topic}“ gesendet.`);
  } catch (err) {
    message(err.message, true);
  } finally {
    $("sMqttTest").disabled = false;
  }
};

/* ---------- Updates ---------- */
function showUpdate(r) {
  $("update").hidden = !r.newer;
  if (r.newer) $("update").replaceChildren(`Neue Version ${r.latest} verfügbar (installiert: ${r.current}). `,
    link("Zum Download", r.url));
}
$("sUpdCheck").onclick = async () => {
  $("sUpdCheck").disabled = true;
  try {
    await saveSettings();
    message("Suche nach Updates …");
    const r = await api("api/update");
    showUpdate(r);
    message(r.newer ? `Neue Version ${r.latest} verfügbar. Der Link steht oben im Hauptfenster.`
      : `Du nutzt die aktuelle Version (${r.current}).`);
  } catch (err) {
    message(err.message, true);
  } finally {
    $("sUpdCheck").disabled = false;
  }
};

/* ---------- UDP ---------- */
function udpStatus(text, cls) {
  $("udpState").textContent = text;
  $("udpState").className = cls || "";
}
$("udpOn").onchange = async () => {
  try {
    settings = await api("api/udp", {enabled: $("udpOn").checked});
  } catch (e) {
    udpStatus(e.message, "error");
  }
};
function onEvent(ev) {
  if (ev.type === "info") {
    $("udpInfo").textContent = ev.text;
    $("udpInfo").className = ev.error ? "error" : "";
  } else if (ev.type === "status") {
    $("udpOn").checked = ev.enabled;
    udpStatus(ev.text, ev.error ? "error" : ev.listening ? "on" : "");
  } else if (ev.type === "call" && $("udpOn").checked) {
    udpStatus(`${ev.call} empfangen (${ev.source}, ${new Date().toLocaleTimeString("de-DE")})`, "on");
    if (busy) pending = ev.call; else lookup(ev.call);
  }
}

/* ---------- Start ---------- */
(async () => {
  try {
    const s = await api("api/settings");
    showSettings(s);
    renderHistory(s.history);
    // meldet dem Programm, dass das Fenster offen ist, und empfängt UDP-Ereignisse
    new EventSource("api/alive").onmessage = e => onEvent(JSON.parse(e.data));
    $("call").focus();
    // Beim Start still prüfen; Fehler stören hier nicht.
    if (s.updateOnStart && s.updateRepo) api("api/update").then(showUpdate).catch(() => {});
  } catch (e) {
    status(e.message, true);
  }
})();

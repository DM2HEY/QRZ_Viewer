"use strict";
var __assign = (this && this.__assign) || function () {
    __assign = Object.assign || function(t) {
        for (var s, i = 1, n = arguments.length; i < n; i++) {
            s = arguments[i];
            for (var p in s) if (Object.prototype.hasOwnProperty.call(s, p))
                t[p] = s[p];
        }
        return t;
    };
    return __assign.apply(this, arguments);
};
var __awaiter = (this && this.__awaiter) || function (thisArg, _arguments, P, generator) {
    function adopt(value) { return value instanceof P ? value : new P(function (resolve) { resolve(value); }); }
    return new (P || (P = Promise))(function (resolve, reject) {
        function fulfilled(value) { try { step(generator.next(value)); } catch (e) { reject(e); } }
        function rejected(value) { try { step(generator["throw"](value)); } catch (e) { reject(e); } }
        function step(result) { result.done ? resolve(result.value) : adopt(result.value).then(fulfilled, rejected); }
        step((generator = generator.apply(thisArg, _arguments || [])).next());
    });
};
var __generator = (this && this.__generator) || function (thisArg, body) {
    var _ = { label: 0, sent: function() { if (t[0] & 1) throw t[1]; return t[1]; }, trys: [], ops: [] }, f, y, t, g = Object.create((typeof Iterator === "function" ? Iterator : Object).prototype);
    return g.next = verb(0), g["throw"] = verb(1), g["return"] = verb(2), typeof Symbol === "function" && (g[Symbol.iterator] = function() { return this; }), g;
    function verb(n) { return function (v) { return step([n, v]); }; }
    function step(op) {
        if (f) throw new TypeError("Generator is already executing.");
        while (g && (g = 0, op[0] && (_ = 0)), _) try {
            if (f = 1, y && (t = op[0] & 2 ? y["return"] : op[0] ? y["throw"] || ((t = y["return"]) && t.call(y), 0) : y.next) && !(t = t.call(y, op[1])).done) return t;
            if (y = 0, t) op = [op[0] & 2, t.value];
            switch (op[0]) {
                case 0: case 1: t = op; break;
                case 4: _.label++; return { value: op[1], done: false };
                case 5: _.label++; y = op[1]; op = [0]; continue;
                case 7: op = _.ops.pop(); _.trys.pop(); continue;
                default:
                    if (!(t = _.trys, t = t.length > 0 && t[t.length - 1]) && (op[0] === 6 || op[0] === 2)) { _ = 0; continue; }
                    if (op[0] === 3 && (!t || (op[1] > t[0] && op[1] < t[3]))) { _.label = op[1]; break; }
                    if (op[0] === 6 && _.label < t[1]) { _.label = t[1]; t = op; break; }
                    if (t && _.label < t[2]) { _.label = t[2]; _.ops.push(op); break; }
                    if (t[2]) _.ops.pop();
                    _.trys.pop(); continue;
            }
            op = body.call(thisArg, _);
        } catch (e) { op = [6, e]; y = 0; } finally { f = t = 0; }
        if (op[0] & 5) throw op[1]; return { value: op[0] ? op[1] : void 0, done: true };
    }
};
var __spreadArray = (this && this.__spreadArray) || function (to, from, pack) {
    if (pack || arguments.length === 2) for (var i = 0, l = from.length, ar; i < l; i++) {
        if (ar || !(i in from)) {
            if (!ar) ar = Array.prototype.slice.call(from, 0, i);
            ar[i] = from[i];
        }
    }
    return to.concat(ar || Array.prototype.slice.call(from));
};
var $ = function (id) { return document.getElementById(id); };
var settings = {};
var busy = false;
var pending = null; // per UDP empfangen, während noch eine Abfrage läuft
function el(tag, text, attrs) {
    if (attrs === void 0) { attrs = {}; }
    var e = document.createElement(tag);
    if (text != null)
        e.textContent = text;
    for (var _i = 0, _a = Object.entries(attrs); _i < _a.length; _i++) {
        var _b = _a[_i], k = _b[0], v = _b[1];
        e.setAttribute(k, v);
    }
    return e;
}
function api(path, body) {
    return __awaiter(this, void 0, void 0, function () {
        var r, _a, j;
        return __generator(this, function (_b) {
            switch (_b.label) {
                case 0:
                    _b.trys.push([0, 2, , 3]);
                    return [4 /*yield*/, fetch(path, body === undefined ? {} : {
                            method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body)
                        })];
                case 1:
                    r = _b.sent();
                    return [3 /*break*/, 3];
                case 2:
                    _a = _b.sent();
                    throw new Error("Keine Verbindung zum Programm. Bitte die App neu starten.");
                case 3: return [4 /*yield*/, r.json().catch(function () { return ({ error: "Fehler " + r.status + ". Bitte die App neu starten." }); })];
                case 4:
                    j = _b.sent();
                    if (!r.ok)
                        throw Object.assign(new Error(j.error || "Unbekannter Fehler"), { status: r.status });
                    return [2 /*return*/, j];
            }
        });
    });
}
function status(text, isError) {
    $("status").hidden = !text;
    $("status").textContent = text || "";
    $("status").classList.toggle("error", !!isError);
}
/* ---------- Formatierung ---------- */
var yesNo = function (v) { return ({ "1": "ja", "Y": "ja", "0": "nein", "N": "nein" })[(v || "").toUpperCase()] || ""; };
var date = function (v) {
    var m = /^(\d{4})-(\d\d)-(\d\d)(.*)$/.exec(v || "");
    if (!m)
        return v || "";
    return m[1] === "0000" ? "" : "".concat(m[3], ".").concat(m[2], ".").concat(m[1]).concat(m[4]);
};
var geoNames = {
    user: "vom Funkamateur selbst eingetragen", geocode: "aus der Anschrift ermittelt",
    grid: "aus dem Locator (ungefähr)", zip: "aus der Postleitzahl (ungefähr)",
    state: "nur Mitte des Bundeslands/Staats (grob)", dxcc: "nur Mitte des DXCC-Gebiets (sehr grob)", none: "unbekannt"
};
function locatorToPos(loc) {
    loc = (loc || "").toUpperCase();
    if (!/^[A-R]{2}\d{2}([A-X]{2}(\d{2})?)?/.test(loc))
        return null;
    var A = 65;
    var lon = (loc.charCodeAt(0) - A) * 20 - 180 + Number(loc[2]) * 2;
    var lat = (loc.charCodeAt(1) - A) * 10 - 90 + Number(loc[3]);
    var w = 2, h = 1;
    if (/^.{4}[A-X]{2}/.test(loc)) {
        w = 2 / 24;
        h = 1 / 24;
        lon += (loc.charCodeAt(4) - A) * w;
        lat += (loc.charCodeAt(5) - A) * h;
        if (/^.{6}\d\d/.test(loc)) {
            w /= 10;
            h /= 10;
            lon += Number(loc[6]) * w;
            lat += Number(loc[7]) * h;
        }
    }
    return { lat: lat + h / 2, lon: lon + w / 2 };
}
function distance(a, b) {
    var R = 6371, r = Math.PI / 180;
    var p1 = a.lat * r, p2 = b.lat * r, dl = (b.lon - a.lon) * r;
    var h = Math.pow(Math.sin((p2 - p1) / 2), 2) + Math.cos(p1) * Math.cos(p2) * Math.pow(Math.sin(dl / 2), 2);
    var km = 2 * R * Math.asin(Math.min(1, Math.sqrt(h)));
    var az = Math.atan2(Math.sin(dl) * Math.cos(p2), Math.cos(p1) * Math.sin(p2) - Math.sin(p1) * Math.cos(p2) * Math.cos(dl)) / r;
    return { km: km, az: (az + 360) % 360, longKm: 2 * Math.PI * R - km };
}
function fillList(dl, rows) {
    dl.replaceChildren();
    for (var _i = 0, rows_1 = rows; _i < rows_1.length; _i++) {
        var _a = rows_1[_i], k = _a[0], v = _a[1];
        if (!v)
            continue;
        var dd = el("dd");
        dd.append(v);
        dl.append(el("dt", k), dd);
    }
    return dl.childElementCount > 0;
}
function link(text, href) {
    return el("a", text, { href: href, target: "_blank", rel: "noopener noreferrer" });
}
function webURL(v) {
    if (!v)
        return null;
    if (!/^[a-z][a-z0-9+.-]*:/i.test(v))
        v = "http://" + v;
    try {
        var u = new URL(v);
        return /^https?:$/.test(u.protocol) ? u.href : null;
    }
    catch (_a) {
        return null;
    }
}
/* ---------- Karte ---------- */
var map = { pos: null, center: null, zoom: 11, home: 11, imgs: new Map() };
var project = function (p, z) {
    var n = 256 * Math.pow(2, z), s = Math.sin(Math.max(-85, Math.min(85, p.lat)) * Math.PI / 180);
    return { x: (p.lon + 180) / 360 * n, y: (0.5 - Math.log((1 + s) / (1 - s)) / (4 * Math.PI)) * n };
};
var unproject = function (x, y, z) {
    var n = 256 * Math.pow(2, z);
    return { lon: x / n * 360 - 180, lat: Math.atan(Math.sinh(Math.PI * (1 - 2 * y / n))) * 180 / Math.PI };
};
function drawMap() {
    var box = $("map"), w = box.clientWidth, h = box.clientHeight;
    if (!map.pos || !w)
        return;
    var z = map.zoom, c = project(map.center, z), left = Math.round(c.x - w / 2), top = Math.round(c.y - h / 2);
    var max = Math.pow(2, z), used = new Set();
    for (var ty = Math.floor(top / 256); ty * 256 < top + h; ty++) {
        if (ty < 0 || ty >= max)
            continue;
        var _loop_1 = function (tx) {
            var key = "".concat(z, "/").concat(tx, "/").concat(ty);
            used.add(key);
            var img = map.imgs.get(key);
            if (!img) {
                img = el("img", null, { alt: "", src: "tile/".concat(z, "/").concat(((tx % max) + max) % max, "/").concat(ty, ".png") });
                img.onerror = function () { img.style.visibility = "hidden"; };
                map.imgs.set(key, img);
                $("tiles").append(img);
            }
            img.style.left = tx * 256 - left + "px";
            img.style.top = ty * 256 - top + "px";
        };
        for (var tx = Math.floor(left / 256); tx * 256 < left + w; tx++) {
            _loop_1(tx);
        }
    }
    map.imgs.forEach(function (img, key) { if (!used.has(key)) {
        img.remove();
        map.imgs.delete(key);
    } });
    var m = project(map.pos, z);
    $("marker").style.left = m.x - left + "px";
    $("marker").style.top = m.y - top + "px";
}
function zoomMap(step, px, py) {
    var z = Math.max(2, Math.min(18, map.zoom + step));
    if (z === map.zoom || !map.pos)
        return;
    var box = $("map");
    var dx = px === undefined ? 0 : px - box.clientWidth / 2, dy = py === undefined ? 0 : py - box.clientHeight / 2;
    var c = project(map.center, map.zoom);
    var target = unproject(c.x + dx, c.y + dy, map.zoom);
    var t = project(target, z);
    map.center = unproject(t.x - dx, t.y - dy, z);
    map.zoom = z;
    drawMap();
}
(function () {
    var box = $("map");
    var last = null, wheelAt = 0;
    box.addEventListener("pointerdown", function (e) {
        if (e.target.closest("button, a"))
            return;
        last = { x: e.clientX, y: e.clientY };
        box.setPointerCapture(e.pointerId);
        box.classList.add("drag");
    });
    box.addEventListener("pointermove", function (e) {
        if (!last)
            return;
        var c = project(map.center, map.zoom);
        map.center = unproject(c.x - (e.clientX - last.x), c.y - (e.clientY - last.y), map.zoom);
        last = { x: e.clientX, y: e.clientY };
        drawMap();
    });
    var end = function () { last = null; box.classList.remove("drag"); };
    box.addEventListener("pointerup", end);
    box.addEventListener("pointercancel", end);
    box.addEventListener("wheel", function (e) {
        e.preventDefault();
        if (Date.now() - wheelAt < 200)
            return;
        wheelAt = Date.now();
        var r = box.getBoundingClientRect();
        zoomMap(e.deltaY < 0 ? 1 : -1, e.clientX - r.left, e.clientY - r.top);
    }, { passive: false });
    $("zin").onclick = function () { return zoomMap(1); };
    $("zout").onclick = function () { return zoomMap(-1); };
    $("zhome").onclick = function () { if (map.pos) {
        map.center = __assign({}, map.pos);
        map.zoom = map.home;
        drawMap();
    } };
    new ResizeObserver(drawMap).observe(box);
})();
/* ---------- Ergebnis ---------- */
var current = null;
function render(res) {
    var _a, _b, _c;
    current = res;
    var d = res.data, v = function (k) { return d[k] || ""; };
    $("empty").hidden = true;
    $("result").hidden = false;
    (_a = $("notes")).replaceChildren.apply(_a, res.notes.map(function (n) { return el("div", n, { class: "note" }); }));
    $("rCall").textContent = v("call").toUpperCase();
    var name = v("name_fmt") || [v("fname"), v("name")].filter(Boolean).join(" ");
    if (v("nickname") && !name.includes(v("nickname")))
        name += " (\u201E".concat(v("nickname"), "\u201C)");
    $("rName").textContent = name;
    var region = [v("zip"), v("addr2")].filter(Boolean).join(" ");
    $("rAddr").textContent = [v("attn") && "z. Hd. " + v("attn"), v("addr1"), region, v("state"), v("country")].filter(Boolean).join("\n");
    var chips = [
        v("grid") && "Locator " + v("grid"),
        v("class") && "Klasse " + v("class"),
        v("cqzone") && "CQ " + v("cqzone"), v("ituzone") && "ITU " + v("ituzone"),
        yesNo(v("lotw")) === "ja" && "LoTW ✓", yesNo(v("eqsl")) === "ja" && "eQSL ✓", yesNo(v("mqsl")) === "ja" && "Papier-QSL ✓"
    ].filter(Boolean);
    (_b = $("chips")).replaceChildren.apply(_b, chips.map(function (c) { return el("span", c, { class: "chip" }); }));
    placeBN();
    var links = [link("Seite auf QRZ.com", "https://www.qrz.com/db/" + encodeURI(v("call")))];
    var home = webURL(v("url"));
    if (home)
        links.push(link("Webseite", home));
    if (/^[^\s@?&]+@[^\s@?&]+$/.test(v("email")))
        links.push(el("a", "E-Mail: " + v("email"), { href: "mailto:" + v("email") }));
    (_c = $("links")).replaceChildren.apply(_c, links);
    var groups = [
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
    for (var _i = 0, groups_1 = groups; _i < groups_1.length; _i++) {
        var _d = groups_1[_i], title = _d[0], rows_2 = _d[1];
        var card = el("div", null, { class: "card" }), dl = el("dl");
        if (!fillList(dl, rows_2))
            continue;
        card.append(el("h3", title), dl);
        $("groups").append(card);
    }
    // Standort
    var lat = parseFloat(v("lat")), lon = parseFloat(v("lon")), source = geoNames[v("geoloc")] || v("geoloc");
    var pos = Number.isFinite(lat) && Number.isFinite(lon) && !(lat === 0 && lon === 0) ? { lat: lat, lon: lon } : null;
    if (!pos) {
        pos = locatorToPos(v("grid"));
        if (pos)
            source = "aus dem Locator (ungefähr)";
    }
    map.pos = pos;
    $("map").hidden = !pos;
    $("noMap").hidden = !!pos;
    var own = locatorToPos(settings.locator);
    var rows = [["Locator", v("grid")], ["Koordinaten", pos && "".concat(pos.lat.toFixed(5), ", ").concat(pos.lon.toFixed(5))], ["Genauigkeit", pos && source]];
    if (pos && own) {
        var x = distance(own, pos);
        rows.push(["Entfernung", "".concat(Math.round(x.km).toLocaleString("de-DE"), " km ab ").concat(settings.locator)]);
        if (x.km >= 1)
            rows.push(["Antennenrichtung", "".concat(Math.round(x.az) % 360, "\u00B0 (langer Weg ").concat(Math.round(x.az + 180) % 360, "\u00B0, ").concat(Math.round(x.longKm).toLocaleString("de-DE"), " km)")]);
    }
    if (pos)
        rows.push(["Große Karte", link("Auf OpenStreetMap öffnen", "https://www.openstreetmap.org/?mlat=".concat(pos.lat, "&mlon=").concat(pos.lon, "#map=12/").concat(pos.lat, "/").concat(pos.lon))]);
    fillList($("geo"), rows);
    if (pos) {
        map.center = __assign({}, pos);
        map.home = map.zoom = ({ dxcc: 4, state: 6, zip: 11, grid: 11 })[v("geoloc")] || 12;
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
    if (!url)
        return;
    $("photo").referrerPolicy = "no-referrer";
    $("photo").onload = function () { $("photoBtn").hidden = false; };
    $("photo").src = url;
    $("photoBtn").onclick = function () {
        $("lbImg").referrerPolicy = "no-referrer";
        $("lbImg").src = url;
        $("lbOpen").href = url;
        $("lightbox").showModal();
    };
}
$("lbClose").onclick = function () { return $("lightbox").close(); };
/* ---------- BNetzA ---------- */
var bn = null; // Prüfung zum aktuell angezeigten Rufzeichen
// Liefert den deutschen Teil eines Rufzeichens (DA bis DR), z. B. aus EA8/DL1ABC/P.
function germanCall(call) {
    return call.split("/").find(function (p) { return /^D[A-R]\d{1,4}[A-Z]{1,7}$/.test(p); }) || null;
}
function placeBN() {
    document.querySelectorAll("a.bn").forEach(function (a) { return a.remove(); });
    if (!bn)
        return;
    var _a = {
        pending: ["…", "Prüfung läuft"],
        found: ["✔", "".concat(bn.call, " steht im Rufzeichenverzeichnis der Bundesnetzagentur")],
        notfound: ["✘", "".concat(bn.call, " steht nicht im Rufzeichenverzeichnis der Bundesnetzagentur")],
        unknown: ["?", "Prüfung nicht möglich: " + bn.error]
    }[bn.status], mark = _a[0], title = _a[1];
    var a = el("a", "BNetzA", {
        class: "chip bn " + ({ found: "ok", notfound: "fail" }[bn.status] || ""),
        href: "bnetza?call=" + encodeURIComponent(bn.call), target: "_blank", rel: "noopener",
        title: title + ". Klicken öffnet die Abfrage bei der Bundesnetzagentur."
    });
    a.append(el("b", mark));
    $($("solo").hidden ? "chips" : "soloChips").prepend(a);
    if (!$("solo").hidden)
        renderSolo();
}
// Ansicht ohne QRZ.com-Daten: zeigt den Eintrag der Bundesnetzagentur.
function renderSolo() {
    var e = (bn && bn.status === "found" && bn.entry) || null;
    // "Name; Anschrift" - bei Widerspruch des Inhabers steht nur der Name da.
    var _a = e ? e.holder.split(";") : [""], name = _a[0], addr = _a.slice(1);
    $("soloName").textContent = name.trim();
    fillList($("soloData"), e ? [
        ["Klasse", e.class], ["Anschrift", addr.join(";").trim()], ["Betriebsort", e.location],
        ["Pers. Rufzeichen", e.personal]
    ] : []);
    $("soloSource").hidden = !e;
    var missing = !!bn && bn.qrzMissing;
    $("soloNote").hidden = !(e || missing);
    $("soloNote").textContent = "Keine QRZ.com-Daten gefunden";
    // Die allgemeine Meldung entfällt, wenn der Vermerk sie ersetzt.
    // Andere Fehler (z. B. Anmeldung) bleiben sichtbar.
    if (missing)
        status("");
}
// Läuft parallel zur QRZ-Abfrage.
function checkBN(call) {
    var german = germanCall(call);
    var mine = bn = german ? { call: german, status: "pending" } : null;
    placeBN(); // entfernt auch das Feld der vorigen Abfrage
    if (!mine)
        return;
    api("api/bnetza?call=" + encodeURIComponent(german))
        .then(function (r) { Object.assign(mine, r); if (bn === mine && r.history)
        renderHistory(r.history); })
        .catch(function (e) { return Object.assign(mine, { status: "unknown", error: e.message }); })
        .finally(function () { if (bn === mine)
        placeBN(); });
}
/* ---------- Suche ---------- */
function renderHistory(list) {
    var _a;
    settings.history = list;
    $("history").hidden = !list.length;
    (_a = $("history")).replaceChildren.apply(_a, __spreadArray([el("span", "Zuletzt:")], list.map(function (c) {
        var b = el("button", c, { type: "button" });
        b.onclick = function () { return lookup(c); };
        return b;
    }), false));
}
function lookup(call) {
    return __awaiter(this, void 0, void 0, function () {
        var res, e_1, next;
        return __generator(this, function (_a) {
            switch (_a.label) {
                case 0:
                    call = call.trim().toUpperCase().replace(/Ø/g, "0");
                    if (!call)
                        return [2 /*return*/];
                    if (busy)
                        return [2 /*return*/];
                    if (/[*?]/.test(call))
                        return [2 /*return*/, wildcard(call)];
                    $("wild").hidden = true;
                    busy = true;
                    $("go").disabled = true;
                    $("call").value = call;
                    status("Frage ".concat(call, " bei QRZ.com ab \u2026"));
                    // alte Anzeige ausblenden, damit das BNetzA-Ergebnis nicht beim falschen Rufzeichen steht
                    $("result").hidden = true;
                    $("solo").hidden = true;
                    $("empty").hidden = true;
                    current = null;
                    checkBN(call);
                    _a.label = 1;
                case 1:
                    _a.trys.push([1, 3, 4, 5]);
                    return [4 /*yield*/, api("api/lookup?call=" + encodeURIComponent(call))];
                case 2:
                    res = _a.sent();
                    status("");
                    renderHistory(res.history);
                    render(res);
                    return [3 /*break*/, 5];
                case 3:
                    e_1 = _a.sent();
                    status(e_1.message, true);
                    if (bn) { // deutsche Rufzeichen auch ohne QRZ-Daten anzeigen
                        $("soloCall").textContent = bn.call;
                        $("solo").hidden = false;
                        bn.qrzMissing = e_1.status === 404;
                        placeBN();
                    }
                    else {
                        $("empty").hidden = false;
                    }
                    return [3 /*break*/, 5];
                case 4:
                    busy = false;
                    $("go").disabled = false;
                    $("call").select();
                    next = pending;
                    pending = null;
                    if (next && next !== call)
                        lookup(next);
                    return [7 /*endfinally*/];
                case 5: return [2 /*return*/];
            }
        });
    });
}
/* ---------- Wildcard-Suche ---------- */
function wildcard(pattern) {
    return __awaiter(this, void 0, void 0, function () {
        var _i, _a, id, r, e_2;
        return __generator(this, function (_b) {
            switch (_b.label) {
                case 0:
                    busy = true;
                    $("go").disabled = true;
                    $("call").value = pattern;
                    status("Suche ".concat(pattern, " im Verzeichnis der Bundesnetzagentur und bei QRZ.com \u2026"));
                    for (_i = 0, _a = ["result", "solo", "empty", "wild"]; _i < _a.length; _i++) {
                        id = _a[_i];
                        $(id).hidden = true;
                    }
                    current = null;
                    bn = null;
                    placeBN();
                    _b.label = 1;
                case 1:
                    _b.trys.push([1, 3, 4, 5]);
                    return [4 /*yield*/, api("api/wildcard?q=" + encodeURIComponent(pattern))];
                case 2:
                    r = _b.sent();
                    status("");
                    renderWildcard(r);
                    return [3 /*break*/, 5];
                case 3:
                    e_2 = _b.sent();
                    status(e_2.message, true);
                    $("empty").hidden = false;
                    return [3 /*break*/, 5];
                case 4:
                    busy = false;
                    $("go").disabled = false;
                    $("call").select();
                    return [7 /*endfinally*/];
                case 5: return [2 /*return*/];
            }
        });
    });
}
function renderWildcard(r) {
    $("wildPattern").textContent = r.pattern;
    var rows = r.results;
    var lines = [];
    if (!rows.length)
        lines.push("Keine Treffer im Verzeichnis der Bundesnetzagentur.");
    else
        lines.push("".concat(r.total, " Treffer im Verzeichnis der Bundesnetzagentur") +
            (r.total > rows.length ? ", angezeigt werden die ersten ".concat(rows.length, ". Bitte das Muster genauer fassen.") : "."));
    if (rows.length && r.qrzReady)
        lines.push("Bei QRZ.com abgeglichen: ".concat(r.qrzChecked).concat(r.qrzChecked < rows.length ? " (die übrigen per Klick)" : "", "."));
    if (rows.length && !r.qrzReady)
        lines.push("Der Abgleich mit QRZ.com ist nicht möglich: Bitte Benutzername und Passwort in den Einstellungen eintragen.");
    if (r.incomplete)
        lines.push("Rufzeichen mit sehr langen Endungen werden bei so allgemeinen Mustern nicht erfasst. Mit mehr festen Zeichen wird die Suche vollständiger.");
    if (r.failed)
        lines.push("Hinweis: Ein Teil der Abfragen bei der Bundesnetzagentur ist fehlgeschlagen, die Liste kann unvollständig sein.");
    $("wildInfo").textContent = lines.join(" ");
    var mark = function (cls, sym, title) { var s = el("span", sym, { class: "mk " + cls, title: title }); return s; };
    var qrzMark = function (row) { return ({
        found: mark("ok", "✔", "Bei QRZ.com eingetragen" + (row.qrzName ? ": " + row.qrzName : "")),
        missing: mark("fail", "✘", "Bei QRZ.com nicht eingetragen"),
        unknown: mark("", "?", "Abgleich mit QRZ.com nicht möglich"),
        skipped: mark("", "–", "Nicht abgeglichen. Beim Anklicken wird bei QRZ.com abgefragt.")
    })[row.qrz]; };
    var body = $("wildTable").tBodies[0];
    body.replaceChildren.apply(body, rows.map(function (row) {
        var tr = el("tr");
        var b = el("button", row.call, { type: "button", class: "wcall", title: "Rufzeichen abfragen" });
        b.onclick = function () { $("call").value = row.call; lookup(row.call); };
        var holder = row.holder.split(";")[0].trim();
        var td = function () {
            var c = [];
            for (var _i = 0; _i < arguments.length; _i++) {
                c[_i] = arguments[_i];
            }
            var t = el("td");
            t.append.apply(t, c);
            return t;
        };
        tr.append(td(b), td(row.qrzName || holder), td(row.qrzPlace || row.location), td(row.class), td(mark("ok", "✔", "Im Rufzeichenverzeichnis der Bundesnetzagentur")), td(qrzMark(row)));
        return tr;
    }));
    $("wildTable").hidden = !rows.length;
    $("wild").hidden = false;
}
$("search").onsubmit = function (e) { e.preventDefault(); lookup($("call").value); };
/* ---------- Freitextsuche ---------- */
// Die XML-Schnittstelle kennt nur Rufzeichen. Name/Adresse und Biografie
// durchsucht QRZ.com nur auf der Webseite (Anmeldung im Browser des Geräts).
$("openFind").onclick = function () { $("find").showModal(); $("fText").select(); };
$("fClose").onclick = function () { return $("find").close(); };
$("findForm").onsubmit = function (e) {
    e.preventDefault();
    var query = $("fText").value.trim();
    if (!query)
        return;
    var mode = document.querySelector("input[name=fMode]:checked").value;
    Android.search(query, mode); // öffnet den Browser des Geräts
    $("find").close();
};
/* ---------- Einstellungen ---------- */
var systemDark = matchMedia("(prefers-color-scheme: dark)");
var THEMES = { light: "#ffffff", dark: "#1b212a", neono: "#17151a", startrek: "#000000", gamer: "#2a0f45" };
function applyTheme(theme) {
    var name = theme in THEMES ? theme : (systemDark.matches ? "dark" : "light");
    document.documentElement.dataset.theme = name;
    $("themeColor").content = THEMES[name];
}
systemDark.addEventListener("change", function () { return applyTheme(settings.theme); });
function showHistoryCount(n) {
    $("sHistoryCount").textContent = n ? "".concat(n, " Rufzeichen gespeichert") : "Verlauf ist leer";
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
    $("sIPs").textContent = s.ips.length ? s.ips.map(function (i) { return "".concat(i.ip, " (").concat(i.name, ")"); }).join(", ") : "keine Netzwerkverbindung";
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
function saveSettings(remove) {
    return __awaiter(this, void 0, void 0, function () {
        var s;
        return __generator(this, function (_a) {
            switch (_a.label) {
                case 0: return [4 /*yield*/, api("api/settings", {
                        username: $("sUser").value, password: $("sPass").value, locator: $("sLoc").value, delete: !!remove,
                        theme: $("sTheme").value, udpAddr: $("sUdpAddr").value, udpPort: Number($("sUdpPort").value),
                        keepScreenOn: $("sKeepOn").checked,
                        fwdEnabled: $("sFwdOn").checked, fwdAddr: $("sFwdAddr").value, fwdPort: Number($("sFwdPort").value),
                        mqttEnabled: $("sMqttOn").checked, mqttHost: $("sMqttHost").value, mqttPort: Number($("sMqttPort").value),
                        mqttTLS: $("sMqttTLS").checked, mqttUser: $("sMqttUser").value, mqttPassword: $("sMqttPass").value,
                        mqttTopic: $("sMqttTopic").value, updateRepo: $("sRepo").value, updateOnStart: $("sUpdStart").checked
                    })];
                case 1:
                    s = _a.sent();
                    showSettings(s);
                    if (current)
                        render(current);
                    return [2 /*return*/];
            }
        });
    });
}
function showTab(name) {
    document.querySelectorAll("#settings .tabs button").forEach(function (b) { return b.classList.toggle("active", b.dataset.tab === name); });
    document.querySelectorAll("#settings .tab").forEach(function (p) { p.hidden = p.dataset.panel !== name; });
}
document.querySelectorAll("#settings .tabs button").forEach(function (b) { b.onclick = function () { return showTab(b.dataset.tab); }; });
$("openSettings").onclick = function () { showTab("general"); showSettings(settings); message(""); $("settings").showModal(); };
$("sClearHistory").onclick = function () { return __awaiter(void 0, void 0, void 0, function () {
    var e_3;
    return __generator(this, function (_a) {
        switch (_a.label) {
            case 0:
                _a.trys.push([0, 2, , 3]);
                return [4 /*yield*/, api("api/history/clear", {})];
            case 1:
                // nur den Verlauf übernehmen, nicht gespeicherte Eingaben bleiben stehen
                settings = _a.sent();
                renderHistory(settings.history);
                showHistoryCount(0);
                message("Verlauf gelöscht.");
                return [3 /*break*/, 3];
            case 2:
                e_3 = _a.sent();
                message(e_3.message, true);
                return [3 /*break*/, 3];
            case 3: return [2 /*return*/];
        }
    });
}); };
$("sClose").onclick = function () { return $("settings").close(); };
$("sTheme").onchange = function () { return applyTheme($("sTheme").value); }; // Vorschau
$("settings").addEventListener("close", function () { return applyTheme(settings.theme); });
$("sShow").onchange = function () { $("sPass").type = $("sShow").checked ? "text" : "password"; };
$("settingsForm").onsubmit = function (e) { return __awaiter(void 0, void 0, void 0, function () {
    var err_1;
    return __generator(this, function (_a) {
        switch (_a.label) {
            case 0:
                e.preventDefault();
                _a.label = 1;
            case 1:
                _a.trys.push([1, 3, , 4]);
                return [4 /*yield*/, saveSettings()];
            case 2:
                _a.sent();
                message("Gespeichert.");
                return [3 /*break*/, 4];
            case 3:
                err_1 = _a.sent();
                message(err_1.message, true);
                return [3 /*break*/, 4];
            case 4: return [2 /*return*/];
        }
    });
}); };
$("sTest").onclick = function () { return __awaiter(void 0, void 0, void 0, function () {
    var session, sub, err_2;
    return __generator(this, function (_a) {
        switch (_a.label) {
            case 0:
                $("sTest").disabled = true;
                _a.label = 1;
            case 1:
                _a.trys.push([1, 4, 5, 6]);
                return [4 /*yield*/, saveSettings()];
            case 2:
                _a.sent();
                message("Gespeichert. Anmeldung läuft …");
                return [4 /*yield*/, api("api/test", {})];
            case 3:
                session = (_a.sent()).session;
                sub = session.SubExp === "non-subscriber" ? "kein XML-Abonnement (eingeschränkte Daten)" : "XML-Abo bis " + (session.SubExp || "unbekannt");
                message("Anmeldung erfolgreich: ".concat(sub, ".") + (session.Message ? " " + session.Message : ""));
                return [3 /*break*/, 6];
            case 4:
                err_2 = _a.sent();
                message(err_2.message, true);
                return [3 /*break*/, 6];
            case 5:
                $("sTest").disabled = false;
                return [7 /*endfinally*/];
            case 6: return [2 /*return*/];
        }
    });
}); };
$("sDelete").onclick = function () { return __awaiter(void 0, void 0, void 0, function () {
    var err_3;
    return __generator(this, function (_a) {
        switch (_a.label) {
            case 0:
                _a.trys.push([0, 2, , 3]);
                return [4 /*yield*/, saveSettings(true)];
            case 1:
                _a.sent();
                message("Zugangsdaten gelöscht.");
                return [3 /*break*/, 3];
            case 2:
                err_3 = _a.sent();
                message(err_3.message, true);
                return [3 /*break*/, 3];
            case 3: return [2 /*return*/];
        }
    });
}); };
$("sMqttTest").onclick = function () { return __awaiter(void 0, void 0, void 0, function () {
    var r, err_4;
    return __generator(this, function (_a) {
        switch (_a.label) {
            case 0:
                $("sMqttTest").disabled = true;
                _a.label = 1;
            case 1:
                _a.trys.push([1, 4, 5, 6]);
                return [4 /*yield*/, saveSettings()];
            case 2:
                _a.sent();
                message("Gespeichert. MQTT wird getestet …");
                return [4 /*yield*/, api("api/mqtt/test", {})];
            case 3:
                r = _a.sent();
                message("MQTT-Testnachricht an \u201E".concat(r.topic, "\u201C gesendet."));
                return [3 /*break*/, 6];
            case 4:
                err_4 = _a.sent();
                message(err_4.message, true);
                return [3 /*break*/, 6];
            case 5:
                $("sMqttTest").disabled = false;
                return [7 /*endfinally*/];
            case 6: return [2 /*return*/];
        }
    });
}); };
/* ---------- Updates ---------- */
function showUpdate(r) {
    $("update").hidden = !r.newer;
    if (r.newer)
        $("update").replaceChildren("Neue Version ".concat(r.latest, " verf\u00FCgbar (installiert: ").concat(r.current, "). "), link("Zum Download", r.url));
}
$("sUpdCheck").onclick = function () { return __awaiter(void 0, void 0, void 0, function () {
    var r, err_5;
    return __generator(this, function (_a) {
        switch (_a.label) {
            case 0:
                $("sUpdCheck").disabled = true;
                _a.label = 1;
            case 1:
                _a.trys.push([1, 4, 5, 6]);
                return [4 /*yield*/, saveSettings()];
            case 2:
                _a.sent();
                message("Suche nach Updates …");
                return [4 /*yield*/, api("api/update")];
            case 3:
                r = _a.sent();
                showUpdate(r);
                message(r.newer ? "Neue Version ".concat(r.latest, " verf\u00FCgbar. Der Link steht oben im Hauptfenster.")
                    : "Du nutzt die aktuelle Version (".concat(r.current, ")."));
                return [3 /*break*/, 6];
            case 4:
                err_5 = _a.sent();
                message(err_5.message, true);
                return [3 /*break*/, 6];
            case 5:
                $("sUpdCheck").disabled = false;
                return [7 /*endfinally*/];
            case 6: return [2 /*return*/];
        }
    });
}); };
/* ---------- UDP ---------- */
function udpStatus(text, cls) {
    $("udpState").textContent = text;
    $("udpState").className = cls || "";
}
$("udpOn").onchange = function () { return __awaiter(void 0, void 0, void 0, function () {
    var e_4;
    return __generator(this, function (_a) {
        switch (_a.label) {
            case 0:
                _a.trys.push([0, 2, , 3]);
                return [4 /*yield*/, api("api/udp", { enabled: $("udpOn").checked })];
            case 1:
                settings = _a.sent();
                return [3 /*break*/, 3];
            case 2:
                e_4 = _a.sent();
                udpStatus(e_4.message, "error");
                return [3 /*break*/, 3];
            case 3: return [2 /*return*/];
        }
    });
}); };
function onEvent(ev) {
    if (ev.type === "info") {
        $("udpInfo").textContent = ev.text;
        $("udpInfo").className = ev.error ? "error" : "";
    }
    else if (ev.type === "status") {
        $("udpOn").checked = ev.enabled;
        udpStatus(ev.text, ev.error ? "error" : ev.listening ? "on" : "");
    }
    else if (ev.type === "call" && $("udpOn").checked) {
        udpStatus("".concat(ev.call, " empfangen (").concat(ev.source, ", ").concat(new Date().toLocaleTimeString("de-DE"), ")"), "on");
        if (busy)
            pending = ev.call;
        else
            lookup(ev.call);
    }
}
/* ---------- Start ---------- */
(function () { return __awaiter(void 0, void 0, void 0, function () {
    var s, e_5;
    return __generator(this, function (_a) {
        switch (_a.label) {
            case 0:
                _a.trys.push([0, 2, , 3]);
                return [4 /*yield*/, api("api/settings")];
            case 1:
                s = _a.sent();
                showSettings(s);
                renderHistory(s.history);
                // meldet dem Programm, dass das Fenster offen ist, und empfängt UDP-Ereignisse
                new EventSource("api/alive").onmessage = function (e) { return onEvent(JSON.parse(e.data)); };
                $("call").focus();
                // Beim Start still prüfen; Fehler stören hier nicht.
                if (s.updateOnStart && s.updateRepo)
                    api("api/update").then(showUpdate).catch(function () { });
                return [3 /*break*/, 3];
            case 2:
                e_5 = _a.sent();
                status(e_5.message, true);
                return [3 /*break*/, 3];
            case 3: return [2 /*return*/];
        }
    });
}); })();

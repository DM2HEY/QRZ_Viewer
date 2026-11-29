#!/usr/bin/env python3
"""Erzeugt die Android-Oberfläche aus der Windows-Oberfläche.

Aufruf aus dem Ordner android:   python3 tools/make_assets.py
Für die Android_old-Dateien wird Node.js mit dem Paket "typescript" gebraucht.
Die erzeugten Dateien liegen im Projekt; zum Bauen der APK ist das nicht nötig.
"""
import os, re, shutil, subprocess

HERE = os.path.dirname(os.path.abspath(__file__))
WEB = os.path.join(HERE, "..", "..", "windows", "web")
MAIN = os.path.join(HERE, "..", "app", "src", "main", "assets")
OLD = os.path.join(HERE, "..", "app", "src", "old", "assets")

def read(p):
    with open(p, encoding="utf-8") as f:
        return f.read()

def write(p, s):
    with open(p, "w", encoding="utf-8", newline="\n") as f:
        f.write(s)

def sub(s, old, new):
    assert s.count(old) == 1, old
    return s.replace(old, new)

# ---------- index.html ----------
h = read(os.path.join(WEB, "index.html"))
h = sub(h, '<link rel="stylesheet" href="style.css">',
        '<link rel="stylesheet" href="style.css">\n<link rel="stylesheet" href="android.css">')
h = sub(h, "Wie Windows", "Wie Android")
h = sub(h, '<fieldset>\n      <legend>UDP-Empfang',
        '<label class="check"><input type="checkbox" id="sKeepOn"> Bildschirm angeschaltet lassen</label>\n'
        '    <fieldset>\n      <legend>UDP-Empfang')
a = h.index('<p class="hint">127.0.0.1 =')
b = h.index("</p>", a)
h = h[:a] + ('<p class="hint">0.0.0.0 = Logbuch im WLAN (am PC die unten angezeigte IP-Adresse eintragen) · '
             '127.0.0.1 = App auf diesem Gerät · 224.x bis 239.x = Multicast.\n'
             '      Erkannt werden WSJT-X/JTDX, ADIF und N1MM-XML. Empfang, Weiterleitung und MQTT arbeiten nur, solange\n'
             '      „UDP-Log-Autosuche“ angehakt und die App sichtbar ist.') + h[b:]
h = sub(h, "Das Passwort wird mit der Windows-Verschlüsselung (DPAPI) für dein Benutzerkonto gespeichert.",
        "Das Passwort wird mit dem Android-Schlüsselspeicher verschlüsselt gespeichert.")
h = sub(h, '<script src="app.js"></script>',
        '<script src="polyfill.js"></script>\n<script src="android.js"></script>\n<script src="app.js"></script>')
write(os.path.join(MAIN, "index.html"), h)

# ---------- app.js ----------
j = read(os.path.join(WEB, "app.js"))
j = sub(j, "(Anmeldung im Browser).", "(Anmeldung im Browser des Geräts).")
j = sub(j, 'window.open("https://www.qrz.com/db?" + new URLSearchParams({query, mode}), "_blank", "noopener,noreferrer");',
        "Android.search(query, mode); // öffnet den Browser des Geräts")
j = sub(j, '  $("sUdpAddr").value', '  $("sKeepOn").checked = s.keepScreenOn;\n  $("sUdpAddr").value')
j = sub(j, "udpPort: Number($(\"sUdpPort\").value),\n",
        "udpPort: Number($(\"sUdpPort\").value),\n    keepScreenOn: $(\"sKeepOn\").checked,\n")
j = j.replace("Bitte QRZ Viewer neu starten.", "Bitte die App neu starten.")
write(os.path.join(MAIN, "app.js"), j)
for name in ("style.css", "icon.svg"):
    shutil.copy(os.path.join(WEB, name), os.path.join(MAIN, name))

# ---------- Android_old: JavaScript nach ES5 ----------
os.makedirs(OLD, exist_ok=True)
js = """const ts = require('typescript'), fs = require('fs');
const [src, dst] = process.argv.slice(1);
const r = ts.transpileModule(fs.readFileSync(src, 'utf8'),
  {compilerOptions: {target: ts.ScriptTarget.ES5, module: ts.ModuleKind.None, removeComments: false}});
fs.writeFileSync(dst, r.outputText);"""
for name in ("app.js", "android.js"):
    subprocess.run(["node", "-e", js, os.path.join(MAIN, name), os.path.join(OLD, name)], check=True)

# ---------- Android_old: CSS ohne Variablen, min(), gap und Raster ----------
css = read(os.path.join(MAIN, "style.css"))

def variables(selector):
    block = css[css.index(selector + "{"):]
    block = block[block.index("{") + 1:block.index("}")]
    return dict(re.findall(r"(--[a-z]+):([^;}]+)", block))

LIGHT, DARK = variables(":root"), variables(":root[data-theme=dark]")

def literal(value, table):
    return re.sub(r"var\((--[a-z]+)\)", lambda m: table[m.group(1)], value)

def rgba(value):
    return re.sub(r"#([0-9a-fA-F]{6})([0-9a-fA-F]{2})\b", lambda m: "rgba(%d,%d,%d,%.2f)" % (
        tuple(int(m.group(1)[i:i + 2], 16) for i in (0, 2, 4)) + (int(m.group(2), 16) / 255,)), value) \
        .replace("#000a", "rgba(0,0,0,.66)").replace("#0008", "rgba(0,0,0,.53)")

def convert(rule):
    selector, body = rule.group(1), rule.group(2)
    if selector.strip().startswith((":root", "@")):
        return rule.group(0)
    out, dark = [], []
    for d in body.split(";"):
        if ":" not in d:
            continue
        prop, value = d.split(":", 1)
        old = rgba(literal(value, LIGHT))
        m = re.fullmatch(r"min\((\d+px),(\d+vw)\)", old)
        if m:
            out += [f"{prop}:{m.group(2)}", f"max-{prop}:{m.group(1)}"]
        elif old != value:
            out.append(f"{prop}:{old}")
        out.append(d)
        if re.match(r"\s*(color|background|border|filter)", prop):
            dark.append(f"{prop}:{rgba(literal(value, DARK))}")
    result = selector + "{" + ";".join(out) + "}"
    if dark and "::" not in selector:
        parts = ",".join("html.novars[data-theme=dark] " + s.strip() for s in re.split(r",(?![^()]*\))", selector))
        result += "\n" + parts + "{" + ";".join(dark) + "}"
    return result

# nur innerste Regeln anfassen; @media-Klammern bleiben erhalten
body = re.sub(r"(?<![^{}\n])([^{}\n][^{}]*)\{([^{}]*)\}", convert, css)
body += """
/* Android_old: Ersatz für fehlende Fähigkeiten (Klassen setzt polyfill.js) */
.nogap header>*,.nogap #bar>*,.nogap #search>*,.nogap .brand>*,.nogap .hero>*,.nogap .chips>*,.nogap #links>*,.nogap nav>*,.nogap .buttons>*,.nogap .historyRow>*{margin-right:7px}
.nogap .chips>*,.nogap #links>*,.nogap nav>*,.nogap .buttons>*,.nogap .hero>*{margin-bottom:6px}
.nogrid dt{font-size:12px}
.nogrid dd{margin-bottom:6px}
.nogrid .columns>*{width:100%}
"""
write(os.path.join(OLD, "style.css"), body)
print("Oberfläche erzeugt")

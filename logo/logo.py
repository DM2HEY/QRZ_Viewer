# Symbol "Sendeanlage Kulpenberg" fuer QRZ Viewer
svg = ['<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">',
 '<defs><linearGradient id="s" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#0f4c8f"/><stop offset="1" stop-color="#4a9be0"/></linearGradient></defs>',
 '<rect width="512" height="512" rx="108" fill="url(#s)"/>']
a = svg.append
# Funkwellen
a('<g fill="none" stroke="#fff" stroke-width="15" stroke-linecap="round">')
for r, o in ((62, 1), (104, .7)):
    dx, dy = r * .766, r * .643
    a(f'<path opacity="{o}" d="M{256-dx:.0f} {112-dy:.0f}A{r} {r} 0 0 0 {256-dx:.0f} {112+dy:.0f}"/>')
    a(f'<path opacity="{o}" d="M{256+dx:.0f} {112-dy:.0f}A{r} {r} 0 0 1 {256+dx:.0f} {112+dy:.0f}"/>')
a('</g>')
# Antennenspitze rot-weiss
for i, c in enumerate(("#e5392f", "#fff", "#e5392f", "#fff", "#e5392f")):
    a(f'<rect x="249" y="{46+i*21}" width="14" height="22" fill="{c}"/>')
a('<path d="M234 151h44v37h-44z" fill="#fff"/><path d="M234 151q22-17 44 0z" fill="#fff"/>')
# Turmkopf: Trommel mit Plattformen
a('<path d="M180 190q76-20 152 0v96H180z" fill="#cfd9e4"/>')
for y in (206, 233, 260):
    a(f'<rect x="180" y="{y}" width="152" height="12" fill="#32465c"/>')
    a(f'<rect x="163" y="{y+10}" width="186" height="9" rx="4" fill="#fff"/>')
a('<path d="M170 284h172l-48 48h-76z" fill="#9fb0c2"/>')
# Schaft
a('<path d="M226 330h60l13 182h-86z" fill="#fff"/><path d="M262 330h24l13 182h-31z" fill="#dce5ee"/>')
for y in (366, 404, 442):
    a(f'<circle cx="247" cy="{y}" r="6" fill="#32465c"/>')
# Wald am Fuss
a('<clipPath id="r"><rect width="512" height="512" rx="108"/></clipPath>')
a('<path clip-path="url(#r)" d="M0 452l34-44 26 34 36-54 38 56 24-28 40 52 20-18 24 30 32-34 26 22 42-58 34 50 30-40 38 46 28-26 40 30V512H0z" fill="#1f6b45"/>')
a('</svg>')
open("qrzviewer.svg", "w").write("".join(svg))

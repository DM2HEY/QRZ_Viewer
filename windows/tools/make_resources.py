"""Erzeugt rsrc_windows_amd64.syso: Programmsymbol, Versionsangaben, Manifest."""
import io, os, struct
from PIL import Image

VER = (0, 91, 0, 0)

LOGO = Image.open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "logo-1024.png")).convert("RGBA")

def icon(size):
    b = io.BytesIO(); LOGO.resize((size, size), Image.LANCZOS).save(b, "PNG"); return b.getvalue()

def pad(b): return b + b"\0" * (-len(b) % 4)

def node(key, value=b"", children=(), text=False):
    head = pad(b"\0" * 6 + (key + "\0").encode("utf-16le"))
    body = head + value
    for c in children:
        body = pad(body) + c
    vlen = len(value) // 2 if text else len(value)
    return struct.pack("<HHH", len(body), vlen, 1 if text else 0) + body[6:]

def version():
    ms, ls = VER[0] << 16 | VER[1], VER[2] << 16 | VER[3]
    fixed = struct.pack("<13I", 0xFEEF04BD, 0x10000, ms, ls, ms, ls, 0x3F, 0, 0x40004, 1, 0, 0, 0)
    v = ".".join(map(str, VER))
    strings = {"FileDescription": "QRZ Viewer - Rufzeichenabfrage über QRZ.com", "ProductName": "QRZ Viewer",
               "FileVersion": v, "ProductVersion": v, "InternalName": "QRZViewer",
               "OriginalFilename": "QRZViewer.exe", "CompanyName": "DM2HEY", "LegalCopyright": "Entwickler: DM2HEY"}
    table = node("040704b0", children=[node(k, (s + "\0").encode("utf-16le"), text=True) for k, s in strings.items()], text=True)
    return node("VS_VERSION_INFO", fixed, [
        node("StringFileInfo", children=[table], text=True),
        node("VarFileInfo", children=[node("Translation", struct.pack("<HH", 0x407, 1200))], text=True)])

MANIFEST = b'''<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
<assemblyIdentity type="win32" name="QRZViewer" version="0.91.0.0" processorArchitecture="amd64"/>
<trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges>
<requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security></trustInfo>
<compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application>
<supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/></application></compatibility>
</assembly>'''

sizes = [16, 24, 32, 48, 64, 256]
pngs = [icon(s) for s in sizes]
group = struct.pack("<HHH", 0, 1, len(sizes)) + b"".join(
    struct.pack("<BBBBHHIH", s % 256, s % 256, 0, 0, 1, 32, len(p), i + 1) for i, (s, p) in enumerate(zip(sizes, pngs)))
res = {3: {i + 1: p for i, p in enumerate(pngs)}, 14: {1: group}, 16: {1: version()}, 24: {1: MANIFEST}}

# Verzeichnisbaum Typ -> Name -> Sprache
ndirs = 1 + len(res) + sum(len(v) for v in res.values())
nleaf = sum(len(v) for v in res.values())
dir_size = 16 + 8 * len(res) + sum(16 + 8 * len(v) for v in res.values()) + nleaf * 24
entry_at = dir_size
data_at = dir_size + nleaf * 16
dirs = bytearray(); entries = bytearray(); data = bytearray(); relocs = []
def header(n): return struct.pack("<IIHHHH", 0, 0, 0, 0, 0, n)
type_off = 16 + 8 * len(res)
name_off = type_off + sum(16 + 8 * len(v) for v in res.values())
dirs += header(len(res)); o = type_off
for t, v in sorted(res.items()):
    dirs += struct.pack("<II", t, 0x80000000 | o); o += 16 + 8 * len(v)
o = name_off
for t, v in sorted(res.items()):
    dirs += header(len(v))
    for n in sorted(v):
        dirs += struct.pack("<II", n, 0x80000000 | o); o += 24
for t, v in sorted(res.items()):
    for n, blob in sorted(v.items()):
        dirs += header(1) + struct.pack("<II", 0x407, entry_at + len(entries))
        relocs.append(entry_at + len(entries))
        entries += struct.pack("<IIII", data_at + len(data), len(blob), 0, 0)
        data += blob + b"\0" * (-len(blob) % 8)
assert len(dirs) == dir_size
sec = bytes(dirs + entries + data)
raw_at = 20 + 40; rel_at = raw_at + len(sec); sym_at = rel_at + 10 * len(relocs)
obj = struct.pack("<HHIIIHH", 0x8664, 1, 0, sym_at, 1, 0, 0)
obj += struct.pack("<8sIIIIIIHHI", b".rsrc", 0, 0, len(sec), raw_at, rel_at, 0, len(relocs), 0, 0x40000040)
obj += sec + b"".join(struct.pack("<IIH", r, 0, 3) for r in relocs)
obj += struct.pack("<8sIhHBB", b".rsrc", 0, 1, 0, 3, 0) + struct.pack("<I", 4)
open("rsrc_windows_amd64.syso", "wb").write(obj)
print("ok", len(obj))

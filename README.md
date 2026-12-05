# QRZ Viewer

![QRZ Viewer](logo/qrzviewer.svg)

Version 0.91 · Entwickler / developer: **DM2HEY**

**Download:** [Releases](https://github.com/DM2HEY/QRZ_Viewer/releases)

## Deutsch

QRZ Viewer zeigt die Daten von QRZ.com (XML-Schnittstelle) zu einem Rufzeichen an,
prüft deutsche Rufzeichen bei der Bundesnetzagentur, bietet eine Wildcard-Suche (z. B. `DL*ABC`) und fünf Designs, reagiert auf UDP-Meldungen des
Logbuchs (WSJT-X/JTDX, ADIF, N1MM), leitet sie weiter, gibt QSO-Daten per MQTT aus
und prüft auf neue Versionen. Für vollständige Daten ist ein XML-Abonnement bei
QRZ.com nötig.

| Ordner | Inhalt |
|---|---|
| `windows/` | Windows-Programm (Go). Bauen: `build.bat` |
| `android/` | Android-App, Varianten `modern` (ab Android 8) und `old` (ab Android 5, nicht auf alten Geräten erprobt) |
| `docs/` | Handbücher (PDF, deutsch und englisch) |
| `logo/` | Logo |

**Neue Version veröffentlichen:** Versionsnummer erhöhen, bauen, unter *Releases* ein
Tag wie `v0.10` anlegen und die Dateien anhängen. Das Repository muss öffentlich sein,
damit die Updateprüfung funktioniert (voreingestellt: `DM2HEY/QRZ_Viewer`).

**Android-Signatur:** Test-APKs tragen den Schlüssel des Rechners, der sie gebaut hat.
Damit sich Updates über die alte App installieren lassen, die APKs für Releases immer
auf demselben Rechner bauen. Die APKs aus GitHub Actions haben bei jedem Lauf einen
anderen Schlüssel.

## English

QRZ Viewer shows QRZ.com data (XML interface) for a callsign, checks German callsigns
with the Bundesnetzagentur, reacts to UDP messages from your logger (WSJT-X/JTDX,
ADIF, N1MM), forwards them, publishes QSO data via MQTT and checks for new versions.
A QRZ.com XML subscription is needed for the full data. The user interface is in German.

| Folder | Content |
|---|---|
| `windows/` | Windows program (Go). Build with `build.bat` |
| `android/` | Android app, flavors `modern` (Android 8+) and `old` (Android 5+, not tried on old devices) |
| `docs/` | User manuals (PDF, German and English) |
| `logo/` | Logo |

**Publishing a new version:** raise the version number, build, create a tag such as
`v0.10` under *Releases* and attach the files. The repository must be public for the
update check (preset: `DM2HEY/QRZ_Viewer`).

**Android signing:** debug APKs carry the key of the computer that built them. Build
release APKs on the same computer so updates install over the old app. APKs from
GitHub Actions get a different key on every run.

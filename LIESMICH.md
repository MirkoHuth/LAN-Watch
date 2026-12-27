# LAN Watch

Findet alle Geräte im Heimnetz, öffnet ihre Webseiten und prüft sie auf Schwachstellen. Schwester-App von Net Watch, File Watch, Process Watch und Defender Watch.

Die App ist auf Englisch. Diese Anleitung nennt die englischen Bezeichnungen, wo es hilft.

## Starten

`LANWatch.exe` doppelklicken. Weder Installation noch Administratorrechte sind nötig.

- Die Datei ist nicht signiert. Windows SmartScreen kann deshalb beim ersten Start warnen.
- Benötigt Windows 10 oder 11 (64 Bit) mit der WebView2-Laufzeit. Unter Windows 11 ist sie vorinstalliert.
- `LANWatch.exe --demo` startet mit einem erfundenen Netz.
- Beim Schließen läuft LAN Watch neben der Uhr weiter. Beenden: Rechtsklick auf das Symbol.

## Bereiche

| Bereich | Inhalt |
|---|---|
| Live | Plan des Netzes: Internet, dieser PC, Router und alle Geräte nach Art. Dazu die Antwortzeit von Router und Internet |
| Devices | Alle Geräte mit Adresse, Hersteller und Status. Ein Klick zeigt Einzelheiten, dort lassen sich Name, Art und Notiz ändern |
| Web pages | Alle Geräte mit eigener Webseite, zum Öffnen im normalen Browser |
| Security | Sicherheitsprüfung, Befunde mit Empfehlung, Portweiterleitungen des Routers, Bericht zum Speichern |
| Alerts | Meldungen mit Erklärung |
| History | Wann welches Gerät da war, Internet-Ausfälle, Ereignisse |

Bei passenden Geräten gibt es außerdem: Netzwerkfreigabe öffnen, Remotedesktop, Aufwecken per Wake-on-LAN, SSH-Befehl kopieren, „Tell me when it goes offline“.

## Sicherheitsprüfung

„Scan all devices“ prüft etwa 1.300 wichtige Anschlüsse je Gerät, auf Wunsch alle 65.535 (mehrere Minuten je Gerät). Gemeldet werden unter anderem:

- **Kritisch:** Telnet, SMB Version 1, Kamerabild, Bildschirm, Datenbank (Redis), Docker oder Android-Fernzugriff ohne Passwort
- **Warnung:** FTP oder MQTT ohne Passwort, SNMP mit Standardkennwort, Remotedesktop ohne vorherige Anmeldung
- **Hinweis:** Anmeldung ohne Verschlüsselung, veraltetes TLS oder SSH

Die Prüfung verändert nichts und probiert keine Passwörter aus. Nur bei FTP versucht sie die übliche anonyme Anmeldung. An Druckeranschlüsse und Industriesteuerungen sendet sie keine Daten. Geprüft werden nur private Adressen im eigenen Netz. Bitte nur Netze prüfen, für die du verantwortlich bist.

## Wovor LAN Watch warnt

Neue Geräte, ein Gerät, das sich als Router ausgibt, doppelt vergebene Adressen, neue Portweiterleitungen, neue offene Anschlüsse, neue Befunde, Internet-Ausfälle, Ausfall beobachteter Geräte.

Geräte aus den ersten 15 Minuten gelten als bekannt. Sieh die Liste danach einmal durch.

## Grenzen

- Smartphones wechseln teils ihre Hardware-Adresse. Ein bekanntes Handy kann dann als neu erscheinen.
- Schlafende Geräte antworten manchmal nicht. Als „offline“ gelten sie erst nach etwa zwei bis drei Minuten.
- Gerätearten sind geschätzt und lassen sich ändern.
- Gastnetz und andere Teilnetze sind nicht sichtbar. Bei sehr großen Netzen wird nur die Umgebung der eigenen Adresse durchsucht (1.024 Adressen).
- Portweiterleitungen sind nur sichtbar, wenn der Router sie per UPnP verrät. FRITZ!Box: Heimnetz, Netzwerk, Netzwerkeinstellungen, „Statusinformationen über UPnP übertragen“.
- „Keine Befunde“ heißt nicht „sicher“: Schwache Passwörter und fehlende Updates erkennt die Prüfung meist nicht.
- Dieser PC wird nicht geprüft. Seine offenen Anschlüsse zeigt Net Watch.
- Andere Schutzprogramme im Netz können die Suche als Portscan melden.

## Daten

Alles liegt in `%LOCALAPPDATA%\LANWatch`. Ins Internet geht nur ein Ping an 1.1.1.1 (ersatzweise 9.9.9.9), abschaltbar unter Settings, „Watch the Internet connection“.

Zum Entfernen: Autostart (Start with Windows) abschalten, dann die EXE und den Datenordner löschen.

## Fehlersuche

`LANWatch.exe --selbsttest=D:\DEV\LAN_Watch\selbsttest.txt` prüft alle Schnittstellen und schreibt einen Bericht ohne Gerätenamen und Geräteadressen. Das dauert etwa eine Minute.

## Quellcode

Im Ordner `quellcode`, gebaut mit `build.bat` (Go ab 1.26). Alle Bibliotheken liegen bei.

- Oberfläche: `ui/`, Kern: `engine.go`, Meldungen: `detect.go`, Gerätesuche: `discover.go`, Sicherheitsprüfung: `scan.go`, Router: `router.go`, Gerätearten: `classify.go`, Demo: `sim.go`, Windows: `win_*.go`
- Herstellerliste: IEEE-Verzeichnis über das npm-Paket oui-data (BSD-2-Clause), erzeugt mit `tools/oui.mjs`.
- Bibliotheken: go-webview2, go-winloader, go-ole, golang.org/x/sys, Lizenzen jeweils in `third_party/`.

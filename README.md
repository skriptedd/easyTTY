# easyTTY

### *Where Consoles Connect.*

[![CI](https://github.com/skriptedd/easyTTY/actions/workflows/ci.yml/badge.svg)](https://github.com/skriptedd/easyTTY/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/skriptedd/easyTTY)](https://github.com/skriptedd/easyTTY/releases)
[![Lizenz: MIT](https://img.shields.io/badge/Lizenz-MIT-blue.svg)](LICENSE)

Ein moderner Ersatz für PuTTY unter Windows: SSH, serielle Konsole, SFTP und RDP in
einem Programm, gemacht für Netzwerker und Admins.

*English: easyTTY is a modern PuTTY replacement for Windows with SSH, serial console,
SFTP and RDP in one app. The user interface and the documentation are in German.*

> **Mit KI entwickelt.** Dieses Projekt entsteht mit Hilfe von KI, siehe
> [Einsatz von KI](#einsatz-von-ki).

## Auf einen Blick

| | |
|---|---|
| **Verbinden** | SSH, Telnet, serielle Konsole, Konsolenserver, RDP als Tab, Quick Connect |
| **Ordnen** | Sessions in Ordnern, Farbe nach Protokoll, Icon nach Gerätetyp, Notizen, Suche, „Zuletzt verwendet“ |
| **Arbeiten** | Tabs, Fenster-Layouts als Blöcke in der Tableiste, sicheres Einfügen ganzer Configs |
| **Dateien** | SFTP-Browser, Firmware-Server für Switche (HTTP, TFTP, SCP/SFTP) |
| **Netz** | Ping-Scan (auch TCP-Ports), Subnetz-Rechner, Mitschnitt auswerten (pcap/pcapng + TLS) |
| **Überblick** | Server-Status, Config-Diff, Session-Logs mit Zeitstempel |
| **Automatisieren** | Aufgaben mit Zeitplan, KI-Zugriff per MCP mit Freigabe |
| **Mitnehmen** | Import aus PuTTY, SecureCRT und `~/.ssh/config`, Export ohne Zugangsdaten, portable Version |

## Installation

Du brauchst Windows 10 oder 11 (64 Bit). WebView2 ist dort normalerweise schon dabei.

1. Unter [Releases](https://github.com/skriptedd/easyTTY/releases) die neueste Version laden.
2. `easyTTY-<version>.exe` starten. Eine Installation ist nicht nötig.
3. Windows warnt beim ersten Start eventuell, weil die Exe nicht signiert ist:
   „Weitere Informationen“ → „Trotzdem ausführen“.

Für Rechner ohne Adminrechte gibt es `easyTTY-<version>-portable.zip`: entpacken,
`easyTTY.exe` starten, alle Daten bleiben im Ordner.

Die ausführliche Anleitung mit Prüfsummen, Fehlerbehebung, Bauen aus dem Quellcode
und Deinstallation steht in **[docs/INSTALL.md](docs/INSTALL.md)**.

## Von PuTTY umsteigen

1. Einstellungen → „PuTTY importieren“. Sessions kommen aus der Registry, das Icon
   kommt vom Gerätetyp (Switch, Router … nach Namensanfang), die Farbe vom Protokoll.
2. Passwörter speichert easyTTY auf Wunsch verschlüsselt, Hostkeys aus
   `~\.ssh\known_hosts` werden mitgelesen.
3. Vertraute Bedienung bleibt: Markieren kopiert, Rechtsklick fügt ein.

| Du kennst aus PuTTY | In easyTTY |
|---|---|
| Gespeicherte Sessions | Ordnerbaum links, Import per Klick |
| Pageant | Windows-OpenSSH-Agent oder Schlüsseldatei (OpenSSH-Format, `.ppk` zuerst umwandeln) |
| PSCP, PSFTP | SFTP-Browser im Tab |
| Change Settings | Rechtsklick auf die Session → Bearbeiten |
| Serial | Protokoll „Serial“, erkennt Konsolenkabel |
| Special Command → Break | Knopf „Break“ in der Tab-Leiste, Alt+R, Strg+Pause oder Tab-Rechtsklick → „Break senden“ |
| Session-Log | Automatisch mit Zeitstempel pro Zeile |

Aus SecureCRT kommst du genauso, siehe Einstellungen → „Aus anderen Programmen übernehmen“.

## Funktionen

**Verbinden**

- **SSH**: Passwort, Keyboard-Interactive, Schlüsseldatei mit Passphrase, Windows-OpenSSH-Agent, Standard-Keys (`~/.ssh/id_*`).
- **Sprung-Host und Port-Weiterleitungen**: eine gespeicherte SSH-Session als Sprung-Host (wie `ssh -J`, bis zu drei hintereinander) und lokale Weiterleitungen auf `127.0.0.1` (wie `ssh -L`).
- **Hostkeys**: Trust-on-first-use mit Fingerprint-Dialog, deutliche Warnung bei geändertem Schlüssel mit Anzeige des alten Schlüssels.
- **Telnet**: für alte Geräte und Konsolenserver, mit automatischer Anmeldung wie an der seriellen Konsole. Unverschlüsselt, daher nur im eigenen Netz.
- **Startbefehl**: pro Session oder Ordner, z. B. `terminal length 0`. Wird nach dem Login getippt, sobald der Prompt da ist. Mit Enable-Passwort sendet easyTTY vorher `enable`, wenn das Gerät „>“ zeigt.
- **Serial**: COM-Port, Baud, Datenbits, Parität, Stoppbits, Break. Erkennt typische Konsolenkabel und sendet nach dem Öffnen auf Wunsch ein Enter.
- **Konsolenserver und alte Geräte** (Opengear, Avocent, Lantronix): Port im Benutzernamen, zum Beispiel `admin:6`. Alte Verfahren wie CBC und SHA-1 kommen nur zum Zug, wenn der Server nichts Neueres kann.
- **RDP**: läuft als Tab in easyTTY mit dem Remotedesktop-Steuerelement von Windows. Auflösung folgt dem Tab, Zwischenablage für die aktive Session (pro Session abschaltbar), auf Wunsch lokale Laufwerke. Rechtsklick auf die Session öffnet stattdessen mstsc.
- **Lokale Shell**: PowerShell, PowerShell 7 oder cmd auf diesem PC als Tab (Alt+P oder „›_ PowerShell“ oben). Als Session gespeichert auch mit eigenem Startordner. KI-Zugriff und geplante Aufgaben kommen an lokale Tabs nicht heran.
- **Passwörter** liegen verschlüsselt per Windows DPAPI, siehe [SECURITY.md](SECURITY.md).

**Arbeiten**

- **Terminal**: xterm.js mit WebGL, Truecolor, Unicode, Suche, Zoom.
- **Tabs und Layouts**: pro Ordner ein Raster mit fester Belegung (bis 6 Fenster), eingerichtet per Drag & Drop. Jedes offene Layout ist ein Block in der Tableiste. Mehrere Layouts laufen parallel, gewechselt wird per Klick, Alt+1…9 oder Strg+Tab. Normal geöffnete Sessions bleiben eigene Tabs, hineingezogene Sessions werden ein Fenster mehr. Offene Fenster tauschen ihren Platz, wenn du sie an der Titelzeile aufeinander ziehst. Alt+X schickt die Eingabe an alle Fenster einer Ansicht (Broadcast, orange markiert). Nach jedem Enter vergleicht easyTTY die Antworten: Meldet ein Fenster einen Fehler (`Permission denied`, `command not found`, `% Invalid input` …) und die anderen nicht, hält Broadcast an, das Fenster wird rot markiert und „Vergleichen“ zeigt alle Antworten nebeneinander. Alt+X macht weiter.
- **Sicheres Einfügen**: große Configs gehen Zeile für Zeile, die nächste erst nach dem Echo des Geräts. Mit Vorschau, Fortschritt, Abbruch und Bericht. Lehnt das Gerät eine Zeile ab (`% Invalid input`, `Error:`, `syntax error` …), hält easyTTY an und zeigt die Zeile im Zusammenhang, die Spalte aus der `^`-Markierung und die Meldung. Danach korrigieren und weiter, überspringen oder beenden.
- **Sammeländerungen**: Rechtsklick auf einen Ordner oder „Alle Sessions“ ändert Benutzer, Passwort, Anmeldeart, Schlüssel, Keepalive, Gerätetyp oder Tags für alle Sessions darin.
- **Anmeldedaten**: Benutzer mit Passwort und/oder Schlüssel einmal speichern und in vielen Sessions oder als Ordner-Vorgabe verwenden. Passwort ändern an einer Stelle. Quick Connect mit `ops@sw1` nimmt die Anmeldedaten „ops“.
- **Ordner-Vorgaben**: Benutzer, Passwort, Anmeldedaten, Startbefehl, Schlüssel und Sprung-Host am Ordner. SSH-, serielle und Telnet-Sessions darin (auch in Unterordnern) erben sie für leere Felder, der nächste Ordner gewinnt. RDP-Sessions nehmen nur die Anmeldedaten, die an der Session selbst gewählt sind, keine Ordner-Vorgaben. Telnet erbt kein Passwort, weil es unverschlüsselt ginge. Der Editor zeigt geerbte Werte grau an.
- **Sessions in Ordner**: Ein neuer Ordner fragt gleich nach seinen Sessions. Markierte Sessions lassen sich per Rechtsklick oder Ziehen in einen Ordner verschieben, mit Strg kopieren (samt gespeichertem Passwort).
- **Namensschema**: Groß-/Kleinschreibung und Leerzeichen einheitlich halten.
- **Befehls-Schnipsel**: häufige Befehle per Klick oder Alt+J in den aktiven Tab. Platzhalter wie `{{vlan}}` fragt easyTTY vorher ab, `{{session}}`, `{{host}}`, `{{date}}` füllt es selbst.
- **Farben und Gerätetypen**: Die Farbe zeigt das Protokoll (SSH, Seriell, RDP, Lokal), das Icon den Gerätetyp (Switch, Router, Firewall, Konsolenserver, WLAN, Server, eigene). Der Typ ist fest gewählt oder folgt dem Namensanfang (`sw`, `fw` …). Einstellbar unter Einstellungen.
- **Übersicht im Baum**: Ein Klick auf den Pfeil › rechts am Ordner (oder Enter) zoomt hinein, oben steht der Pfad zum Zurückspringen; Rücktaste, Maus-Zurück oder ‹ gehen eine Ebene hoch. Köpfe offener Ordner bleiben beim Scrollen oben stehen. Tags (prod, halle3 …) stehen als Chips über dem Baum und filtern über alle Ordner. Zugeklappte Ordner zeigen, wie viele Sessions darin stecken. Ein Knopf neben dem Filter klappt alles ein oder aus, ein zweiter zeigt die Sessions nach Gerätetyp statt nach Ordner (Ziehen auf einen Typ ordnet zu). Der Filter findet auch Typnamen.
- **Status-Punkte**: ruhig gelb, wenn ein Gerät auf eine Eingabe wartet (Passwort, `[confirm]`, `--More--` …), ein Ring bei neuer Ausgabe in einem Tab, den man gerade nicht sieht.
- **Hervorhebungen**: IP- und MAC-Adressen, Fehler- und OK-Wörter in Farbe, eigene Regeln als Wortliste oder regulärer Ausdruck.

**Dateien und Geräte**

- **SFTP-Browser** pro Tab: Server und PC nebeneinander, Ordner, Drag & Drop aus dem Explorer, Fortschritt mit Abbruch. Downloads überschreiben nie. Bei vorhandenen Namen fragt der Upload: überschreiben, umbenennen oder überspringen. Ersetzt wird erst nach vollständiger Übertragung.
- **Ping-Scan** (Alt+O oder Ordner-Rechtsklick → „Ordner anpingen“): pingt einzelne IPs, Bereiche (`10.0.0.1-50`), Netze (`10.0.0.0/24`), `10.0.0.*` und Namen, bis 4096 Adressen, 64 gleichzeitig. Zeigt Antwortzeit, TTL und auf Wunsch den DNS-Namen, gespeicherte Sessions erkennt er am Namen. „Wiederholen“ pingt immer wieder und meldet, wenn ein Gerät weg ist oder zurückkommt, auch bei geschlossenem Fenster, praktisch nach einem `reload`. Optional prüft er TCP-Ports (z. B. 22, 23, 443, bis 8): offen, zu oder keine Antwort, Geräte, die Ping blocken, aber einen offenen Port haben, zählen als erreichbar. Doppelklick verbindet. „Kopieren ▾“ kopiert erreichbare, unerreichbare oder alle Adressen, auf Wunsch mit Namen oder als Tabelle für Excel. Braucht keine Admin-Rechte. Zeigt beim Tippen, wie viele Adressen die Eingabe ergibt.
- **Subnetz-Rechner** (Alt+M): `10.1.2.77/26`, mit Maske oder Cisco-Wildcard, oder nur `/27` (dann Maske, Wildcard, Anzahl und Schrittweite). Leeres Feld: Tabelle /8 bis /32. Zeigt Netz, Broadcast, Host-Bereich, Anzahl, Maske, Wildcard, Adressart und die Bits binär, dazu fertige Cisco-Zeilen (Interface, Route, ACL, OSPF). Teilt Netze auf, jeder Wert kopiert sich per Klick, jedes Netz lässt sich direkt im Ping-Scan anpingen.
- **Mitschnitt auswerten** (Knopf mit der Pulslinie): öffnet `.pcap`/`.pcapng` (vom Switch, von tcpdump oder einem Mitschnitt-Programm am Spiegel-Port) und macht daraus einen Port-Check: Nachbar per LLDP/CDP mit Port, Mgmt-IP, Native- und Voice-VLAN, DHCP-Server samt Gateway und DNS, Spanning-Tree-Root, HSRP/VRRP, VLANs, Broadcast-Last und Top-Sender, mit Warnungen bei fremdem DHCP-Server, doppelter IP, ARP- oder Broadcast-Sturm, Schleife, Scans, DTP, TCP-Wiederholungen und mehr (ein Klick zeigt die Pakete dazu). Paketliste mit Filter (`dhcp`, `10.0.0.0/24`, `port 22`, `vlan 10`, `!arp`, Text) und fertigen Vorlagen für die Fehlersuche (`problem`, Resets, Wiederholungen, ICMP-/DNS-Fehler, `!rauschen` …), Klick zerlegt ein Paket mit Hex-Ansicht. Liest auch snoop und gzip-gepackte Mitschnitte. Nur lesend, ohne Treiber.
- **TLS entschlüsseln** im Mitschnitt: mit Keylog-Datei (SSLKEYLOGFILE) oder dem RSA-Schlüssel des Servers. HTTP/1.x und HTTP/2 werden als Anfragen und Antworten lesbar, auch nach STARTTLS (Mail, Datenbank). Schlüssel bleiben nur im Speicher.
- **Firmware-Server**: gibt einen Ordner nur lesend per TFTP, HTTP und SCP/SFTP frei und zeigt fertige Befehle wie `copy tftp://…`. Auf Wunsch nimmt er Running-Configs per TFTP an.
- **Running-Config sichern**: Rechtsklick auf den Tab, auch über eine reine Konsole. Landet im wählbaren Config-Ordner.
- **Befehl beobachten**: Rechtsklick auf den Tab führt einen Befehl alle paar Sekunden aus und markiert, was sich geändert hat, etwa beim Warten auf einen Link.
- **Ausgabe in Datei**: Befehle aus dem Einfügen-Fenster oder einem Schnipsel laufen nacheinander, die Ausgabe landet im Config-Ordner. Auf Wunsch eine Datei pro Befehl und gleich geöffnet.
- **SSH-Verbindung**: Rechtsklick auf einen SSH-Tab zeigt Schlüsseltausch, Verschlüsselung, MAC, Hostkey mit Fingerabdruck und Anmeldeart. Verfahren, die nur für alte Geräte zugelassen sind, sind markiert.
- **Server-Status**: Last, RAM, Platten und Prozesse für Linux und Cisco IOS.
- **Session-Logs**: Klartext mit Zeitstempel pro Zeile unter `Dokumente\easyTTY\Logs`.

**Automatisieren und teilen**

- **Aufgaben**: Befehlslisten für mehrere Geräte, von Hand oder geplant. easyTTY wartet auf den Prompt, blättert durch `--More--` und erkennt `% Invalid input`. Geplante Aufgaben laufen nur, solange easyTTY läuft. Verpasste Einmal-Termine werden als „verpasst“ vermerkt, nicht nachgeholt. Platzhalter (`{{vlan}}`) bekommen ihren Wert in der Aufgabe. „Ausgabe als Config sichern“ legt die Ausgabe jedes Geräts als Backup ab und meldet, was sich seit der letzten Sicherung geändert hat.
- **Produktions-Schutz**: Sessions mit dem Tag `prod` fragen nach, bevor `conf t`, `write`, `reload`, `no …` & Co. per Einfügen, Schnipsel, Aufgabe oder Eingabe an alle zu ihnen gehen.
- **KI-Zugriff per MCP** (aus, bis du ihn einschaltest): Claude und andere MCP-Clients können Sessions sehen und Befehle ausführen, nur von diesem PC und nur mit Token. Alles, was an ein Gerät geht, musst du in easyTTY freigeben.
- **Teilen**: Sessions, Ordner und Layouts als `.easytty.json`, ohne Benutzer, Passwörter und Pfade.
- **Import**: PuTTY, SecureCRT und `~/.ssh/config` (ProxyJump wird zum Sprung-Host), Rechtsklick auf „Alle Sessions“.

## Tastenkürzel

Alle Kürzel zeigt **Alt+K**. Die Alt-Kürzel lassen sich in den Einstellungen abschalten, dann geht Alt ans Terminal oder an den Remote-PC.

| Kürzel | Aktion |
|---|---|
| Alt+T, Alt+Enter | Quick Connect (`user@host:port`) |
| Alt+W | Tab oder Fenster schließen |
| Alt+G | Fenster im Layout groß, wieder Raster |
| Alt+Pfeile | Nachbarfenster im Layout, sonst voriger/nächster Tab |
| Alt+1 … 9 | Eintrag 1 bis 9 der Tableiste |
| Strg+Tab, Strg+Shift+Tab | Nächster, voriger Eintrag der Tableiste (die einzige Strg-Taste, Alt+Tab gehört Windows) |
| Alt+S | Seitenleiste ein/aus |
| Alt+E | In den Session-Baum und zurück |
| Alt+B | SFTP öffnen, hineinspringen, schließen |
| Alt+0, Esc | Zurück ins Terminal |
| Alt+I | Server-Status |
| Alt+P | Ping-Scan |
| Alt+Shift+M | Subnetz-Rechner |
| Alt+R, Strg+Pause | Break senden |
| Alt+Shift+F | Firmware-Server |
| Alt+Shift+C | Mitschnitt auswerten |
| Alt+A | Aufgaben |
| Alt+F | Im Terminal suchen |
| Strg+C / Alt+C | Kopieren bei markiertem Text, sonst Befehl abbrechen (`^C`) |
| Strg+V / Alt+V | Einfügen (sicheres Einfügen + Prod-Schutz, auch Rechtsklick) |
| Alt+Shift+S | Befehls-Schnipsel |
| Alt+D | Tab duplizieren |
| Alt+L | Logs & Dateien (Logs, Configs, Schnipsel-Ausgaben suchen und öffnen) |
| Alt+N | Neue Session anlegen (im markierten Ordner) |
| Alt+Shift+N, F7 | Neuer Ordner (im SFTP dort, sonst im Session-Baum) |
| Alt+Shift+T | PowerShell auf diesem PC |
| Alt + / −, Alt+=, Strg+Mausrad | Schriftgröße größer, kleiner, normal |
| Baum: Enter, F2, Entf | Verbinden, bearbeiten, löschen |
| Baum: Strg+Klick, Shift+Klick, Leertaste | Mehrere markieren |
| Baum: Shift+Enter | Session ins offene Layout, ohne offenes Layout neben den aktiven Tab |
| Baum: Strg+Enter | Als neuen Block starten, markierte Sessions zusammen |
| SFTP: Enter, Backspace, F2, Entf, F5, F7, Strg+A, Strg+F | Öffnen, hoch, umbenennen, löschen, aktualisieren, neuer Ordner, alles markieren, filtern |
| Einfügen-Fenster: Enter, Alt+Enter | Senden, neue Zeile |

In RDP-Tabs bleiben Alt+W, E, G, S, K, T, die Ziffern und die Pfeile bei easyTTY, alle anderen Tasten gehen an den Remote-PC.

## Dokumentation

| Dokument | Inhalt |
|---|---|
| [docs/INSTALL.md](docs/INSTALL.md) | Installation, Update, Fehlerbehebung, Bauen aus dem Quellcode |
| [docs/API.md](docs/API.md) | Alle Schnittstellen: Backend, Ereignisse, MCP, Netzwerk, Dateien |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Aufbau, Services und ihre Grenzen |
| [SECURITY.md](SECURITY.md) | Sicherheitsmodell, Schwachstellen melden |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Mitmachen, Tests, Regeln |
| [CHANGELOG.md](CHANGELOG.md) | Änderungen |
| [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) | Verwendete Bibliotheken und Lizenzen |

## Einsatz von KI

easyTTY wird mit KI entwickelt. Große Teile von Code, Tests und Dokumentation sind
mit [Claude](https://claude.com/claude-code) von Anthropic entstanden, unter Anleitung
und Prüfung des Maintainers. Auch die Sicherheits- und Code-Reviews liefen mit
KI-Unterstützung. Commits, an denen die KI beteiligt war, tragen eine
`Co-Authored-By`-Zeile.

Tests und CI prüfen jede Änderung, trotzdem kann KI-erzeugter Code Fehler enthalten.
Nutze easyTTY auf produktiven Geräten mit der gleichen Vorsicht wie jedes andere
Werkzeug, und melde Fehler gern als Issue.

Davon zu trennen ist der optionale **KI-Zugriff** im Programm: Er ist standardmäßig aus
und sendet von sich aus nichts an einen KI-Dienst.

## Lizenz

[MIT](LICENSE) © 2026 skriptedd. Maintainer: skriptedd.

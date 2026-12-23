# Changelog

## 0.4.3 (2026-12-23)

### New

- **Configurable Tags & Standard Tags (*Settings → Colors & Rules*):**
  - View, edit, add, and remove tags with custom colors and per-tag risky-command guard
    (`Schutz` / `Guard`) plus 1-click reset to defaults.
  - Ships with 6 built-in standard tags: `prod` (red, guard), `dmz` (pink, guard), `staging`
    (amber), `core` (blue), `mgmt` (purple), and `lab` (green).
  - Standard tags appear as 1-click colored chips in the Session Editor, color the tree's
    tag filter chips, and render colored guard badges (`PROD`, `DMZ`, or any custom guarded
    tag) in the session tree.

## 0.4.2 (2026-12-23)

### New & Fixed

- **Interactive Keyboard Trainer in Onboarding Tutorial:** Step 2 of the tutorial now lets you
  press the core `Alt+…` shortcuts live on your keyboard with instant green checkmarks,
  progress counter, and feedback without triggering actions behind the modal.
- **Complete English Translations Across All Dialogs:** Expanded `i18n.js` by 460+ strings
  covering Session/Folder/Bulk-Edit dialogs (Keepalive, Jump Host, Port Forwards, Serial,
  Telnet, RDP), SFTP, Firmware Server, Packet Capture, Tasks, MCP, Snippets, Share, Paste,
  Broadcast, SSH Info, and status bar states; fixed `Alt+Shift+S` snippet anchor in English mode.

## 0.4.1 (2026-12-23)

### Fixed

- **Onboarding Tutorial:** Fixed nested key arrays in the Keyboard-First step rendering as
  `,[object HTMLElement]` instead of `<kbd>` key badges (`settingsDialog.js` & `ui.js`).

## 0.4.0 (2026-12-23)

### New & UI

- **Full Bilingual UI (English & German) & English GitHub Docs:**
  - easyTTY now automatically follows your Windows system language (`English` or `Deutsch`)
    and lets you switch languages live anytime under *Settings → General → Language*.
  - `README.md`, `CONTRIBUTING.md`, `SECURITY.md`, `docs/INSTALL.md`, `docs/ARCHITECTURE.md`,
    and GitHub Actions workflows are now in English.
- **First-Run Onboarding Tutorial & 1-Click Demo Structure:**
  - New 3-step first-run wizard (also reopenable anytime from *Settings → General*):
    1. Language & automatic session logging
    2. Keyboard-first workflow guide (`Alt+E`, `Alt+T`, `Alt+←/→`, `Alt+G`, `Alt+P`, `Alt+B`, `Alt+K`)
    3. Folder hierarchy, `#prod` red tags, device icons, naming schemes, and an optional
       5-device example folder structure (`Example Structure (Demo)`) with a **1-click remove
       button** right above the session tree.
- **Ping & Scan Renaming & Subnet Calculator Handoff:**
  - Renamed Ping-Scan to **Ping & Scan** with clear tabs: **Net & Port Scan** (`Netz- & Port-Scan`)
    and **Continuous Ping** (`Dauerping`).
  - Opening **Ping & Scan** from the Subnet Calculator no longer auto-starts a ping immediately —
    you can adjust the target (quick chips for full subnet, entered IP, or first host IP) or
    switch to **Continuous Ping** before starting.
- **Packet Capture Start Guide:**
  - Opening **Packet Capture** (`Mitschnitt`) now shows a readable 4-card overview of what can
    be analyzed (Port Check, Automatic Diagnostics, Packet Filter & Hex View, TLS Decryption)
    with a primary **Open capture file…** button instead of immediately popping up a file dialog.

### Fixed (23 Bugs from Full Codebase Bug Hunt + Security Updates)

- **Windows IPv6 Ping (`internal/ping`):** Fixed `ICMPV6_ECHO_REPLY` struct alignment offsets
  (`Status` at byte 28, `RoundTripTime` at byte 32 instead of 26/30).
- **Packet Capture / TLS (`internal/capture`):** Fixed `dechunk` consumed-byte accounting for
  HTTP/1.1 keep-alive streams larger than 4,096 bytes and prevented TLS 1.3 `openDir` from
  permanently abandoning the handshake key after a single failed/plaintext record.
- **Embedded RDP (`internal/rdpview`):** Fixed Windows `wake` event handle double-close on
  startup failure and synchronized `SetEvent` against `CloseHandle` during `Shutdown()`.
- **Serial Auto-Login (`app_seriallogin.go`):** Stopped sending a blind wake-up `\r` when
  `initial` output already ends with a login or CLI prompt.
- **Firmware Server (`internal/fwserver`):** Bounded `freeUploadPath` and aborted immediately
  on non-`ErrNotExist` stat errors (preventing an `uploadMu` deadlock); `tftpServer.release`
  now checks socket ownership before deleting an active transfer slot.
- **Concurrency & Lifecycle:** Prevented automation transcript writes after close
  (`internal/automation`), blocked `Paste` while `Tap` is active (`internal/terminal`),
  checked `ctx.Done()` during `ErrTapBusy` retry (`app_visible.go`), verified connection
  identity before caching SFTP clients across reconnects (`app_sftp.go`), fixed zero-length
  `TelnetConn.Read` infinite loop, reset `statusKind` on reconnect, and resolved symlinks in
  `removeUpdateLeftovers`.
- **Frontend:** Fixed offline Firmware Server crash (`state.addresses?.[0]?.ip`), fixed
  `ping.js` mode/eventLog desync on failed start & stale runs, added async double-open /
  re-entrancy guards, fixed split-gutter drag freezing over RDP tiles (`setDragActive`),
  fixed tabbar DOM desync on rejected drops, synced SFTP `Shift+Arrow` cursor, and fixed
  dead `cancelFind()` on tab close.
- **Security / Dependencies:** Upgraded Go to `1.27.5`, `github.com/pkg/sftp` to `v1.13.13`,
  and `golang.org/x/net` to `v0.65.0` (`govulncheck`: 0 vulnerabilities).

## 0.3.28 (2026-12-18)

### Neu & Oberfläche

- **Dauerping im Ping-Tool (`ping -t`):** Das Ping-Tool (`Alt+P`) hat jetzt neben dem
  **Ping-Scan** einen eigenen **Dauerping**-Modus für bestimmte IPs und Hostnamen:
  - Intervall ab **1 s** (Schnell-Chips `1 s`, `2 s`, `5 s`, frei bis 3600 s).
  - Eigene, separat gespeicherte Ziel-IP-Liste als Chips (`Enter` zum Hinzufügen, `×` zum
    Entfernen) – dein Ping-Scan bleibt davon unberührt.
  - Live-Ansicht pro IP mit Statuspunkt, aktueller Latenz, **Min / Ø / Max ms**,
    **Verlustquote**, „seit HH:MM:SS“ und einer **40-Ping-Balkenleiste** (grün nach Latenz
    skaliert, rot bei Paketverlust).
  - Live-Ereignislog für Ausfälle und Rückkehr (auch bei geschlossenem Fenster) mit Log- und
    Excel-Export (inkl. Min/Ø/Max).
  - Direktstart per Rechtsklick auf eine Session im Baum (**„Dauerping starten“**) oder auf
    einen Host im Ping-Scan (**„Dauerping auf `<IP>` starten“** / **„Zur Dauerping-Liste
    hinzufügen“**).

## 0.3.27 (2026-12-14)

### Behoben

- **Auto-Update bei gesperrter `easyTTY.exe`:** Wenn beim Neustart noch ein weiterer Prozess
  (z. B. `easyTTY.exe --mcp`, ein zweites Fenster oder der Virenscanner) ein Handle auf
  `easyTTY.exe` hält, fällt der Update-Helfer nach 6 s automatisch auf Umbenennen + Kopieren
  zurück (was Windows auch bei laufender Exe erlaubt), statt nach 60 s still wieder die alte
  Version zu starten. Sollte ein Update dennoch scheitern, zeigt easyTTY den Grund nach dem
  Neustart direkt als Fehlermeldung an.

## 0.3.26 (2026-12-14)

### Neu & Oberfläche

- **Split-Fenster per Ziehen in der Größe anpassen:** Alle Trennlinien zwischen Kacheln in
  geteilten Ansichten (Spalten und Zeilen, inkl. Master-Layout `1 groß + 2`, `2×2` und `3×2`)
  lassen sich jetzt direkt mit der Maus verschieben. Beim Hovern leuchtet die Trennlinie in der
  Akzentfarbe auf, Terminals und RDP-Fenster passen ihre Größe live an, und ein Doppelklick auf
  eine Trennlinie setzt die Proportionen dieser Achse wieder zurück.

## 0.3.25 (2026-12-14)

### Behoben

- **Ping-Scan:** IPv4-Bereiche bis `255.255.255.255` (z. B. `255.255.255.254-255`) konnten die
  Adress-Vorschau in eine Endlosschleife schicken (`a.IsValid()`-Prüfung ergänzt).
- **Mitschnitt / TLS 1.3:** Entschlüsselung nach einem `HelloRetryRequest` im Middlebox-
  Compatibility-Mode (Dummy-`ChangeCipherSpec`) funktioniert jetzt; entschlüsselte TLS-Sessions
  ohne Nutzdaten zeigen sauber „Keine Nutzdaten.“ statt eines Fehlers.
- **Firmware-Server:** Dialog stürzt im Offline-Modus (ohne aktive IPv4-Schnittstelle) nicht mehr ab.
- **Aufgaben & Config-Backups:** Unveränderte Sicherungen zeigen jetzt sauber „unverändert seit
  der letzten Sicherung“ statt „undefined Zeilen geändert“; abgebrochene Läufe ohne gestartetes
  Gerät lassen sich fehlerfrei öffnen.
- **Telnet-/Serial-Anmeldung:** Schnelle Login-Prompts direkt nach dem Verbinden werden aus dem
  Puffer (`Tail`) übernommen statt übersehen; bei gespeichertem Benutzer ohne Passwort blockiert
  der Login-Watcher den Tab nicht mehr 30 s lang.
- **Sicheres Einfügen:** Farbige `--More--`-Pager und farbige CLI-Prompts (ANSI-Farbcodes) werden
  jetzt zuverlässig erkannt und weitergeblättert.
- **Reconnect:** Beim Neuverbinden einer noch offenen SSH-/Telnet-/Local-Session wird die alte
  Verbindung vorher sauber freigegeben, damit sie bei einem Fehler nicht im Hintergrund weiterläuft.
- **Tabs, Baum, SFTP, RDP & Einstellungen:** Tableiste synchronisiert sich nach Drag-&-Drop-Split
  und Umsortieren sofort (inkl. `1`–`9`-Nummern); RDP-Tastenabfang ignoriert `Alt+Shift`-Kombis
  statt sie als `Alt`-Kürzel auszuführen; `#prod`-Tag und Name aktualisieren sich auch in offenen
  Tabs; Baum-Filter zeigt „Keine Treffer.“ korrekt an, Sticky-Ordnerköpfe ohne Spalt/Durchscheinen;
  Einstellungen behalten einen im Firmware-Dialog geänderten Config-Ordner; SFTP-Auswahl per
  `Shift+Pfeil` markiert wieder über mehrere Zeilen; `Alt+Shift+N` funktioniert auch aus Eingabefeldern.

## 0.3.24 (2026-12-10)

### Neu & Oberfläche

- **Klarere Tabs & Split-Fenster:** Jeder offene Tab und jedes Split-Fenster bekommt automatisch
  eine eigene ruhige Akzentfarbe aus einer 8-Farben-Palette; Sessions mit `#prod` sind immer
  Rot inkl. `PROD`-Badge. Inaktive Split-Fenster werden leicht abgedunkelt, das aktive Fenster
  sticht mit farbigem Rahmen und 28-px-Kopfzeile (fetter Name, dezenter Host, `×`-Knopf)
  sofort hervor. Tabs sind breiter (bis 260 px), tragen Nummern `1`–`9` (`Alt+1…9`) und zeigen
  den Ordnerpfad im Tooltip.
- **Tab-Split per Drag & Drop:** Einen Tab auf die Mitte eines anderen Tabs (oder Layout-Blocks)
  in der Tableiste ziehen splittet beide direkt nebeneinander bzw. fügt den Tab ins Layout ein;
  die Ränder sortieren weiter um.
- **Neue Geräte-Icons & ruhiger Session-Baum:** Alle 9 Geräte-Icons sowie Ordner-, Ebenen- und
  Serial-Icons wurden als abgerundete `1.75px`-Vektor-SVGs neu gezeichnet. Icons im Baum sind
  neutral statt einheitlich blau; Protokoll-Badges (`COM`, `TEL`, `RDP`, `PS`) erscheinen nur
  bei Nicht-SSH. Offene Sessions zeigen im Baum links die Farbe ihres offenen Tabs. Direkte
  Sessions eines Ordners stehen vor seinen Unterordnern (mit Trennlinie), Doppelklick-Zoom auf
  Ordnern ist entfernt (Zoom über `›` oder `Enter`).
- **Aufgeräumte Topbar & Einstellungen:** `+ Session` / `+ Ordner` sitzen jetzt im Kopf der
  Seitenleiste, die 5 Netzwerk-Tools sind in der Topbar gruppiert, alle Toolbar-/Tab-/Aufgaben-
  Icons nutzen einheitliche SVGs, die Firmware-Fortschrittskarte überlappt keine Toasts mehr,
  und die Einstellungen sind in 6 Kategorien mit Seiten-Navigation gegliedert.
- **QWERTZ-Tastenkürzel & smartes `Strg+C` / `Strg+V`:** `Strg+C` kopiert bei markiertem Text
  und sendet sonst wie gewohnt `^C`; `Strg+V` fügt über das sichere Einfügen ein. Die
  `Alt`-Kürzel wurden nach deutscher QWERTZ-Ergonomie sortiert (`Alt+F` Suchen, `Alt+G` Fenster
  groß, `Alt+N` Neue Session, `Alt+P` Ping-Scan; sekundäre Tools auf `Alt+Shift`, u. a.
  `Alt+Shift+C` Mitschnitt, `Alt+Shift+F` Firmware, `Alt+Shift+M` Subnetz, `Alt+Shift+S`
  Schnipsel, `Alt+Shift+T` PowerShell, `Alt+Shift+N` Neuer Ordner).

### Behoben & Sicherheit

- **Frontend:** SFTP-Home-Knopf (`⌂`) auf Server-Seite stürzte ab; Fehler-Toasts in Mitschnitt/TLS
  nutzten `"error"` statt `"err"`; Hover-Drehung auf `.ico-svg` gilt nur noch für Refresh-Icons;
  sauberes Cleanup in `Tab.dispose()`; Singleton-Guards gegen doppelte Ping-/Firmware-/Aufgaben-
  Dialoge; Ping-Netz-Chip aktualisiert die Adress-Vorschau; Kachel-Drag per Titelzeile setzt
  `draggedTab`.
- **Backend & Netzwerk-Tools:** TLS-1.3-Entschlüsselung ohne Handshake-Secrets bricht nicht mehr
  durch hochgezählte Sequenznummern ab; `OpenConfigFile` prüft wie `OpenFile` Dateiendungen und
  löst Symlinks/Junctions in `insideDir` auf; Cisco IOS-XE-RAM-Ausgaben (`…K total`) werden
  korrekt geparst; `AutoConfirm` beantwortet `[yes/no]:` mit `yes` und arbeitet case-insensitive;
  `Task.Validate()` akzeptiert Platzhalter-Variablen case-insensitive; `terminal.Manager` wartet
  beim Trennen/Beenden sauber auf `pump()`; `rdpview.Host.Shutdown` beendet den STA-Thread
  sauber mit Timeout; Concurrency-/Lifecycle-Fixes in `applyMCP`, `startDial`, `SSHConn`,
  `ping.Monitor`, `store.CopySessions` (behält Enable-Passwort), `fwserver`, `mcpserver.Bridge`
  und `approval.Gate`.
- **Wartung & Doku:** `dialSSH`, `defaultUserDir` und Store-Verschlüsselung dedupliziert,
  `dialogs.js` in `prompts.js` und `settingsDialog.js` aufgeteilt, `ARCHITECTURE.md`, `API.md`,
  `README.md` und `SECURITY.md` aktualisiert.

## 0.3.23 (2026-12-10)

### Behoben

- RDP-Sessions konnten keine gespeicherten Anmeldedaten nutzen: Die Auswahl fehlte im Editor,
  und eine per Sammelbearbeitung gesetzte ging beim Speichern verloren. Jetzt nimmt RDP Benutzer
  (z. B. `DOMÄNE\benutzer`) und Passwort aus den gewählten Anmeldedaten, eigene Felder gehen
  vor. Ordner-Vorgaben gelten für RDP bewusst nicht, das sind meist Geräte-Logins.

## 0.3.22 (2026-12-10)

### Neu

- Paketliste: Auswahl „Vorlage…“ neben dem Filter mit fertigen Filtern für die Fehlersuche (alle
  Probleme, ohne Grundrauschen, SYN, Resets, Wiederholungen, volles Empfangsfenster, ICMP- und
  DNS-Fehler, DHCP-NAK, Fragmente, Klartext-Protokolle) und für Netz und Switch (DHCP, ARP, DNS,
  Broadcast, Switch-Protokolle, Nachbarn, Gateways …).
- Neue Filterwörter dafür: `problem`, `syn`, `reset`, `wiederholung`, `fenster`, `icmpfehler`,
  `dnsfehler`, `nak`, `fragment`, `klartext`, `l2`, `nachbar`, `gateway`, `rauschen`. Sie lassen
  sich kombinieren, z. B. `problem 10.0.0.5` oder `!rauschen vlan 20`.

## 0.3.21 (2026-12-10)

### Neu

- Mitschnitt: TLS entschlüsseln. Neuer Reiter „TLS“ listet alle TLS-Verbindungen (auch nach
  STARTTLS) mit Servername, Version und Cipher. „Schlüssel laden…“ nimmt eine Keylog-Datei
  (SSLKEYLOGFILE, für TLS 1.0 bis 1.3) oder den privaten RSA-Schlüssel des Servers (PEM, ohne
  Forward Secrecy). Schlüssel, die schon in einer pcapng stecken, werden sofort genutzt. HTTP/1.x
  und HTTP/2 erscheinen als Anfragen und Antworten (gzip entpackt), andere Protokolle als Text
  oder Hex. Kann SSL 3.0 bis TLS 1.3, AES-GCM/CBC, ChaCha20, 3DES, DES, RC4, Renegotiation und
  fortgesetzte Sitzungen. Die Schlüssel bleiben nur im Speicher.
- Port-Check prüft viel mehr: ARP-Sturm, ARP-Scan und unbeantwortete ARP-Anfragen,
  Gratuitous-ARP-Flut (Spoofing?), Schleifen (dasselbe Broadcast-Paket immer wieder), UplinkFast-
  Umschaltung, LLDP-Abmeldung, Pause-Frames, zwei aktive HSRP-Router, mehrere IPv6-Router,
  DHCP ohne Angebot und NAKs, Master-Browser-Wahlen, ICMP unerreichbar/TTL/Umleitung,
  DNS-Fehler, überlappende IP-Fragmente (Teardrop), Portscan, Netz-Scan, SYN ohne Antwort,
  TCP-Wiederholungen und volles Empfangsfenster. Ein Klick auf eine Warnung zeigt die Pakete dazu.
- Mitschnitt öffnet auch snoop-Dateien und gzip-gepackte Mitschnitte (`.pcap.gz` …).

### Geändert

- „Ping-Pool“ heißt jetzt „Ping-Scan“.

### Behoben

- Ein ARP-Sturm von gut 20 Anfragen pro Sekunde blieb im Port-Check unerkannt (die Grenze lag
  bei 500 Broadcasts pro Sekunde).

## 0.3.20 (2026-12-09)

### Neu

- Mitschnitt auswerten (Knopf mit der Pulslinie): öffnet `.pcap`- und `.pcapng`-Dateien, nur
  lesend und ohne Treiber, und zeigt als Port-Check, was am Port los ist: Nachbar-Switch per
  LLDP/CDP (Name, Port, Mgmt-IP, Native- und Voice-VLAN, Plattform), DHCP-Server mit Gateway,
  Maske, DNS und Lease, Spanning Tree (Root-Bridge, Kosten, Topologie-Änderungen),
  HSRP/VRRP-Gateways und IPv6-Router, VLANs, Broadcast- und Multicast-Last, Protokolle und
  wer die meisten Daten schickt. Warnt bei mehreren DHCP-Servern, doppelten IPs,
  uneinigen Root-Bridges, DTP am Port und Broadcast-Spitzen.
- Paketliste mit Filter: Protokolle (`dhcp`, `arp`, `stp` …), Adressen und Netze, MACs in jeder
  Schreibweise, `port 22`, `vlan 10`, Verneinung mit `!` und freier Text. Ein Klick auf eine
  Zeile im Port-Check zeigt die Pakete dazu, ein Klick auf ein Paket zerlegt es Schicht für
  Schicht mit Hex-Ansicht.

### Behoben

- docs/API.md nannte noch `SubnetInfo`, das es seit 0.3.19 nicht mehr gibt.

## 0.3.19 (2026-12-09)

### Neu

- Ping-Pool: zeigt schon beim Tippen, wie viele Adressen die Eingabe ergibt (oder was daran
  falsch ist).
- Platzhalter in Schnipseln und Aufgaben: `{{vlan}}` fragt easyTTY einmal ab (Schnipsel) oder
  nimmt den in der Aufgabe gespeicherten Wert; `{{session}}`, `{{host}}`, `{{user}}`, `{{date}}`
  und `{{time}}` füllt es pro Gerät selbst. Ohne Wert geht nichts raus.
- Aufgaben als Config-Backup: „Ausgabe als Config sichern“ legt die Ausgabe jedes Geräts im
  Config-Ordner ab und vergleicht sie mit der letzten Sicherung. Im Ergebnis steht „unverändert“
  oder „4 Zeilen geändert“ mit „Vergleichen“.
- Enable-Passwort pro Session: Zeigt das Gerät nach dem Login „>“, senden Tab, Startbefehl,
  Aufgaben und KI-Läufe „enable“ und das Passwort. Verschlüsselt gespeichert, nie geteilt.
- Produktions-Schutz: Sessions mit dem Tag `prod` fragen nach, bevor Befehle wie `conf t`,
  `write`, `reload`, `no …` oder `delete` per Einfügen, Schnipsel, Aufgabe oder Eingabe an alle
  zu ihnen gehen. Enter bestätigt die Frage nicht. Tippen in einem einzelnen Tab bleibt frei.
- SSH-Config importieren (Rechtsklick auf „Alle Sessions“): jeder Host aus `~/.ssh/config` mit
  HostName, User, Port und Schlüssel; ProxyJump auf einen Host derselben Datei wird zum
  Sprung-Host.
- Quick Connect mit Anmeldedaten: `ops@sw1` nimmt Benutzer, Passwort und Schlüssel der
  gespeicherten Anmeldedaten „ops“.
- Befehl beobachten (Rechtsklick auf den Tab): führt z. B. `show interfaces status` alle paar
  Sekunden aus und markiert die geänderten Zeilen.
- Wird im Hintergrund etwas Langes fertig (Einfügen, Aufgabe, Firmware-Übertragung, ein Gerät
  im Ping-Pool kommt oder geht), blinkt easyTTY in der Taskleiste.

### Verbessert

- Subnetz-Rechner versteht auch nur ein Präfix (`/27` oder `27`), eine Maske
  (`255.255.255.224`) oder eine Wildcard (`0.0.0.31`) allein. Er zeigt dann Maske, Wildcard,
  Anzahl, Schrittweite (`32 im 4. Oktett`, `8 Netze pro /24`) und wo die Netze beginnen
  (0, 32, 64 …). Bei leerem Feld steht eine Tabelle /8 bis /32 da, ein Klick übernimmt die Zeile.
- Ein laufendes Einfügen bricht erst bei zweimal Esc ab (ein einzelnes Esc aus Gewohnheit
  schnitt sonst eine Config mittendrin ab). Strg+Enter steht jetzt an den Knöpfen und in der
  Kürzel-Übersicht.

### Behoben

- Ping-Pool: Auf einem deutschen Windows zeigte ein geschlossener Port „keine Antwort“ statt
  „zu“ (die Fehlermeldung lautet dort „verweigerte“, nicht „refused“).
- Eingabe an alle: „Eingabe an alle aus“ im Vergleichsfenster schaltete sie nach einem Halt
  wieder ein statt aus. Jetzt ist sie wirklich aus.
- Eingabe an alle hielt fälschlich an, wenn ein Gerät langsamer antwortet (Namensauflösung,
  AAA): Eine Antwort gilt erst als fertig, wenn der Prompt zurück ist oder das Fenster 3 s
  schweigt. Fehlerwörter zählen nur in den ersten Zeilen einer Antwort, nicht tief in einer
  Ausgabe; scheitern alle Fenster auf dieselbe Art („could not resolve host sw1/sw2“), hält
  nichts an. Fenster mit vim/less/top werden nicht verglichen, ein zweites Enter vor der
  Antwort verwirft den Vergleich, und ein Fenster, das die Ansicht verlässt, verliert sein
  „weicht ab“.
- Break: Alt+R oder Strg+Pause gedrückt halten sendet einen Break, nicht einen pro
  Tastenwiederholung. Ein SSH-Server, der auf das Break nicht antwortet, hält den Knopf nicht
  mehr fest (nach 5 s Fehlermeldung).
- Ping-Pool: „alle 5 s“ zählt ab dem Start einer Runde; vorher kam die Dauer der Runde dazu
  (bei vielen toten Adressen ein Vielfaches). Namen werden jede Runde neu aufgelöst, ein Gerät
  mit neuer Adresse wird dort gepingt. DNS-Namen der Antwortenden bremsen die Runde nicht
  mehr. Die Sammelmeldung zählt alle Änderungen, nicht nur die ersten 50. IPv6-Adressen mit
  Zone (fe80::1%12) werden mit klarer Meldung abgelehnt statt jede Runde zu scheitern.
- Firmware-Server: Gefälschte TFTP-Anfragen ohne Antwort können die 16 Plätze nicht mehr
  blockieren, der älteste unbeantwortete macht einem neuen Gerät Platz. Ein Upload-Ordner,
  der über eine Verknüpfung im Firmware-Ordner liegt, wird abgelehnt wie ein direkter.
- SFTP: Ein hochgeladener Ordner, der eine Verknüpfung (Junction) ist, wurde still
  übersprungen.
- KI/MCP: Per MCP gespeicherte Aufgaben beantworten `[confirm]`-Fragen (erase, reload) nur
  noch, wenn der Client das ausdrücklich verlangt. Die MCP-Brücke folgt keinen Umleitungen
  mit ihrem Zugangsschlüssel.
## 0.3.18 (2026-12-08)

### Neu

- **Subnetz-Rechner** (Alt+M, Knopf oben): `10.1.2.77/26`, `10.1.2.77 255.255.255.192` oder
  Cisco-Wildcard `10.1.2.64 0.0.0.63`. Zeigt Netz, Netzmaske, Präfix, Wildcard, Host-Bereich,
  Broadcast, Anzahl, Adressart (privat, CGNAT, Multicast …) und Adresse und Maske binär. Dazu
  fertige Cisco-Zeilen für Interface, Route, ACL und OSPF. „Aufteilen“ zerlegt ein Netz in
  kleinere (bis 8 Stufen). Jeder Wert kopiert sich per Klick, Enter kopiert das Netz, jedes
  Netz lässt sich direkt im Ping-Pool anpingen. /31 und /32 werden richtig gerechnet.
- **Ping-Pool prüft TCP-Ports:** Feld „Ports prüfen“ (bis 8, auch `ssh`, `https` oder
  `8080-8082`) und Schnellwahl SSH 22, Telnet 23, HTTPS 443, RDP 3389. Pro Gerät steht jeder
  Port als offen (grün), zu (durchgestrichen: Gerät da, Dienst nicht) oder keine Antwort.
  Geräte, die Ping blocken, aber einen offenen Port haben, zählen als erreichbar („kein
  Ping“). Filter und Kopieren je Port, die Tabelle für Excel hat eine Spalte pro Port.

### Intern

- Die CI prüft jetzt auch die Logik der Oberfläche (`node --test frontend/tests`).

## 0.3.17 (2026-12-04)

### Neu

- **Eingabe an alle (Alt+X) passt auf:** Nach jedem Enter sammelt easyTTY die Antworten aller
  Fenster. Meldet eins einen Fehler (`Permission denied`, `command not found`, `No such file`,
  `% Invalid input`, `not in the sudoers` …) und die anderen nicht, hält die Eingabe an alle an.
  Das Fenster wird rot markiert und nennt den Fehler in seiner Kopfzeile, getippt wird nur noch
  im aktiven Fenster, um es dort zu richten. Alt+X macht weiter. „Vergleichen“ (auch im
  Tab-Menü) zeigt die Antworten nebeneinander: Fehler rot, Zeilen, die anderswo fehlen, gelb.
  Scheitert der Befehl überall gleich, hält nichts an. Vollbild-Programme (vim, top) und
  Cisco-Syslog-Zeilen zählen nicht.

### Verbessert

- Ping-Pool: „Kopieren ▾“ statt nur „Erreichbare kopieren“. Erreichbare, ohne Antwort oder alle,
  jeweils nur die Adressen oder mit Namen (Session-Name, sonst der eingetippte Name, sonst DNS;
  durch Tab getrennt, landet in Excel in zwei Spalten). Dazu „Alle als Tabelle“ mit Status,
  Antwortzeit und TTL samt Kopfzeile.

## 0.3.16 (2026-12-04)

### Neu

- **Ping-Pool** (Alt+O, Knopf oben oder Ordner-Rechtsklick → „Ordner anpingen“): pingt viele
  Adressen auf einmal. Einzelne IPs, Bereiche (`10.0.0.1-50`, `10.0.0.1-10.0.1.20`), Netze
  (`10.0.0.0/24`), `10.0.0.*` und Namen, bis 4096 Adressen, 64 gleichzeitig. Ein Klick übernimmt
  das eigene Netz. Die Liste zeigt Antwortzeit, TTL (mit Tipp, ob Netzwerkgerät, Windows oder
  Linux), auf Wunsch den DNS-Namen und den Namen der passenden Session. Filter für erreichbar
  und ohne Antwort, erreichbare Adressen kopieren, Doppelklick verbindet.
- „Wiederholen alle n s“ pingt immer weiter und zeigt den Verlust pro Gerät. Kommt ein Gerät
  zurück oder geht weg, meldet easyTTY das auch bei geschlossenem Fenster, etwa beim Warten auf
  einen Switch nach dem `reload`. Unter Windows läuft der Ping ohne Admin-Rechte.

## 0.3.15 (2026-12-02)

### Neu

- **Break senden** ist jetzt schnell zur Hand: Knopf „Break“ in der Werkzeugleiste von Serial-
  und Telnet-Tabs, Kürzel Alt+R (R wie ROMMON) oder Strg+Pause (die Taste „Break“, geht auch mit
  abgeschalteten Alt-Kürzeln) und weiter im Tab-Menü. Jetzt auch bei SSH,
  für Konsolenserver nach RFC 4335. Lehnt der Server ab (normales OpenSSH), sagt easyTTY das,
  statt still nichts zu tun. Jeder gesendete Break steht im Session-Log.

## 0.3.14 (2026-12-01)

### Verbessert

- Ordner-Zoom geht leichter: ein Pfeil › rechts am Ordner (beim Drüberfahren) zoomt mit einem
  Klick hinein, ‹ in der Pfadzeile, Rücktaste oder die Maus-Zurück-Taste gehen eine Ebene hoch.
  Der Wechsel gleitet kurz, und zurück bleibt der Ordner markiert, aus dem man kam. Der
  Doppelklick klappt den Ordner vorher nicht mehr auf und wieder zu.

### Behoben

- Ein Schlüssel aus den Ordner-Vorgaben sperrte Sessions mit eigenem Passwort aus: Sie
  meldeten sich nur noch mit dem Schlüssel an. Jetzt kommt erst der Schlüssel, dann das Passwort.
- Ältere easyTTY-Versionen konnten beim Speichern Tags, Startbefehle, Telnet-Sessions und den
  Schutz importierter Sessions vor fremden Logins verwerfen. Solche Dateien sind jetzt als
  Version 2 markiert, ältere Versionen öffnen sie nicht mehr.
- Eine KI-Ausführung konnte in einen Tab mit PowerShell tippen, wenn die Session von „Lokal“
  auf SSH umgestellt wurde, während der Tab noch offen war.
- Neu verbinden während der Telnet- oder Konsolen-Anmeldung: Der alte Anmelde-Wächter griff
  den neuen Tab, die automatische Anmeldung fiel aus. Nach abgelehnter Anmeldung schickt der
  Startbefehl kein Enter mehr an den Login.
- Einfügen: Auch ohne Echo wartet easyTTY jetzt auf Prompt oder Pause, statt blind
  weiterzuschicken. Farbiges Echo (RouterOS, fish) wird erkannt, Log-Meldungen mit Zeitstempel
  verdecken keinen Fehler mehr, nach Verbindungsabbruch stimmt die Stoppzeile.
- Eingabe an alle: geht nicht mehr in Fenster, in die gerade eingefügt wird oder eine KI tippt,
  schickt keine Terminal-Antworten (Cursorposition, Fokus) mit und schaltet sich ab, wenn ein
  neues Fenster in die Ansicht kommt.
- Telnet- oder RDP-Session auf SSH umgestellt: Port wird 22 statt 23 oder 3389.
- In einen Ordner gezoomt: Entf, F2 und Enter wirken nicht mehr auf eine Session, die gerade
  nicht zu sehen ist.
- Telnet nimmt kein Passwort mehr aus den Ordner-Vorgaben (meist das SSH-Admin-Passwort), weil
  Telnet es unverschlüsselt schickt. Ein eigenes Passwort oder eigens zugewiesene Anmeldedaten
  gelten weiter; den Benutzer erbt Telnet wie bisher.
- Eine Session, die ein Ordner als Sprung-Host nutzt, lässt sich nicht mehr auf seriell oder
  Telnet umstellen; vorher verbanden die Sessions im Ordner dann still direkt, am Bastion-Host
  vorbei. Wird der Sprung-Host gelöscht, verschwindet er auch aus den Ordner-Vorgaben.
- KI-Ausführungen warten, bis ein laufendes Einfügen (etwa der Startbefehl) fertig ist, statt
  dazwischenzutippen, und tippen nach einem Neuverbinden nicht in die neue Verbindung weiter.
- Der Startbefehl drückt kein Enter mehr, wenn schon eine Login-Frage auf dem Bildschirm steht.
- Telnet: Strg+J nach einem Enter geht nicht mehr verloren.
- Einfügen: eine Leerzeile bekommt keinen Fehler der Zeile davor angehängt, und die Ausgabe
  direkt beim Start eines Einfügens geht nicht mehr verloren oder doppelt ein (falsche
  `^`-Spalte in Zeile 1).
- Das Fenster wächst nicht mehr bei jedem Start, wenn zwei Bildschirme verschieden skaliert sind.
- PuTTY-Import: Session-Namen mit Umlauten („Büro“) kommen richtig an, Schlüssel auf einer
  Netzwerkfreigabe werden nicht übernommen.
- Session-Maske: der Gerätetyp „Automatisch“ erkennt auch den Host einer Telnet- oder
  RDP-Session.
- Die Suche im Baum findet auch im Ordner-Zoom alle Sessions; mit leerem Filter ist der Zoom wieder da.

## 0.3.13 (2026-11-29)

### Neu

- Telnet als Protokoll für alte Switche und Konsolenserver: Host, Port (23), Benutzer und
  Passwort, die easyTTY wie bei der seriellen Konsole bei „Username:“/„Password:“ einträgt.
  Fenstergröße und Terminaltyp werden ausgehandelt, Break geht als Telnet-BRK. Läuft auch in
  Aufgaben und über MCP. PuTTY- und SecureCRT-Import übernehmen Telnet-Sessions jetzt, statt
  sie zu überspringen. Der Editor warnt, dass Telnet unverschlüsselt ist; Farbe gelb.
- Startbefehl pro Session oder als Ordner-Vorgabe (z. B. `terminal length 0`): Nach dem Login
  wartet easyTTY auf den Prompt und tippt die Zeilen wie beim sicheren Einfügen, hält an einer
  abgelehnten Zeile an. Bei Konsole und Telnet nur, wenn wirklich ein Prompt kommt (nichts
  landet in „Username:“), höchstens eine Minute lang.
- Status-Punkte am Tab, im Fensterkopf und im Layout-Block: ruhig gelb = das Gerät wartet auf
  eine Eingabe (Passwort, Username, `[confirm]`, `(yes/no)`, `[startup-config]?`, `--More--`),
  ein Ring um den grünen Punkt = neue Ausgabe in einem Tab, den man gerade nicht sieht.
  Blinkend gelb bleibt „verbindet“, rot „Fehler“. Der Tooltip nennt die Frage.
- Anmeldedaten (wie Identities in Termius): Benutzer mit Passwort und/oder Schlüssel einmal
  speichern (Einstellungen → „Anmeldedaten verwalten…“ oder „Verwalten…“ im Session-Editor)
  und in beliebig vielen SSH-, Telnet- und seriellen Sessions oder als Ordner-Vorgabe wählen.
  Ändert sich das Passwort, ändert man es einmal. Rangfolge pro Feld: eigener Wert der Session,
  ihre Anmeldedaten, dann die Ordner-Vorgaben (je Ordner: eigene Felder, dann seine
  Anmeldedaten). „Ordner-Vorgaben nicht verwenden“ lässt die gewählten Anmeldedaten gelten.
  Gelöschte Anmeldedaten verschwinden aus Sessions und Ordnern; beim Teilen gehen sie nie mit.
  „Für alle Sessions ändern“ setzt sie für einen ganzen Ordner.

- In einen Ordner hineinzoomen: Doppelklick oder Enter auf einen Ordner zeigt nur noch seinen
  Inhalt, oben steht der Pfad (Alle › Werk Nord › Halle 3) mit der Zahl der Sessions. Ein
  Klick auf einen Teil des Pfads oder die Rücktaste geht zurück, Sessions lassen sich auf den
  Pfad ziehen. Der Fokus bleibt über einen Neustart erhalten. Auch im Ordner-Rechtsklick.
- Beim Scrollen bleiben die Köpfe der offenen Ordner oben stehen, gestaffelt nach Ebene: man
  sieht immer, in welchem Ordner man gerade ist.
- Pfeil rechts/links klappen Ordner auf und zu (Enter zoomt jetzt hinein).
- Tags: Sessions bekommen beliebige Tags (prod, halle3, cisco …), im Editor mit Vorschlägen
  aus den schon benutzten. Über dem Baum steht jeder Tag als Chip mit Anzahl, ein Klick filtert
  über alle Ordner, mehrere Chips zeigen nur Sessions mit allen. Im Filterfeld sucht `#pro`
  nur in Tags. „Für alle Sessions ändern“ fügt Tags hinzu oder entfernt sie.
- Ordner-Vorgaben (Rechtsklick auf einen Ordner): Benutzer, Passwort, Schlüsseldatei und
  Sprung-Host für alle SSH- und seriellen Sessions darin, auch in Unterordnern. Eine Session
  nimmt sie nur für Felder, die sie leer lässt; der nächste Ordner gewinnt, Feld für Feld.
  Serielle Sessions nehmen Benutzer und Passwort. Der Session-Editor zeigt geerbte Werte grau
  mit dem Ordner, von dem sie kommen, und hat „Ordner-Vorgaben nicht verwenden“. Anders als
  „Für alle Sessions ändern“ bleibt nichts in den Sessions stehen: Ändert man die Vorgabe,
  gilt sie sofort für alle. Beim Teilen gehen Vorgaben nicht mit.
- Eingabe an alle Fenster (Broadcast, wie in Termius): Alt+X oder Rechtsklick auf ein Fenster
  einer geteilten Ansicht schickt jeden Tastendruck an alle Terminal-Fenster dieser Ansicht.
  Orange Rahmen und „EINGABE AN ALLE“ zeigen es an, Alt+X schaltet es wieder aus. Mehrzeiliges
  Einfügen und KI-Befehle gehen weiter nur an ihr eigenes Fenster.

### Sicherheit

- Aus einer geteilten `.easytty.json` importierte Sessions erben nie Login, Passwort oder
  Startbefehl lokaler Ordner und Anmeldedaten („Ordner-Vorgaben nicht verwenden“ ist gesetzt).
  Sonst hätte eine Datei mit einem Ordner namens wie ein eigener („Halle 3“) und einer Session
  auf den Host des Absenders dessen Ordner-Passwort bekommen. Startbefehle gehen beim Teilen
  nicht mehr mit.
- Ein geerbtes Passwort geht nur noch mit dem Benutzer, zu dem es gehört: Hat die Session (oder
  ein näherer Ordner) einen anderen Benutzer, wird das Passwort eines Ordners oder der
  Anmeldedaten mit eigenem Benutzer nicht verwendet.
- Startbefehl nur noch, wenn wirklich ein Prompt erkannt wurde, auch bei SSH (vorher nach 5 s
  auch ohne), und nie, solange eine Anmeldung oder Aufgabe den Tab bedient.
- Broadcast schickt nur Getipptes: kein Einfügen (etwa ein Passwort aus der Zwischenablage),
  keine automatischen Antworten des Terminals auf Abfragen eines Geräts, nichts aus einem
  getrennten Tab und nichts an Fenster, die hinter einem vergrößerten verborgen sind.
- Telnet: Ein Server, der nicht mehr liest, kann das Tippen nicht mehr blockieren
  (Antworten ohne Sperre, Schreib-Timeout 10 s).

### Behoben

- Im gezoomten Ordner landeten neue Sessions und Ordner („+ Session“, F7, leerer Bereich) und
  auf freie Fläche gezogene Sessions ganz oben statt im gezeigten Ordner. Nach dem Hineinzoomen
  blieb der unsichtbare Ordner markiert (Entf/F2 wirkten auf ihn). Markierte Zeilen rutschen
  beim Blättern nicht mehr unter die stehenden Ordnerköpfe.
- Session-Editor: Host und Benutzer gehen beim Wechsel zwischen SSH, Telnet, RDP mit.
- Telnet-Anmeldung: Kam „Username:“ schon, bevor easyTTY mitlas (im LAN fast immer), wartete
  die automatische Anmeldung vergeblich. Jetzt holt nach kurzer Stille ein Enter den Prompt
  zurück. Enter aus zwei getrennten Schreibvorgängen (CR, dann LF) gab ein doppeltes Enter.
- Startbefehl erkennt Huawei/H3C-Prompts (`<sw1>`, `[sw1]`), meldet, wenn er nicht gesendet
  werden konnte, und hält einen Tab höchstens 25 s fest, damit eine KI-Aufgabe ihn danach
  bekommt. Ein geerbter Sprung-Host, der inzwischen keine SSH-Session mehr ist, wird nicht
  mehr verwendet.
- Sicheres Einfügen: Die Spalte der `^`-Markierung war bei der ersten Zeile oft um die Länge
  des Prompts verschoben (der Prompt stand schon vor dem Einfügen auf dem Schirm).
- MCP `list_sessions` meldet Zugangsdaten jetzt auch, wenn sie von Anmeldedaten oder Ordnern
  kommen. Ordner löschen warnt, wenn der Ordner Vorgaben hat.
- `sessions.json` wird nur dann als Version 2 geschrieben, wenn sie Anmeldedaten oder
  Ordner-Vorgaben enthält. Ein älteres easyTTY lehnt sie dann ab, statt sie beim nächsten
  Speichern stillschweigend zu verlieren; ohne die neuen Funktionen bleibt der Weg zurück offen.
- Hinter den Tag-Chips stand „null“, wenn ein Tag-Filter aktiv war.
- Rechtsklick auf eine serielle Session bietet „Anmelden“ jetzt auch an, wenn der Login vom
  Ordner kommt.

### Geändert

- Die Farbe kommt jetzt nur noch vom Protokoll: SSH blau, Seriell orange, Remotedesktop
  violett, Lokale Shell rosa (kein Grau mehr, kein Grün, das mit dem Online-Punkt
  verwechselbar war). Eine serielle Konsole an einem Switch ist also orange.
- Der Gerätetyp (Switch, Router, Firewall, Konsolenserver, WLAN, Server, eigene) ist ein Icon
  im Baum statt einer Farbe. Einstellungen → „Farben und Gerätetypen“: Farben der Protokolle,
  dazu pro Gerätetyp Icon, Name und Namensanfänge. Alte Einzelfarben werden ignoriert, die
  alten Standardfarben der Protokolle gehen auf die neuen über.

## 0.3.12 (2026-11-29)

### Neu

- Gerätegruppen bestimmen die Farbe: Switch, Router, Firewall, Konsolenserver, Access Point /
  WLAN, Server und eigene Gruppen, jede mit Farbe und Namensanfängen (`sw, is` …). Eine
  Session gehört zur im Editor gewählten Gruppe, sonst zur ersten, deren Namensanfang zum
  Namen oder Host passt (auch ein Wort darin, `core-sw1`), sonst zu ihrem Protokoll (SSH,
  Seriell, Remotedesktop, Lokal – ebenfalls mit eigener Farbe). Einstellungen →
  „Gerätegruppen und Farben“. Das Protokoll-Icon im Baum trägt die Gruppenfarbe, Tabs und
  Fensterköpfe auch.
- Baum: Knopf neben dem Filter zeigt die Sessions nach Gerätegruppe statt nach Ordner,
  Sessions auf eine Gruppe ziehen ordnet sie zu. Zweiter Knopf klappt alle Ordner ein bzw. aus.
  Zugeklappte Ordner zeigen die Zahl ihrer Sessions (mit Unterordnern). Der Filter findet
  auch den Gruppennamen („konsolen“).
- „Für alle Sessions ändern“ setzt die Gerätegruppe statt einer Einzelfarbe.

### Geändert

- Einzelfarben pro Session gibt es nicht mehr. Alte Farben bleiben sichtbar, bis eine Gruppe
  passt oder gesetzt wird; „Alte Einzelfarben entfernen“ in den Einstellungen räumt sie ab.
  PuTTY- und SecureCRT-Import färben nicht mehr selbst, das machen die Gruppen.

### Behoben

- Server-Status: Ein Tab-Wechsel während einer laufenden Abfrage startete eine zweite
  Abfrage-Kette, die Geräte wurden mit der Zeit öfter abgefragt. Daten geschlossener Tabs
  werden verworfen.
- Einfügen angehalten in einem Hintergrund-Tab: Das Fenster öffnet jetzt diesen Tab und nennt
  ihn, „Überspringen“/„Korrigieren & weiter“ melden eine inzwischen getrennte Verbindung.
- Alt+L zweimal schnell öffnete „Logs & Dateien“ doppelt.
- Kürzel-Suche: „Alt +“ findet die Schriftgröße, statt jede Alt-Zeile.
- Einfügen hielt fälschlich an, wenn eine eingefügte `show`-Ausgabe weiter unten „Error:“
  enthielt oder das Gerät eine Zeile nicht zurückschickte (dann zählte die Zeile selbst samt
  Banner als Antwort). Jetzt zählt nur die erste Antwortzeile direkt nach dem Echo bzw. die
  Zeile unter der `^`-Markierung. Die Spalte der Markierung stimmt jetzt auch bei Umlauten.
- MCP `list_tabs` zeigte einen lokalen Tab kurz, während er als SSH neu verbunden wurde.
- „Logs & Dateien“ blieb hängen, wenn ein Log- oder Config-Ordner sehr viele Unterordner
  ohne passende Dateien hatte (z. B. ein ganzes Laufwerk): höchstens 50 000 Einträge pro Ordner.
- Fensterlage wird atomar gespeichert.
- Tab-Liste nennt lokale Shells „Lokal“ statt „Quick Connect“; „Für alle Sessions ändern“
  zählt lokale Sessions mit und speichert bei ihnen kein Passwort mehr. Wird eine Session zur
  lokalen Shell, fällt ihr altes Passwort weg.

## 0.3.11 (2026-11-27)

### Neu

- Einfügen hält bei Fehlern an: Nach jeder Zeile prüft easyTTY die Antwort des Geräts
  (`% Invalid input`, `% Incomplete command`, `Error:`, `syntax error`, `Invalid input:` …,
  Syslog-Meldungen und Warnungen zählen nicht). Bei einer abgelehnten Zeile wird nichts mehr
  gesendet, und ein Fenster zeigt die Zeile zwischen ihren Nachbarn, die Spalte aus der
  `^`-Markierung und die Meldung. „Korrigieren & weiter“ öffnet den Rest ab dieser Zeile zum
  Bearbeiten, „Überspringen“ macht mit der nächsten weiter. Schaltbar im Einfüge-Fenster
  („Bei Fehler anhalten“, Standard an). Ohne Anhalten listet der Einfüge-Bericht alle
  abgelehnten Zeilen.

### Verbessert

- Einfügen wartet auf ein fehlendes Echo nur noch so lange, wie das Gerät wirklich braucht
  (das Achtfache seines langsamsten Echos, mindestens 0,5 s, höchstens 3 s) statt jedes Mal
  3 s. Zeilen, die das Gerät nicht wörtlich zurückschickt, bremsen dadurch kaum noch.

## 0.3.10 (2026-11-24)

### Neu

- Lokale Shell: PowerShell, PowerShell 7 oder cmd auf diesem PC als Tab, über Windows'
  Pseudo-Konsole (Farben, PSReadLine, Größenänderung). Alt+P oder „›_ PowerShell“ oben öffnet
  sofort eine PowerShell (Rechtsklick: andere Shell). Als Session vom Typ „Lokal“ gespeichert
  auch mit eigenem Startordner, mit Session-Log wie bei SSH.
- Lokale Tabs und Sessions sind für KI-Zugriff (MCP) und Aufgaben gesperrt: nicht gelistet,
  nicht lesbar, nichts hineintippbar.

## 0.3.9 (2026-11-24)

### Neu

- Neue Session per Tastatur: Alt+H öffnet „Neue Session“ im markierten Ordner (ohne
  Alt-Kürzel: Strg+Shift+H).

## 0.3.8 (2026-11-24)

### Neu

- „Logs & Dateien“ (Alt+L, 📄 in der Tab-Leiste): alle Session-Logs, gesicherten Configs und
  Schnipsel-Ausgaben in einer Liste, neueste zuerst, mit Suche und Filter. Enter öffnet die
  Datei, Shift+Enter zeigt sie im Explorer; das Log der aktuellen Sitzung ist markiert.
- Nach einem Schnipsel mit „Ausgabe in Datei“ bietet die Meldung neben „Öffnen“ und
  „Im Ordner zeigen“ auch „In der Liste“ an. Die Ausgaben liegen jetzt im Unterordner
  `Ausgaben` des Config-Ordners und lassen sich weiterhin vergleichen.
- Tastenkürzel (Alt+K) lassen sich durchsuchen, nach Beschreibung („log“) oder nach Taste
  („Alt L“, „Strg F“), und sind größer und besser lesbar.
- Neuer Ordner per Tastatur: Alt+N (im SFTP-Browser dort, sonst im Session-Baum), F7 im Baum
  und in beiden SFTP-Listen. „Dieser PC“ im SFTP-Browser kann jetzt auch Ordner anlegen.
- Tab oder Session in die Ansicht ziehen zeigt vorher, wo sie landet: an den linken, rechten,
  oberen oder unteren Rand gezogen öffnet sie daneben bzw. darüber oder darunter.
- Einstellung „Nach dem Anmelden per SSH automatisch Enter senden“ für Geräte, die ihren
  Prompt erst nach einer Taste zeigen.
- Das Fenster startet so, wie es geschlossen wurde: maximiert oder an seiner letzten Stelle.

### Behoben

- Portabel: Nach dem Verschieben oder Kopieren des Ordners legte easyTTY die Logs weiter am
  alten Ort an. Log- und Config-Ordner im Datenordner werden jetzt relativ gespeichert, alte
  Pfade auf den aktuellen Ordner umgebogen.
- Das Fenster konnte unsichtbar starten: außerhalb des Bildschirms, größer als der Bildschirm
  (Titelleiste nicht erreichbar) oder hinter anderen Fenstern. Es wird jetzt immer auf einen
  Bildschirm gelegt und nach vorn geholt.
- Speichern scheiterte noch selten mit „Zugriff verweigert“, wenn die Datei gerade gelesen wurde.

## 0.3.7 (2026-11-23)

### Behoben

- SSH: Nach jeder Neuaushandlung der Schlüssel (etwa alle 1 GB oder zeitgesteuert vom Server)
  wurde die Verbindung 20 s später getrennt und als normales „Verbindung beendet“ gemeldet.
- SSH: Eine fehlerhafte Zeile in `~/.ssh/known_hosts` ließ alle dort bekannten Hosts als
  „unbekannt“ gelten – ein geänderter Hostkey kam dann ohne Warnung als normale Rückfrage.
  Jetzt wird nur die kaputte Zeile übergangen.
- SSH: Ein Abbruch wegen fehlender Keepalive-Antwort wird als Fehler gemeldet statt als normales Ende.
- Seriell: „Neu verbinden“ zeigte auf der wieder laufenden Verbindung „Verbindung beendet“
  und die Neu-verbinden-Leiste.
- SFTP: Dateien aus dem Explorer auf einen Server-Ordner gezogen landeten bei sortierter oder
  gefilterter Liste im falschen Ordner.
- SFTP: Zwei Downloads gleichen Namens in denselben Ordner konnten sich überschreiben.
- SFTP: Eine hochgeladene Datei ersetzt keinen gleichnamigen Ordner auf dem Server mehr.
- SFTP: Server-Dateien aus einem anderen Tab (Fensterteilung) lassen sich nicht mehr auf den
  falschen Server ziehen.
- Speichern scheiterte gelegentlich, wenn gerade ein anderer Zugriff (Virenscanner, Sync-Tool,
  zweites Lesen) die Datei offen hatte. Kurz unlesbare Einstellungen fielen dabei auf die
  Standardwerte zurück (z. B. Logging wieder an).
- Nach dem Rücksprung auf `sessions.json.bak` überschrieb das nächste Speichern die gute
  Sicherung mit der beschädigten Datei.
- Sprung-Hosts: Eine Session, über die andere springen, lässt sich nicht mehr so ändern, dass
  diese nicht mehr speicherbar sind. „Schema jetzt anwenden“ bricht nicht mehr bei der ersten
  nicht speicherbaren Session ab.
- Import: Ordnernamen mit Leerzeichen am Rand wurden bei jedem erneuten Import neu angelegt.
- Einstellungen: „Speichern“ nach einem Import aus dem Einstellungsfenster machte die
  importierten Einstellungen rückgängig.
- Dialoge halten den Tastaturfokus: Tab springt nicht mehr hinaus, Tippen landet nie im
  Terminal dahinter.
- Hervorhebung: Ein Fenstertitel (OSC), der über zwei Datenpakete ging, wurde zerstückelt
  und teils ins Terminal geschrieben.
- KI-Zugriff: Ein Tabulator vor einer Option (`display<Tab>-write …`) galt als harmloser
  show-Befehl und lief ohne Freigabe.
- Firmware-Server: TFTP-Uploads sind pro Serverstart auf 500 Dateien und 1 GB begrenzt, ein
  Upload zeigt keine MD5 einer gleichnamigen Firmware-Datei mehr, versteckte Dateien stehen
  nicht mehr in der Dateiliste.
- Layout-Editor: Fenster mit gelöschten Sessions gelten als frei.

## 0.3.6 (2026-11-20)

### Behoben

- Hervorhebungen trafen bei stückweise ankommender Ausgabe (langsame Geräte, serielle Konsole)
  oft nur einen Teil: Von einer IP blieben die letzten Ziffern ungefärbt, „up“, „connected“ oder
  „notconnect“ wurden mal markiert und mal nicht. Ein angeschnittenes Wort wartet jetzt, bis es
  vollständig ist (bis 40 ms Ruhe, höchstens 250 ms); nur das Echo getippter Tasten erscheint
  sofort. Auch `10.0.0.0/24` und `Gi1/0/1` über einer Paketgrenze werden richtig erkannt.

## 0.3.5 (2026-11-20)

### Neu

- SFTP: Klick auf „Name“, „Größe“ oder „Geändert“ sortiert die Dateiliste, ein zweiter Klick dreht
  die Reihenfolge um. Ordner bleiben oben, die Sortierung wird gemerkt.
- SFTP: Filterfeld über jeder Liste (Strg+F), mehrere Wörter, `*` und `?` als Platzhalter (z. B. `*.log`).
  Esc zeigt wieder alle. Löschen und Übertragen betreffen nur, was sichtbar ist.
- SFTP: Umschalt+Enter im Filterfeld (oder der Knopf darunter) sucht im Server-Ordner und allen
  Unterordnern. Treffer stehen mit ihrem Pfad in der Liste und lassen sich herunterladen, umbenennen,
  löschen oder per Rechtsklick „Im Ordner zeigen“. Esc oder Backspace führt zurück. Höchstens
  1000 Treffer, 20 000 Ordner und 2 Minuten; Links auf Ordner werden nicht betreten.

### Behoben

- Lief easyTTY schon länger, bot es beim Update noch die Version vom Programmstart an und
  scheiterte mit „Version … wird nicht mehr angeboten“. Der Update-Dialog fragt jetzt beim
  Öffnen nach der aktuellen Version und bietet bei einem Fehlschlag gleich die neuere an.

## 0.3.4 (2026-11-18)

### Neu

- Neuer Ordner fragt gleich, welche Sessions hinein sollen, wahlweise kopiert oder verschoben.
- Rechtsklick auf einen Ordner → „Sessions hinzufügen…“. Rechtsklick auf eine oder mehrere
  markierte Sessions → „In Ordner kopieren / verschieben…“ und „Neuer Ordner mit diesen Sessions…“.
- Ziehen nimmt alle markierten Sessions mit, mit gedrückter Strg-Taste werden sie kopiert.
  Kopien behalten ihr gespeichertes Passwort.

## 0.3.3 (2026-11-18)

### Neu

- Gibt es beim Start eine neue Version, meldet easyTTY das jetzt deutlich mit „Ansehen“
  und „Später“. Bisher stand es nur klein in der Statusleiste.

## 0.3.2 (2026-11-17)

### Neu

- Rechtsklick auf einen SSH-Tab → „SSH-Verbindung“: ausgehandelte Verfahren (Schlüsseltausch,
  Verschlüsselung und MAC je Richtung, Hostkey-Verfahren), Hostkey mit Typ, Länge und
  Fingerabdruck, Anmeldeart, benutzte Schlüsseldatei und Sprung-Hosts. Veraltete
  Verfahren sind markiert.
- Ausgabe in Datei: auf Wunsch eine Datei pro Befehl und die Dateien gleich öffnen
  (Einstellungen → Configs und Ausgaben).
- Einfügen-Fenster: Enter sendet, Alt+Enter (oder Shift+Enter) macht eine neue Zeile.

### Behoben

- SFTP: Mehrere markierte Dateien lassen sich wieder zusammen ziehen. Bisher hat der
  Klick zum Ziehen die Auswahl auf eine Datei zurückgesetzt. Aus dem Explorer auf einen
  Server-Ordner gezogene Dateien landen in diesem Ordner.
- Hervorhebungen: Ein Wort wie „up“ wurde manchmal mitten in „group“ oder „update“
  gefärbt, wenn die Ausgabe genau dort in zwei Stücken ankam.

## 0.3.1 (2026-11-13)

### Behoben

- Nach einem Update war das an die Taskleiste angeheftete Symbol weg. Das Update
  benennt `easyTTY.exe` nicht mehr um, sondern schreibt die neue Version in dieselbe
  Datei, sobald die alte beendet ist. Wirkt ab dem Update, das von dieser Version aus
  startet.

## 0.3.0 (2026-11-13)

Erste öffentliche Version auf GitHub.

### Neu

- Updates sind signiert: Die Update-Funktion nimmt nur Releases an, deren Prüfsummen
  mit dem Schlüssel des Projekts signiert sind.
- Vor jedem Update sichert easyTTY Sessions, Einstellungen, Hostkeys und Aufgaben nach
  `backups` im Datenordner (die letzten fünf). Die vorige Exe bleibt als
  `easyTTY.old.exe` für den Weg zurück.

### Geändert

- Oberfläche ohne Vergleiche mit anderen Programmen und ohne Herstellernamen. Nur die
  Import-Knöpfe nennen ihr Quellformat.

## 0.2.19 (2026-11-12)

### Neu

- Hervorhebungen im Terminal: IP-Adressen, MAC-Adressen, Fehler- und OK-Wörter in Farbe.
  Eigene Regeln (Wortliste oder regulärer Ausdruck, sechs Farben) in den Einstellungen,
  mit Vorschau. Färbt nur die Anzeige, Logs bleiben unverändert.

### Behoben

- Portable in OneDrive: Der Zwischenspeicher der Oberfläche liegt jetzt außerhalb von
  OneDrive, die Meldung „Elementname oder -typ nicht zulässig“ für `cache.db` entfällt.

## 0.2.18 (2026-11-12)

### Neu

- Configs vergleichen: zwei gesicherte Running-Configs Zeile für Zeile, Entferntes rot,
  Neues grün. Im Tab-Menü und direkt nach dem Sichern („Vergleichen“ nimmt die vorige
  Sicherung desselben Geräts). Zeitstempel-Zeilen bleiben auf Wunsch außen vor.
- Einstellungen mit Sprungleiste zu den Abschnitten.
- Im Baum zeigt ↪ Sessions mit Sprung-Host oder Port-Weiterleitungen, Details im Tooltip.
- Der Hostkey-Dialog nennt einen Sprung-Host als solchen.
- „Zuletzt verwendet“ im Baum lässt sich einklappen (Klick auf die Überschrift), der Zustand
  bleibt gespeichert.
- Sind die Alt-Kürzel abgeschaltet, liegen dieselben Kürzel auf Strg+Shift+Buchstabe.

### Behoben

- Hinter einem Sprung-Host hing die Verbindung endlos, wenn das Ziel nicht antwortete.
- Einfügen: Ein Prompt wie `sw-more#` wurde für „--More--“ gehalten und mit Leerzeichen
  beantwortet.
- TFTP-Uploads behalten keine ausführbaren Endungen (`.bat`, `.lnk`, `.exe` bekommen `.txt`).
- Import: Sprung-Hosts im Kreis oder über Nicht-SSH-Sessions werden entfernt.
- Einstellungen speichern überschrieb eine eigene Schriftliste mit Ersatzschriften.
- Schnipsel starten nicht mehr mitten in ein laufendes Einfügen. Esc im Schnipsel-Menü gibt
  die Tastatur ans Terminal zurück.

## 0.2.17 (2026-11-11)

### Neu

- Nach „Running-Config sichern“ öffnet die Meldung die Datei oder zeigt sie im Ordner.
- Der Config-Ordner lässt sich in den Einstellungen wählen (Abschnitt „Running-Configs“).
- Einfügen mit „Ausgabe in Datei“: Die Zeilen laufen als Befehle, die Ausgabe landet als
  Textdatei im Config-Ordner.
- Schnipsel mit „Ausgabe in Datei“: Die Befehle laufen nacheinander, easyTTY blättert selbst
  um und speichert Befehle und Ausgaben als Textdatei im Config-Ordner.

### Behoben

- Alt allein zeigt im Terminal keinen Kreuz-Mauszeiger mehr. Rechteckig markieren geht
  weiter mit Alt+Ziehen.

## 0.2.16 (2026-11-11)

### Neu

- Versionsanzeige unten rechts in der Statusleiste (Klick sucht nach Updates) und auf
  dem Startbildschirm.
- Jeder Dialog hat oben rechts ein ✕ zum Schließen (wie Esc oder Abbrechen).
- Einfüge-Dialog aufgeräumt: Weglassen-Optionen als Schalter in einer Zeile, Sendeart als
  zwei Knöpfe, die Pause erscheint nur beim zeilenweisen Senden.
- Helles Design weniger grell: Farben von Catppuccin Latte (graublau statt Reinweiß),
  auch im Terminal.

### Behoben

- Fenster und Taskleiste zeigen das easyTTY-Logo statt eines leeren Symbols. Das Logo
  lag im Programm unter einem Namen, das Fenster sucht es unter der Nummer 3.

## 0.2.15 (2026-11-11)

### Behoben

- Gebaut mit Go 1.27.4: schließt GO-2026-6859, einen Absturz des HTTP-Servers (betrifft
  den KI-Zugang und den Firmware-HTTP-Server). Sonst wie 0.2.14.

## 0.2.14 (2026-11-11)

### Neu

- Updates: easyTTY sucht beim Start nach einer neuen Version, lädt sie auf Wunsch,
  prüft die SHA-256-Summe, ersetzt die Exe und startet neu. Abschaltbar in den
  Einstellungen, dort auch „Jetzt nach Updates suchen“.
- Befehls-Schnipsel: häufige Befehle per Klick oder Alt+J in den aktiven Tab,
  verwalten im selben Menü.
- Schriftart als Auswahlliste der installierten Monospace-Schriften, mit Vorschau.
- SFTP-Upload fragt bei vorhandenen Namen: Überschreiben, Umbenennen oder Überspringen.
- RDP: Zwischenablage pro Session abschaltbar.
- SSH: Sprung-Host (wie `ssh -J`): eine gespeicherte SSH-Session, über die die Verbindung
  läuft, bis zu drei hintereinander. Gilt auch für Aufgaben.
- SSH: lokale Port-Weiterleitungen (wie `ssh -L`) auf `127.0.0.1`, solange die Session
  verbunden ist.
- Running-Config sichern: Rechtsklick auf den Tab liest sie über die offene Verbindung,
  auch über eine reine Konsole. Oder der Firmware-Server nimmt sie per TFTP an
  (`copy running-config tftp:`). Beides landet im wählbaren Config-Ordner, nichts wird
  überschrieben.
- Einfügen: Zeilen mit `!` und mit `#` lassen sich getrennt weglassen.
- Kleine Leisten und Meldungen schließen mit ✕ oben rechts. Beim Einfügen bringt
  „⤓ Nach unten“ zur aktuellen Zeile.

### Geändert

- Alle App-Kürzel sind Alt+Taste: Kopieren Alt+C, Einfügen Alt+V, Schrift Alt+Plus/Minus.
  Strg+V geht wie in PuTTY ans Gerät, die alten Strg+Shift-Kürzel sind weg. Nur Strg+Tab
  bleibt, weil Alt+Tab zu Windows gehört.

### Behoben

- Einfügen mehrerer Zeilen: Nach einem `show`-Befehl mit „--More--“ verschluckte der
  Switch den ersten Buchstaben der nächsten Zeile („how version“). easyTTY wartet jetzt
  auf den Prompt und blättert selbst weiter.
- TFTP: Blöcke höchstens 8192 Byte und ein Limit pro Gerät, damit der Server im LAN
  nicht als Verstärker taugt und das Protokoll nicht überläuft.
- `settings.json` wird nur noch von einer Stelle gleichzeitig geändert.
- RDP: mögliche Hänger beim Schließen des Fensters und während eines
  Anmeldedialogs behoben, OLE wird für Zwischenablage und Laufwerke richtig gestartet.
- RDP: Ein Tab, der während der Anmeldung geschlossen wurde, ließ eine unsichtbare
  Verbindung offen.
- Fenster-Layout: Der Wechsel auf ein kleineres Raster und zurück verliert keine
  Sessions mehr.
- Die Sicherungskopie (`.bak`) von Sessions und Einstellungen wird in einem Schritt
  ersetzt und nie mit einer leeren Datei überschrieben.
- SFTP-Upload auf Server ohne `posix-rename`: Scheitert das Ersetzen, bleibt die
  bisherige Datei erhalten statt gelöscht zu werden.
- Einfügen entfernt Steuerzeichen aus der Zwischenablage (Esc, Strg+C, Strg+D).
- SecureCRT-Import übernimmt keine Schlüsseldateien von Netzwerkpfaden (`\\server\…`).
- KI-Freigabedialog und Tab-Liste zeigen Tab-Titel ohne versteckte Zeichen.
- Der SFTP-Zugang des Firmware-Servers listet keine versteckten Ordner mehr auf.

## 0.2.13 (2026-11-06)

### Neu

- Fenster-Layouts per Drag & Drop einrichten, offene Fenster an der Titelzeile tauschen.
- Das App-Logo steht in der Kopfzeile und auf dem Startbildschirm.
- Im Baum per Tastatur: Shift+Enter bringt Sessions ins offene Layout, Strg+Enter startet einen neuen Block, die Leertaste markiert.

### Behoben

- „Für alle Sessions ändern“ überschreibt die Konsolenserver-Line nicht mehr: aus `ops:6` wird mit neuem Benutzer `admin:6`.

## 0.2.12 (2026-11-05)

Vorbereitung auf die Veröffentlichung.

### Neu

- Tableiste mit Layout-Blöcken: mehrere Layouts parallel, wechseln per Klick, Alt+1…9
  oder Strg+Tab. Normal geöffnete Sessions gehen nicht mehr ins Layout.
- „Break senden“ im Tab-Menü von Serial-Sessions.
- Sessions lassen sich auch auf RDP-Tabs ziehen und landen so im selben Layout.
- Abstürze landen in `crash.log` im Datenordner.
- Alt+F und Alt+Pfeile in RDP-Tabs.
- Dokumentation: Installation, Schnittstellen, Architektur, Sicherheit.

### Geändert

- Tooltip im Baum zeigt den Session-Namen.
- RDP-Zwischenablage geht nur noch an die aktive Session.
- Das Fenster fragt beim Beenden auch bei offenen RDP-Tabs nach.
- Importierte Einstellungen ändern keine Sicherheits-, Log- und KI-Schalter mehr.
- RDP-Felder für Bildschirmgröße und Monitore entfernt, RDP folgt dem Tab.

### Behoben

- Einmal-Codes konnten als Passwort gespeichert werden.
- `known_hosts` konnte bei einem Lesefehler geleert werden.
- Abgebrochene SFTP-Uploads beschädigten die Zieldatei.
- Downloads: Namen, die sich nur in Groß-/Kleinschreibung unterscheiden, überschrieben
  sich, eine vorhandene `.part`-Datei ging verloren, ein unlesbarer Ordner brach alles ab.
- Eine importierte RDP-Session konnte lokale Laufwerke freigeben.
- KI-Clients konnten gespeicherte Ausgaben ohne „Tabs lesen“ abrufen.
- Keepalive erkannte hängende Verbindungen nicht.
- Fehler eines gewählten SSH-Schlüssels wurden verschluckt.
- Aufgaben: fehlerhaftes Speichern, verpasste Einmal-Termine, abgeschnittene Ausgaben.
- Viele kleinere Fehler in Oberfläche und Fokus.

### Sicherheit

- DLLs werden nur noch aus System32 geladen.
- Content-Security-Policy für die Oberfläche.
- Systemprogramme werden mit vollem Pfad gestartet.

## 0.2.x

Frühere Versionen wurden nicht öffentlich veröffentlicht.

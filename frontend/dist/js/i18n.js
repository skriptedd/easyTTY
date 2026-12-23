// Bilingual UI support (German / English) with automatic system detection.
// German is the source language in code; when English is active, tr() maps
// exact UI phrases and dynamic templates cleanly without touching user data
// (session names, hostnames, terminal output).

let lang = "de";

export function resolveLang(pref) {
  if (pref === "en" || pref === "de") return pref;
  const nav = (typeof navigator !== "undefined" && navigator.language || "en").toLowerCase();
  return nav.startsWith("de") ? "de" : "en";
}

export function setLang(pref) {
  lang = resolveLang(pref);
  if (typeof document !== "undefined") document.documentElement.lang = lang;
  return lang;
}

export const getLang = () => lang;
export const isEn = () => lang === "en";
export const locale = () => (lang === "en" ? "en-US" : "de-DE");

// Exact German -> English UI dictionary (organized by screen/tool).
const DICT = {
  // Topbar, sidebar, welcome, statusbar
  "Seitenleiste ein/aus (Alt+S)": "Toggle sidebar (Alt+S)",
  "Quick Connect: user@host:port oder Anmeldedaten@host   (Alt+T)": "Quick Connect: user@host:port or identity@host   (Alt+T)",
  "PowerShell auf diesem PC (Alt+Shift+T), Rechtsklick: andere Shell": "PowerShell on this PC (Alt+Shift+T), right-click: other shell",
  "Werkzeuge": "Tools",
  "Aufgaben & Zeitpläne: Befehle auf Geräten ausführen (Alt+A)": "Tasks & Schedules: run commands on devices (Alt+A)",
  "Subnetz-Rechner: Netz, Broadcast, Hosts, Maske, Wildcard, Aufteilen (Alt+Shift+M)": "Subnet Calculator: network, broadcast, hosts, mask, wildcard, split (Alt+Shift+M)",
  "Ping & Scan: Netz- & Port-Scan oder Dauerping (Alt+P)": "Ping & Scan: Net & Port Scan or Continuous Ping (Alt+P)",
  "Mitschnitt auswerten: pcap öffnen, Port-Check, Pakete filtern (Alt+Shift+C)": "Packet Capture: open pcap, port check, filter packets (Alt+Shift+C)",
  "Firmware-Server: Images per TFTP/HTTP/SCP an Switche geben (Alt+Shift+F)": "Firmware Server: serve images to switches via TFTP/HTTP/SCP (Alt+Shift+F)",
  "Einstellungen": "Settings",
  "Neue Session (Alt+N)": "New Session (Alt+N)",
  "Neuer Ordner (Alt+Shift+N)": "New Folder (Alt+Shift+N)",
  "+ Session": "+ Session",
  "+ Ordner": "+ Folder",
  "Sessions filtern…": "Filter sessions…",
  "Alle Ordner einklappen": "Collapse all folders",
  "SSH · Serial · SFTP – schnell und aufgeräumt.": "SSH · Serial · SFTP – fast and uncluttered.",
  "Neue Verbindung": "New Connection",
  "Tab schließen": "Close Tab",
  "SFTP-Browser": "SFTP Browser",
  "Im Terminal suchen": "Find in Terminal",
  "Tab / Fenster wechseln": "Switch Tab / Pane",
  "Tab direkt": "Jump to Tab",
  "Fenster groß (Layout)": "Maximize Pane (Layout)",
  "Seitenleiste": "Sidebar",
  "In den Session-Baum (Esc zurück)": "Focus Session Tree (Esc back)",
  "Befehls-Schnipsel": "Command Snippets",
  "PowerShell auf diesem PC": "PowerShell on this PC",
  "Alle Kürzel jederzeit:": "All shortcuts anytime:",
  "oder ⌨ unten rechts · SFTP: Rechtsklick auf eine Session · Sessions in den Arbeitsbereich ziehen öffnet sie": "or ⌨ bottom right · SFTP: right-click a session · Drag sessions into the workspace to open",
  "Bereit": "Ready",
  "Alle Tastenkürzel (Alt+K)": "All keyboard shortcuts (Alt+K)",
  "⌨ Kürzel": "⌨ Shortcuts",
  "Zuletzt verbunden": "Recently connected",
  "Keine Treffer.": "No matches.",
  "Noch keine Sessions – „+ Session“ oben links legt eine an.": "No sessions yet – click “+ Session” top left to create one.",

  // Generic buttons & dialogs
  "OK": "OK",
  "Abbrechen": "Cancel",
  "Schließen": "Close",
  "Schließen (Esc)": "Close (Esc)",
  "Speichern": "Save",
  "Löschen": "Delete",
  "Entfernen": "Remove",
  "Bearbeiten…": "Edit…",
  "Duplizieren": "Duplicate",
  "Umbenennen…": "Rename…",
  "Öffnen": "Open",
  "Kopieren": "Copy",
  "Kopieren ▾": "Copy ▾",
  "Kopiert": "Copied",
  "Starten": "Start",
  "Stoppen": "Stop",
  "Suchen": "Search",
  "Zurücksetzen": "Reset",
  "Aktualisieren": "Refresh",
  "Neu": "New",
  "Weiter": "Continue",
  "Ja": "Yes",
  "Nein": "No",
  "Anzeigen": "Show",
  "Meldung schließen": "Dismiss notification",
  "Unbekannter Fehler": "Unknown error",
  "Los geht's": "Get started",
  "Datenordner": "Data folder",

  // Context menus (sessions, folders, tabs)
  "Verbinden": "Connect",
  "In eigenem Remotedesktop-Fenster öffnen": "Open in separate Remote Desktop window",
  "Mit SFTP-Browser verbinden": "Connect with SFTP browser",
  "Befehle ausführen / planen…": "Run / schedule commands…",
  "Dauerping starten": "Start Continuous Ping",
  "In Ordner kopieren / verschieben…": "Copy / move to folder…",
  "In Oberste Ebene verschieben": "Move to top level",
  "Exportieren zum Teilen…": "Export to share…",
  "Hineinzoomen": "Zoom in",
  "Fenster-Layout öffnen": "Open pane layout",
  "Fenster-Layout bearbeiten…": "Edit pane layout…",
  "Fenster-Layout einrichten…": "Set up pane layout…",
  "Neue Session hier…": "New session here…",
  "Sessions hinzufügen…": "Add sessions…",
  "Neuer Unterordner…": "New subfolder…",
  "Alle verbinden": "Connect all",
  "Ordner anpingen": "Ping folder",
  "Ordner-Vorgaben…": "Folder defaults…",
  "Ordner-Vorgaben… ✓": "Folder defaults… ✓",
  "Für alle Sessions ändern…": "Bulk edit sessions…",
  "Ordner exportieren zum Teilen…": "Export folder to share…",
  "Ordner löschen": "Delete folder",
  "Session löschen": "Delete session",
  "Neu verbinden": "Reconnect",
  "Verbindung trennen": "Disconnect",
  "Running-Config sichern": "Save running-config",
  "Ausgabe in Datei": "Output to file",
  "Log öffnen": "Open log",
  "Terminal leeren": "Clear terminal",
  "Andere Tabs schließen": "Close other tabs",
  "Alle Tabs schließen": "Close all tabs",
  "Nach rechts teilen": "Split right",
  "Nach unten teilen": "Split down",
  "Aus Ansicht lösen": "Detach from split",
  "In diese Ansicht holen": "Add to this split",

  // Settings dialog
  "Willkommen bei easyTTY": "Welcome to easyTTY",
  "Allgemein": "General",
  "Terminal & Einfügen": "Terminal & Paste",
  "Sessions & Import": "Sessions & Import",
  "Logs & Dateien": "Logs & Files",
  "Farben & Regeln": "Colors & Rules",
  "KI & Updates": "AI & Updates",
  "Sprache": "Language",
  "Automatisch (System)": "Automatic (System)",
  "Schriftart": "Font family",
  "Schriftgröße": "Font size",
  "Design": "Theme",
  "Dunkel": "Dark",
  "Hell": "Light",
  "Scrollback (Zeilen)": "Scrollback (lines)",
  "Markieren kopiert automatisch": "Copy automatically on selection",
  "Rechtsklick fügt ein": "Right-click pastes",
  "Blinkender Cursor": "Blinking cursor",
  "Beim Beenden mit offenen Verbindungen nachfragen": "Confirm before closing with open connections",
  "Kürzel mit Alt (Alt+W, Alt+B …). Aus: Alt geht ans Terminal, z. B. für Wortsprünge in bash, die Kürzel liegen dann auf Strg+Shift+Buchstabe": "Use Alt shortcuts (Alt+W, Alt+B …). Off: Alt passes to terminal (e.g. bash word jumps); shortcuts move to Ctrl+Shift+key",
  "Einfügen (z. B. Running-Config)": "Pasting (e.g. running-config)",
  "Vor dem Einfügen mehrerer Zeilen den Text zum Prüfen und Bearbeiten zeigen": "Preview and edit multi-line text before pasting",
  "Zusätzliche Pause pro Zeile (ms) – nur nötig bei sehr langsamen Geräten": "Extra delay per line (ms) – only needed for very slow devices",
  "Nach dem Verbinden": "After connecting",
  "Nach dem Öffnen eines COM-Ports automatisch Enter senden (Prompt erscheint sofort)": "Send Enter automatically after opening a COM port (shows prompt immediately)",
  "Nach dem Anmelden per SSH automatisch Enter senden (für Geräte, die ihren Prompt erst nach einer Taste zeigen)": "Send Enter automatically after SSH login (for devices that only show a prompt after a keypress)",
  "Session-Namen": "Session names",
  "Schnellwahl": "Presets",
  "Groß-/Kleinschreibung": "Letter case",
  "Leerzeichen": "Spaces",
  "Wie eingegeben": "As entered",
  "alles klein (test switch)": "all lowercase (test switch)",
  "Erster Buchstabe groß (Test switch)": "Capitalize first letter (Test switch)",
  "Jedes Wort groß (Test Switch)": "Title Case (Test Switch)",
  "ALLES GROSS (TEST SWITCH)": "ALL UPPERCASE (TEST SWITCH)",
  "Leerzeichen behalten": "Keep spaces",
  "Leerzeichen → _": "Spaces → _",
  "Leerzeichen → -": "Spaces → -",
  "Gilt automatisch bei jedem Speichern einer Session (auch Quick Connect, Duplizieren, Import).": "Applied automatically whenever a session is saved (including Quick Connect, Duplicate, Import).",
  "Schema jetzt auf alle bestehenden Sessions anwenden": "Apply scheme to all existing sessions now",
  "Alle Namen passen schon zum Schema.": "All names already match the scheme.",
  "Anmeldedaten": "Credentials / Identities",
  "Anmeldedaten verwalten…": "Manage identities…",
  "Benutzer mit Passwort und/oder Schlüssel einmal speichern und in vielen Sessions oder als Ordner-Vorgabe wählen. Ändert sich das Passwort, nur hier ändern.": "Save username with password and/or key once and reuse across sessions or folder defaults. When a password changes, update it only here.",
  "Teilen": "Share",
  "Alles exportieren…": "Export all…",
  "Nur Einstellungen…": "Settings only…",
  "Importieren…": "Import…",
  "Export ohne Benutzer, Passwörter und persönliche Pfade. Einzelne Ordner und Sessions: Rechtsklick im Baum.": "Exports exclude users, passwords, and personal paths. Single folders/sessions: right-click in tree.",
  "Aus anderen Programmen übernehmen": "Import from other apps",
  "PuTTY importieren": "Import PuTTY",
  "SecureCRT importieren…": "Import SecureCRT…",
  "Ordner, Hosts, Ports und Benutzer kommen mit, Passwörter nicht. Doppelte werden übersprungen.": "Imports folders, hosts, ports, and users (no passwords). Duplicates are skipped.",
  "Session-Logging": "Session logging",
  "Alle Sitzungen automatisch protokollieren": "Log all sessions automatically",
  "Log-Ordner (pro Tag ein Unterordner, pro Sitzung eine Datei)": "Log folder (one subfolder per day, one file per session)",
  "Klartext mit Zeitstempel pro Zeile (Farbcodes entfernt) – empfohlen": "Plain text with timestamp per line (color codes stripped) – recommended",
  "Configs und Ausgaben": "Configs & Output",
  "Hier landen gesicherte Running-Configs (Rechtsklick auf einen Tab → „Running-Config sichern“, TFTP-Upload im Firmware-Server) und die Ausgaben von „Ausgabe in Datei“.": "Stores saved running-configs (right-click tab → “Save running-config”, TFTP uploads in Firmware Server) and “Output to file” results.",
  "Ausgabe in Datei: eine Datei pro Befehl statt einer für alle": "Output to file: one file per command instead of one combined file",
  "Gespeicherte Dateien gleich öffnen (mehr als 8 Dateien: den Ordner)": "Open saved files automatically (more than 8 files: opens folder)",
  "Farben und Gerätetypen": "Colors & Device Types",
  "Hervorhebungen": "Highlights",
  "KI-Zugriff (MCP)": "AI Access (MCP)",
  "Updates": "Updates",
  "Beim Start nach einer neuen Version suchen (fragt nur die Release-Seite, sendet keine Daten)": "Check for updates on startup (queries release page only, sends no telemetry)",
  "Jetzt nach Updates suchen": "Check for updates now",
  "Einführung / Tutorial öffnen": "Open onboarding / tutorial",
  "Ordner wählen": "Choose folder",
  "Im Explorer öffnen": "Open in Explorer",

  // Ping & Scan / Continuous Ping
  "Ping & Scan: Netz- & Port-Scan oder Dauerping": "Ping & Scan: Net & Port Scan or Continuous Ping",
  "Ping & Scan": "Ping & Scan",
  "Netz- & Port-Scan": "Net & Port Scan",
  "Dauerping": "Continuous Ping",
  "Adressen": "Addresses",
  "Wartezeit pro Ping und Port": "Timeout per ping & port",
  "Ports prüfen (TCP, höchstens 8)": "Check TCP ports (max 8)",
  "z. B. 22, 23, 443 (leer: nur Ping)": "e.g. 22, 23, 443 (empty: ping only)",
  "Optionen": "Options",
  "Wiederholen alle": "Repeat every",
  "Namen per DNS auflösen": "Resolve DNS names",
  "Ziel-IPs / Hostnamen für Dauerping": "Target IPs / hostnames for Continuous Ping",
  "IP oder Hostname eingeben (z. B. 10.0.0.1, 8.8.8.8) – Enter zum Hinzufügen": "Enter IP or hostname (e.g. 10.0.0.1, 8.8.8.8) – press Enter to add",
  "+ Hinzufügen": "+ Add",
  "Alle entfernen": "Clear all",
  "Intervall": "Interval",
  "Wartezeit": "Timeout",
  "DNS-Namen": "DNS names",
  "Noch keine IPs in der Liste – oben eingeben oder im Netz- & Port-Scan per Rechtsklick hinzufügen.": "No IPs in list yet – enter above or right-click a host in Net & Port Scan to add.",
  "Noch keine IPs in der Liste – oben eingeben oder im Ping-Scan per Rechtsklick hinzufügen.": "No IPs in list yet – enter above or right-click a host in Net & Port Scan to add.",
  "Erst laufenden Ping stoppen": "Stop running ping first",
  "Netze, Bereiche und Ports scannen": "Scan networks, ranges, and TCP ports",
  "Bestimmte IPs dauerhaft anpingen (wie ping -t)": "Continuously ping specific IPs (like ping -t)",
  "Bestimmte IPs oder Hostnamen oben hinzufügen und starten. Strg+Enter startet.": "Add specific IPs or hostnames above and start. Ctrl+Enter starts.",
  "Adressen eintragen: einzelne IPs, Bereiche (10.0.0.1-50), Netze (10.0.0.0/24), 10.0.0.* oder Namen. Höchstens 4096 auf einmal. Strg+Enter startet.": "Enter addresses: single IPs, ranges (10.0.0.1-50), subnets (10.0.0.0/24), 10.0.0.*, or names. Max 4,096 at once. Ctrl+Enter starts.",
  "Dauerping läuft wie ping -t im Hintergrund weiter, auch wenn du das Fenster schließt. Balken: grün = Antwortzeit, rot = Paketverlust. Doppelklick verbindet, Rechtsklick für mehr.": "Continuous Ping keeps running in the background even when closed. Bars: green = latency, red = packet loss. Double-click connects, right-click for more.",
  "Doppelklick verbindet (gespeicherte Session, sonst SSH), Rechtsklick für mehr (auch Dauerping). Ports: grün offen, durchgestrichen zu, blass keine Antwort.": "Double-click connects (saved session or SSH), right-click for more (incl. Continuous Ping). Ports: green open, strikethrough closed, faded no reply.",
  "Noch kein Dauerping gestartet.": "No continuous ping started yet.",
  "Noch nichts gepingt.": "Nothing pinged yet.",
  "Log kopieren": "Copy log",
  "antwortet wieder": "is reachable again",
  "antwortet nicht mehr": "stopped responding",
  "● läuft": "● running",
  "eine Runde": "one round",
  "Alle als Tabelle (für Excel)": "All as table (for Excel)",
  "mit Status & Statistik": "with status & stats",
  "Als Session anlegen…": "Save as session…",
  "Zur Dauerping-Liste hinzufügen": "Add to Continuous Ping list",
  "Adresse kopieren": "Copy address",
  "Namen kopieren": "Copy name",
  "Mindestens eine IP oder einen Hostnamen hinzufügen.": "Add at least one IP or hostname.",
  "Zeitüberschreitung": "Timed out",
  "Zeitüberschreitung / Verlust": "Timed out / packet loss",
  "Name unbekannt": "Unknown host",
  "ohne Antwort": "no reply",
  "Doppelklick": "Double-click",
  "Status unverändert seit": "Status unchanged since",
  "Minimum / Durchschnitt / Maximum": "Minimum / Average / Maximum",

  // Subnet calculator
  "Subnetz-Rechner": "Subnet Calculator",
  "In Ping & Scan öffnen": "Open in Ping & Scan",
  "Aufteilen": "Split",
  "Präfix": "Prefix",
  "Netzmaske": "Netmask",
  "Maske": "Mask",
  "Wildcard": "Wildcard",
  "für ACLs und OSPF": "for ACLs and OSPF",
  "Anzahl": "Count",
  "nutzbar": "usable",
  "Adressen": "Addresses",
  "Schrittweite": "Step size",
  "Netze beginnen bei": "Networks start at",
  "Binär": "Binary",
  "Netz": "Network",
  "Erste Host-IP": "First host IP",
  "Letzte Host-IP": "Last host IP",
  "Broadcast": "Broadcast",
  "Nutzbare Hosts": "Usable hosts",
  "Adresse mit Präfix (10.1.2.77/26) oder nur ein Präfix (/27), eine Maske oder eine Wildcard. Oder hier eine Zeile anklicken:": "Enter an address with prefix (10.1.2.77/26), or just a prefix (/27), netmask, or wildcard. Or click a row below:",
  "Als Netzmaske gelesen.": "Parsed as netmask.",
  "Als Cisco-Wildcard gelesen.": "Parsed as Cisco wildcard.",
  "Im Ping-Tool öffnen (Netz, einzelne IP oder Dauerping wählen)": "Open in Ping & Scan (choose subnet, single IP, or Continuous Ping)",
  "Dieses Netz in Ping & Scan öffnen (vor Start anpassbar)": "Open this subnet in Ping & Scan (editable before starting)",
  "Adresse eingeben, z. B. 10.1.2.77/26": "Enter address, e.g. 10.1.2.77/26",

  // Packet Capture (Mitschnitt)
  "Mitschnitt": "Packet Capture",
  "Datei öffnen…": "Open file…",
  "Mitschnitt öffnen…": "Open capture file…",
  "Lese…": "Reading…",
  "Port-Check": "Port Check",
  "Pakete": "Packets",
  "Vorlage…": "Preset…",
  "Weitere laden": "Load more",
  "Fertige Filter für die Fehlersuche": "Ready-made troubleshooting filters",
  "Filter: problem · dhcp · 10.0.0.5 · 10.0.0.0/24 · port 22 · vlan 10 · !rauschen · Text": "Filter: problem · dhcp · 10.0.0.5 · 10.0.0.0/24 · port 22 · vlan 10 · !rauschen · text",
  "Was du hier auswerten kannst": "What you can analyze here",
  "Switch-Port & Nachbarn": "Switch Port & Neighbors",
  "LLDP/CDP-Nachbarn, VLANs, DHCP-Server, Spanning Tree (Root/Topologie) und HSRP/VRRP-Gateways auf einen Blick.": "LLDP/CDP neighbors, VLANs, DHCP servers, Spanning Tree (root/topology), and HSRP/VRRP gateways at a glance.",
  "Automatische Fehlersuche": "Automatic Diagnostics",
  "Erkennt doppelte IPs, ARP-/Broadcast-Stürme, Schleifen, Port-Scans, DHCP-Fehler, TCP-Resets und Wiederholungen.": "Detects duplicate IPs, ARP/broadcast storms, loops, port scans, DHCP errors, TCP resets, and retransmissions.",
  "Paketfilter & Hex-Ansicht": "Packet Filter & Hex View",
  "Schnellfilter nach Protokoll, IP, Subnetz, Port, VLAN oder Problemen – inkl. Einzelpaket-Inspektion und Hex-Dump.": "Fast filters by protocol, IP, subnet, port, VLAN, or issues – including single-packet decode and hex dump.",
  "TLS-Entschlüsselung": "TLS Decryption",
  "Entschlüsselt HTTPS/TLS-Verkehr (TLS 1.2 & 1.3) per SSLKEYLOGFILE oder RSA-Key und zeigt HTTP-Anfragen im Klartext.": "Decrypts HTTPS/TLS traffic (TLS 1.2 & 1.3) using SSLKEYLOGFILE or RSA key and displays HTTP requests in plain text.",
  "Unterstützte Formate: .pcap, .pcapng und .snoop (auch .gz-komprimiert). Die Datei wird ausschließlich lesend geöffnet – kein Treiber oder WinPcap/Npcap nötig.": "Supported formats: .pcap, .pcapng, and .snoop (also .gz compressed). Read-only analysis – no capture driver or Npcap required.",

  // Firmware server
  "Firmware-Server": "Firmware Server",
  "alle Netzwerkkarten": "all network interfaces",
  "Windows-Firewall wird geprüft …": "Checking Windows Firewall…",
  "Firewall nicht prüfbar.": "Could not check firewall.",
  "Ordner mit Images": "Firmware image folder",
  "Netzwerkkarte": "Network interface",
  "Configs annehmen (TFTP-Upload)": "Accept configs (TFTP upload)",
  "Dateien": "Files",
  "Befehle für den Switch": "Commands for the switch",
  "Protokoll": "Log",

  // Tasks & automation
  "Aufgaben & Zeitpläne": "Tasks & Schedules",
  "Neue Aufgabe": "New Task",
  "Jetzt ausführen": "Run now",
  "Verlauf": "History",

  // SFTP
  "Lokal": "Local",
  "Entfernt": "Remote",
  "Hochladen": "Upload",
  "Herunterladen": "Download",
  "Neuer Ordner": "New Folder",
  "Im Ordner suchen…": "Search in folder…",
  "Filtern…": "Filter…",

  // Shortcuts help
  "Tastenkürzel": "Keyboard Shortcuts",
};

// Dynamic German -> English regex patterns for interpolated UI & backend strings.
const PATTERNS = [
  [/^Alle \((\d+)\)$/, "All ($1)"],
  [/^Erreichbar \((\d+)\)$/, "Reachable ($1)"],
  [/^Ohne Antwort \((\d+)\)$/, "No reply ($1)"],
  [/^(\d+) offen \((\d+)\)$/, "Port $1 open ($2)"],
  [/^ergibt ([\d.,]+) Adressen?$/, "resolves to $1 address(es)"],
  [/^Runde (\d+), alle (\d+) s$/, "Round $1, every $2 s"],
  [/^(\d+) erreichbar · (\d+) ohne Antwort(?: · (\d+) offen)?$/, (_, u, d, o) => `${u} reachable · ${d} no reply${o ? ` · ${o} pending` : ""}`],
  [/^Gestoppt(?: nach (\d+) Runden)?: (.+)$/, (_, r, rest) => `Stopped${r ? ` after ${r} rounds` : ""}: ${tr(rest)}`],
  [/^Fertig(?: nach (\d+) Runden)?: (.+)$/, (_, r, rest) => `Finished${r ? ` after ${r} rounds` : ""}: ${tr(rest)}`],
  [/^Ereignisse \((\d+)\)$/, "Events ($1)"],
  [/^(\d+) % Verlust$/, "$1% loss"],
  [/^seit (\d{2}:\d{2}:\d{2})$/, "since $1"],
  [/^Min (.+) · Ø (.+) · Max (.+) ms$/, "Min $1 · Avg $2 · Max $3 ms"],
  [/^Eigenes Netz (.+)$/, "Local net $1"],
  [/^Netz (.+)$/, "Subnet $1"],
  [/^Nur (.+)$/, "Only $1"],
  [/^Erste IP (.+)$/, "First IP $1"],
  [/^Dauerping auf (.+) starten$/, "Start Continuous Ping on $1"],
  [/^Session „(.+)“ verbinden$/, "Connect session “$1”"],
  [/^SSH zu (.+) \(Quick Connect\)$/, "SSH to $1 (Quick Connect)"],
  [/^Port (\d+): offen$/, "Port $1: open"],
  [/^Port (\d+): zu$/, "Port $1: closed"],
  [/^Port (\d+): keine Antwort$/, "Port $1: no reply"],
  [/^Port (\d+) dazu oder weg$/, "Toggle port $1"],
  [/^(.+) zur Dauerping-Liste hinzugefügt\.$/, "Added $1 to Continuous Ping list."],
  [/^(.+) ist schon in der Dauerping-Liste\.$/, "$1 is already in the Continuous Ping list."],
  [/^(\d+) Ereignisse kopiert\.$/, "Copied $1 events."],
  [/^(\d+) Adressen kopiert\.$/, "Copied $1 addresses."],
  [/^(\d+) Adressen mit Namen kopiert\.$/, "Copied $1 addresses with names."],
  [/^(\d+) Zeilen kopiert\.$/, "Copied $1 rows."],
  [/^(.+) antwortet wieder\.$/, "$1 is reachable again."],
  [/^(.+) antwortet nicht mehr\.$/, "$1 stopped responding."],
  [/^Ping & Scan: (\d+) wieder erreichbar, (\d+) ohne Antwort\.$/, "Ping & Scan: $1 reachable again, $2 no reply."],
  [/^Dauerping – (.+)$/, "Continuous Ping – $1"],
  [/^Netz- & Port-Scan – (.+)$/, "Net & Port Scan – $1"],
  [/^Ping-Scan – (.+)$/, "Ping & Scan – $1"],
  [/^(\d+) Session\(s\) umbenannt\.$/, "Renamed $1 session(s)."],
  [/^Beispiel: „test switch“ → „(.+)“ · „core sw rz nord“ → „(.+)“$/, "Example: “test switch” → “$1” · “core sw rz nord” → “$2”"],
  [/^Schreibweise (.+) übernehmen$/, "Apply style $1"],
  [/^In „(.+)“ gibt es keine Session mit Adresse\.$/, "No session with a host address in “$1”."],
  [/^Session „(.+)“ löschen\? Ein gespeichertes Passwort wird mit gelöscht\.$/, "Delete session “$1”? Any saved password will be deleted as well."],
  [/^Befehle auf (.+)$/, "Commands on $1"],
  [/^Wiederholen: alle (\d+) bis (\d+) Sekunden$/, "Repeat: every $1 to $2 seconds"],
  [/^Wartezeit pro Ping: (\d+) bis (\d+) ms$/, "Timeout per ping: $1 to $2 ms"],
  [/^Letzte (\d+) Pings \(grün = Antwort, rot = Verlust\)$/, "Last $1 pings (green = reply, red = loss)"],
  [/^(\d+) von (\d+) beantwortet \((\d+) verloren\)$/, "$1 of $2 replied ($3 lost)"],
  [/^(\d+) von (\d+) beantwortet$/, "$1 of $2 replied"],
  [/^(.+) entfernen$/, "Remove $1"],
  [/^Einstellungen speichern: (.+)$/, "Save settings: $1"],
];

/** Translates known German UI strings to English when English is active. */
export function tr(text) {
  if (lang !== "en" || typeof text !== "string" || !text) return text;
  const hit = DICT[text];
  if (hit !== undefined) return hit;
  const trimmed = text.trim();
  if (trimmed !== text && DICT[trimmed] !== undefined) {
    return text.replace(trimmed, DICT[trimmed]);
  }
  for (const [re, rep] of PATTERNS) {
    if (re.test(text)) return text.replace(re, rep);
  }
  return text;
}

// Original German strings for static DOM nodes so switching EN <-> DE is lossless.
const origText = new WeakMap();
const origAttrs = new WeakMap();
const I18N_ATTRS = ["title", "placeholder", "aria-label"];

/** Applies the active language to static HTML elements (e.g. index.html). */
export function applyDomI18n(root = document.body) {
  if (!root) return;
  const walk = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
  let node;
  while ((node = walk.nextNode())) {
    if (node.nodeType === Node.TEXT_NODE) {
      const parent = node.parentElement;
      if (!parent || parent.closest("[data-no-i18n], .xterm")) continue;
      if (!origText.has(node)) {
        const raw = node.nodeValue;
        if (!raw || !raw.trim()) continue;
        origText.set(node, raw);
      }
      const base = origText.get(node);
      if (base !== undefined) node.nodeValue = lang === "en" ? tr(base) : base;
    } else if (node.nodeType === Node.ELEMENT_NODE) {
      if (node.hasAttribute("data-no-i18n")) continue;
      let saved = origAttrs.get(node);
      for (const attr of I18N_ATTRS) {
        if (!node.hasAttribute(attr)) continue;
        if (!saved) { saved = {}; origAttrs.set(node, saved); }
        if (!(attr in saved)) saved[attr] = node.getAttribute(attr);
        node.setAttribute(attr, lang === "en" ? tr(saved[attr]) : saved[attr]);
      }
    }
  }
}

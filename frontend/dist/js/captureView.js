// Pure helpers for the capture dialog (no DOM): text for durations, rates,
// timestamps and the filter a click on a report line stands for.

const nf = (n, digits = 0) => n.toLocaleString("de-DE", { maximumFractionDigits: digits, minimumFractionDigits: digits });

/** 0.25 → "250 ms", 75 → "1 min 15 s", 7300 → "2 h 1 min". */
export function fmtDuration(sec) {
  if (!(sec > 0)) return "0 s";
  if (sec < 1) return `${Math.round(sec * 1000)} ms`;
  if (sec < 60) return `${nf(sec, sec < 10 ? 1 : 0)} s`;
  const m = Math.floor(sec / 60);
  if (m < 60) return `${m} min ${Math.round(sec % 60)} s`;
  return `${Math.floor(m / 60)} h ${m % 60} min`;
}

/** Packets per second, rounded so small rates stay visible. */
export function fmtRate(perSec) {
  if (!perSec) return "0/s";
  return `${nf(perSec, perSec < 10 ? 1 : 0)}/s`;
}

/** Seconds since the first packet, to the millisecond. */
export const fmtTime = (t) => nf(t, 3);

/** 86400 → "1 Tag", 3600 → "1 h", 600 → "10 min". */
export function fmtLease(sec) {
  if (!sec) return "";
  if (sec % 86400 === 0) return sec === 86400 ? "1 Tag" : `${sec / 86400} Tage`;
  if (sec % 3600 === 0) return `${sec / 3600} h`;
  if (sec % 60 === 0) return `${sec / 60} min`;
  return `${sec} s`;
}

// Protocol names in the report that the filter knows as words.
const FILTER_WORDS = new Set(["arp", "dhcp", "dns", "lldp", "cdp", "tcp", "udp", "icmp", "igmp", "lacp", "dtp", "ipv4", "ipv6"]);

/** The filter text that shows the packets behind a report line. */
export function filterFor(kind, value) {
  const v = String(value);
  switch (kind) {
    case "vlan": return v === "ohne Tag" ? "vlan 0" : v.toLowerCase();
    case "addr": return v;
    case "proto": {
      const w = v.toLowerCase();
      if (w.endsWith("stp")) return "stp";
      if (w.startsWith("vrrp")) return "vrrp";
      if (w.startsWith("hsrp")) return "hsrp";
      if (w === "icmpv6") return "icmp ipv6";
      if (FILTER_WORDS.has(w)) return w;
      return w.includes(" ") ? "" : w; // other names: plain text search
    }
  }
  return "";
}

/** The server of a TLS session: its name (SNI) when the client sent one. */
export const tlsServer = (s) => (s.sni ? `${s.sni} · ${s.server}` : s.server);

/** One line about TLS in the capture and the keys given so far. */
export function tlsSummary(sum) {
  if (!sum || !sum.sessions) return "Keine TLS-Verbindungen im Mitschnitt.";
  const parts = [`${nf(sum.sessions)} TLS-Verbindung${sum.sessions === 1 ? "" : "en"}`, `${nf(sum.decrypted)} entschlüsselt`];
  if (sum.embedded) parts.push(`${nf(sum.embedded)} Schlüssel steckten in der Datei`);
  if (sum.dropped) parts.push(`${nf(sum.dropped)} weitere nicht aufgenommen`);
  return parts.join(" · ");
}

/**
 * Ready-made filters for troubleshooting. A Go test parses every filter
 * here, so a typo fails the build instead of the user.
 */
export const FILTER_PRESETS = [
  { group: "Fehlersuche", items: [
    { label: "Alle Probleme", filter: "problem", title: "TCP-Resets und -Wiederholungen, volles Empfangsfenster, ICMP- und DNS-Fehler, DHCP-Ablehnungen" },
    { label: "Ohne Grundrauschen", filter: "!rauschen", title: "Blendet STP, LLDP, CDP, DTP, LACP, mDNS, SSDP, LLMNR und NetBIOS aus" },
    { label: "Verbindungsversuche (SYN)", filter: "syn", title: "TCP-Verbindungsaufbau" },
    { label: "TCP-Resets", filter: "reset", title: "Abgelehnte oder abgebrochene Verbindungen" },
    { label: "TCP-Wiederholungen", filter: "wiederholung", title: "Daten, die noch einmal gesendet wurden: Paketverlust" },
    { label: "Volles Empfangsfenster", filter: "fenster", title: "Empfänger kommt nicht hinterher (Zero Window)" },
    { label: "ICMP-Fehler", filter: "icmpfehler", title: "Ziel unerreichbar, TTL abgelaufen, Umleitung" },
    { label: "DNS-Fehler", filter: "dnsfehler", title: "Antworten mit Fehler, auch „gibt es nicht“" },
    { label: "DHCP abgelehnt (NAK)", filter: "nak", title: "Der DHCP-Server lehnt ab" },
    { label: "IP-Fragmente", filter: "fragment", title: "Zerteilte Pakete: MTU zu klein?" },
    { label: "Klartext-Protokolle", filter: "klartext", title: "Telnet, FTP, TFTP, HTTP, POP3, IMAP, SNMP, LDAP: Logins lesbar" },
  ] },
  { group: "Netz und Switch", items: [
    { label: "DHCP", filter: "dhcp" },
    { label: "ARP", filter: "arp" },
    { label: "DNS", filter: "dns" },
    { label: "Broadcast", filter: "broadcast" },
    { label: "Multicast", filter: "multicast" },
    { label: "Switch-Protokolle", filter: "l2", title: "STP, LLDP, CDP, DTP, LACP, VTP, UDLD" },
    { label: "Spanning Tree", filter: "stp" },
    { label: "Nachbarn (LLDP/CDP)", filter: "nachbar" },
    { label: "Gateways (HSRP/VRRP)", filter: "gateway" },
    { label: "ICMP", filter: "icmp" },
  ] },
];

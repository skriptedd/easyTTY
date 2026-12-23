// Packet analysis: open a pcap/pcapng file and see what it says about the
// switch port (neighbours, DHCP, spanning tree, gateways, conflicts, load),
// then filter, search and take single packets apart.
import { api, errMsg } from "./api.js";
import { fmtDate, fmtSize, h, modal, toast } from "./ui.js";
import { FILTER_PRESETS, filterFor, fmtDuration, fmtLease, fmtRate, fmtTime, tlsSummary } from "./captureView.js";
import { tlsView } from "./captureTLS.js";

const PAGE = 500;
const FILTER_DELAY = 200;
const nf = (n) => n.toLocaleString("de-DE");

/** Opens the dialog and asks for a file right away. */
export function openCapture() {
  let report = null;
  let filterText = "";
  let shown = 0;
  let timer = 0;
  let seq = 0;

  const info = h("div", { class: "cap-file hint" });
  const openBtn = h("button", { class: "btn", type: "button", onclick: () => pick() }, "Datei öffnen…");
  const tabs = h("div", { class: "seg cap-tabs", hidden: true });
  const checkView = h("div", { class: "cap-check", hidden: true });
  const filter = h("input", { type: "search", class: "cap-filter", spellcheck: false,
    placeholder: "Filter: problem · dhcp · 10.0.0.5 · 10.0.0.0/24 · port 22 · vlan 10 · !rauschen · Text",
    oninput: () => {
      syncPreset();
      clearTimeout(timer);
      timer = setTimeout(() => query(filter.value), FILTER_DELAY);
    } });
  const preset = h("select", { class: "cap-preset", title: "Fertige Filter für die Fehlersuche",
    onchange: () => {
      if (!preset.value) return;
      filter.value = preset.value;
      query(filter.value);
      filter.focus();
    } },
  h("option", { value: "" }, "Vorlage…"),
  ...FILTER_PRESETS.map((g) => h("optgroup", { label: g.group },
    g.items.map((p) => h("option", { value: p.filter, title: p.title || "" }, p.label)))));
  /** Shows the preset the filter text is, or the placeholder once edited. */
  const syncPreset = () => {
    const v = filter.value.trim();
    preset.value = [...preset.options].some((o) => o.value === v) ? v : "";
  };
  const filterMsg = h("div", { class: "hint" });
  const list = h("div", { class: "cap-list" });
  const more = h("button", { class: "btn small", type: "button", hidden: true, onclick: () => load(true) }, "Weitere laden");
  const detail = h("div", { class: "cap-detail", hidden: true });
  const packetView = h("div", { class: "cap-packets", hidden: true },
    h("div", { class: "cap-filter-row" }, preset, filter), filterMsg, list, more, detail);
  const tls = tlsView((sum) => {
    report.tls = sum;
    checkView.replaceChildren(...portCheck(report, show, () => tab("tls")));
  });
  const card = (title, desc) => h("div", { class: "cap-gcard" }, h("b", {}, title), h("p", {}, desc));
  const empty = h("div", { class: "cap-empty" },
    h("div", { class: "cap-guide-head" },
      h("h3", {}, "Was du hier auswerten kannst"),
      h("button", { class: "btn primary", type: "button", onclick: () => pick() }, "Mitschnitt öffnen…")),
    h("div", { class: "cap-guide" },
      card("Switch-Port & Nachbarn", "LLDP/CDP-Nachbarn, VLANs, DHCP-Server, Spanning Tree (Root/Topologie) und HSRP/VRRP-Gateways auf einen Blick."),
      card("Automatische Fehlersuche", "Erkennt doppelte IPs, ARP-/Broadcast-Stürme, Schleifen, Port-Scans, DHCP-Fehler, TCP-Resets und Wiederholungen."),
      card("Paketfilter & Hex-Ansicht", "Schnellfilter nach Protokoll, IP, Subnetz, Port, VLAN oder Problemen – inkl. Einzelpaket-Inspektion und Hex-Dump."),
      card("TLS-Entschlüsselung", "Entschlüsselt HTTPS/TLS-Verkehr (TLS 1.2 & 1.3) per SSLKEYLOGFILE oder RSA-Key und zeigt HTTP-Anfragen im Klartext.")),
    h("p", { class: "hint" }, "Unterstützte Formate: .pcap, .pcapng und .snoop (auch .gz-komprimiert). Die Datei wird ausschließlich lesend geöffnet – kein Treiber oder WinPcap/Npcap nötig."));
  const body = h("div", { class: "cap" }, h("div", { class: "cap-top" }, tabs, info, openBtn), empty, checkView, packetView, tls.el);

  const tab = (name) => {
    tabs.querySelectorAll("button").forEach((b) => b.classList.toggle("on", b.dataset.t === name));
    checkView.hidden = name !== "check";
    packetView.hidden = name !== "packets";
    tls.el.hidden = name !== "tls";
    if (name === "packets") filter.focus();
  };
  const tabBtn = (t, label) => h("button", { type: "button", "data-t": t, onclick: () => tab(t) }, label);
  const tlsTab = tabBtn("tls", "TLS");
  tabs.append(tabBtn("check", "Port-Check"), tabBtn("packets", "Pakete"), tlsTab);

  /** Shows the packets behind a report line. */
  const show = (text) => {
    if (!text) return;
    filter.value = text;
    syncPreset();
    tab("packets");
    query(text);
  };

  async function pick() {
    openBtn.disabled = true;
    const before = openBtn.textContent;
    openBtn.textContent = "Lese…";
    try {
      const r = await api.CaptureOpen("");
      if (r) {
        report = r;
        render();
      }
    } catch (e) {
      toast("Mitschnitt: " + errMsg(e), "err");
    } finally {
      openBtn.disabled = false;
      openBtn.textContent = report ? "Andere Datei…" : before;
    }
  }

  function render() {
    const r = report;
    empty.hidden = true;
    tabs.hidden = false;
    info.textContent = `${r.file} · ${nf(r.packets)} Pakete · ${fmtSize(r.bytes)} · ${fmtDuration(r.seconds)}` + (r.start ? ` · ab ${fmtDate(r.start)}` : "");
    checkView.replaceChildren(...portCheck(r, show, () => tab("tls")));
    tlsTab.hidden = !r.tls.sessions;
    tls.show(r.tls);
    filter.value = "";
    detail.hidden = true;
    syncPreset();
    query("");
    tab("check");
  }

  async function query(text) {
    filterText = text;
    shown = 0;
    await load(false);
  }

  async function load(append) {
    const my = ++seq;
    try {
      const p = await api.CaptureQuery(filterText, append ? shown : 0, PAGE);
      if (my !== seq) return; // a newer filter is on its way
      filter.classList.remove("bad");
      if (!append) list.replaceChildren(listHead());
      list.append(...p.rows.map(rowEl));
      shown += p.rows.length;
      more.hidden = shown >= p.total;
      const cut = report.listed < report.packets ? ` (die Liste hat die ersten ${nf(report.listed)})` : "";
      filterMsg.textContent = (filterText.trim() ? `${nf(p.total)} von ${nf(report.listed)} Paketen` : `${nf(p.total)} Pakete`) + cut;
    } catch (e) {
      if (my !== seq) return;
      filter.classList.add("bad");
      filterMsg.textContent = errMsg(e);
    }
  }

  const listHead = () => h("div", { class: "cap-row head" },
    ["Nr", "Zeit", "Quelle", "Ziel", "Protokoll", "Info"].map((t) => h("span", {}, t)));

  const rowEl = (p) => h("div", { class: "cap-row", tabindex: 0, title: "Klicken: Paket zerlegen",
    onclick: (e) => openPacket(p.no, e.currentTarget),
    onkeydown: (e) => { if (e.key === "Enter") openPacket(p.no, e.currentTarget); } },
  h("span", { class: "n" }, String(p.no)),
  h("span", { class: "t" }, fmtTime(p.t)),
  h("span", { class: "a" }, p.src),
  h("span", { class: "a" }, p.dst),
  h("span", { class: "p" }, p.proto + (p.vlan ? ` · VLAN ${p.vlan}` : "")),
  h("span", { class: "i", title: p.info }, p.info));

  async function openPacket(no, el) {
    list.querySelectorAll(".cap-row.on").forEach((r) => r.classList.remove("on"));
    el.classList.add("on");
    try {
      const d = await api.CapturePacket(no);
      detail.replaceChildren(
        h("div", { class: "cap-section" }, `Paket ${d.packet.no} · ${nf(d.packet.len)} Bytes`),
        d.lines.length ? h("ul", { class: "cap-lines" }, d.lines.map((l) => h("li", {}, l))) : h("div", { class: "hint" }, "Nichts weiter entschlüsselt."),
        h("pre", { class: "cap-hex" }, d.hex),
        d.cut ? h("div", { class: "hint" }, "Gekürzt auf die ersten 16 KB.") : null);
      detail.hidden = false;
      detail.scrollIntoView({ block: "nearest" });
    } catch (e) {
      toast("Paket: " + errMsg(e), "err");
    }
  }

  const done = modal((close) => ({
    head: "Mitschnitt",
    wide: true,
    body,
    foot: h("button", { class: "btn", type: "button", onclick: () => close() }, "Schließen"),
  }));
  done.then(() => { clearTimeout(timer); seq++; api.CaptureClose(); });
  return done;
}

// --- port check ---

const section = (title, ...children) => h("div", { class: "cap-block" }, h("div", { class: "cap-section" }, title), ...children);
const kv = (pairs) => h("div", { class: "cap-kv" }, pairs.filter(([, v]) => v !== "" && v != null && v !== 0)
  .flatMap(([k, v]) => [h("span", { class: "k" }, k), h("span", { class: "v" }, String(v))]));
const none = (text) => h("div", { class: "hint" }, text);

/** A clickable text that shows its packets. */
const link = (text, filterText, show) => filterText
  ? h("button", { class: "cap-link", type: "button", title: `Pakete dazu anzeigen (${filterText})`, onclick: () => show(filterText) }, text)
  : h("span", {}, text);

function portCheck(r, show, showTLS) {
  const out = [];
  if (r.warnings.length) out.push(h("div", { class: "cap-warn" }, r.warnings.map((w) => h("div", {}, link(w.text, w.filter, show)))));
  else if (r.packets) out.push(h("div", { class: "cap-ok" }, "Nichts Auffälliges gefunden."));
  out.push(section("Nachbar (LLDP/CDP)", ...(r.neighbors.length ? r.neighbors.map((n) => neighbor(n, show))
    : [none("Kein LLDP/CDP gesehen. Switche senden es meist alle 30–60 s: länger mitschneiden, oder es ist am Port abgeschaltet.")])));
  out.push(section("DHCP", ...(r.dhcp.length ? r.dhcp.map((s) => dhcpServer(s, show))
    : [none("Kein DHCP-Server hat geantwortet (oder niemand hat gefragt).")])));
  out.push(section("Spanning Tree", r.stp.length ? stpTable(r, show)
    : none("Keine BPDUs gesehen: kein Spanning Tree an diesem Port, oder ein BPDU-Filter ist an.")));
  if (r.gateways.length || r.routers6.length) out.push(section("Gateways", gatewayList(r, show)));
  if (r.tls.sessions) {
    out.push(section("TLS", h("div", {}, h("button", { class: "cap-link", type: "button", onclick: showTLS }, tlsSummary(r.tls)),
      r.tls.decrypted < r.tls.sessions ? h("span", { class: "muted" }, " · mit Schlüssel entschlüsseln") : null)));
  }
  out.push(h("div", { class: "cap-cols" },
    section("Last", kv([
      ["Broadcast", `${nf(r.broadcast.packets)} · Ø ${fmtRate(r.broadcast.perSec)} · Spitze ${nf(r.broadcast.peak)}/s`],
      ["Multicast", `${nf(r.multicast.packets)} · Ø ${fmtRate(r.multicast.perSec)} · Spitze ${nf(r.multicast.peak)}/s`],
    ])),
    section("VLANs", counts(r.vlans, "vlan", show))));
  out.push(h("div", { class: "cap-cols" },
    section("Protokolle", counts(r.protocols, "proto", show)),
    section("Meiste Daten von", counts(r.talkers, "addr", show, true))));
  return out;
}

function neighbor(n, show) {
  return h("div", { class: "cap-card" },
    h("div", { class: "cap-card-head" }, link(n.device || "(ohne Namen)", `mac ${n.mac}`, show), h("span", { class: "muted" }, ` über ${n.proto}`)),
    kv([["Port", n.port + (n.portDesc ? ` (${n.portDesc})` : "")], ["Mgmt-IP", n.mgmtIp], ["Native VLAN", n.nativeVlan],
      ["Voice-VLAN", n.voiceVlan], ["Plattform", n.platform], ["Kann", n.caps], ["Duplex", n.duplex], ["VTP-Domäne", n.vtpDomain],
      ["Software", n.software], ["MAC", n.mac]]));
}

function dhcpServer(s, show) {
  const seen = [s.offers && `${s.offers}× Angebot`, s.acks && `${s.acks}× bestätigt`, s.naks && `${s.naks}× abgelehnt`].filter(Boolean).join(", ");
  return h("div", { class: "cap-card" },
    h("div", { class: "cap-card-head" }, link(s.server, `dhcp ${s.server}`, show), h("span", { class: "muted" }, ` · ${seen}`)),
    kv([["Gateway", s.router], ["Maske", s.mask], ["DNS", s.dns], ["Domäne", s.domain], ["Lease", fmtLease(s.leaseSec)],
      ["TFTP", s.tftp], ["Clients", s.clients], ["MAC", s.mac]]));
}

function stpTable(r, show) {
  return h("div", { class: "cap-table" },
    h("div", { class: "cap-trow head" }, ["VLAN", "Art", "Root-Bridge", "Kosten", "gesendet von"].map((t) => h("span", {}, t))),
    r.stp.map((b) => h("div", { class: "cap-trow" },
      h("span", {}, b.vlan ? String(b.vlan) : "–"),
      h("span", {}, b.version),
      h("span", { class: "mono" }, `${b.rootPrio} · ${b.root}`),
      h("span", {}, String(b.cost)),
      link(`${b.bridgePrio} · ${b.bridge}`, `stp mac ${b.bridge}`, show))));
}

function gatewayList(r, show) {
  const rows = r.gateways.map((g) => h("div", {},
    link(`${g.proto} Gruppe ${g.group}: ${g.virtualIp}`, `${filterFor("proto", g.proto)} ${g.source}`, show),
    h("span", { class: "muted" }, ` · ${g.state ? g.state + " · " : ""}Priorität ${g.priority} · von ${g.source}`)));
  for (const ip of r.routers6) {
    rows.push(h("div", {}, link(`IPv6-Router ${ip}`, `icmp ${ip}`, show), h("span", { class: "muted" }, " · kündigt sich an (RA)")));
  }
  return h("div", { class: "cap-gw" }, rows);
}

function counts(list, kind, show, bytes = false) {
  if (!list.length) return none("–");
  return h("div", { class: "cap-counts" }, list.map((c) => h("div", { class: "cap-count" },
    link(c.name, filterFor(kind, c.name), show),
    h("span", { class: "muted" }, bytes ? `${fmtSize(c.bytes)} · ${nf(c.packets)}` : nf(c.packets)))));
}

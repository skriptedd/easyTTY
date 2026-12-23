// Subnet calculator (Alt+M): network, broadcast, host range, mask, wildcard,
// binary view, ready Cisco lines and splitting into smaller networks. Every
// value copies on click; a network can go straight into the ping scan.
import { clipboard } from "./api.js";
import { h, modal, store, toast } from "./ui.js";
import { calc, parseInput, prefixInfo, split, toBin, toIp } from "./subnetCalc.js";

const LAST_KEY = "easytty.subnet";
const SPLIT_STEPS = 8; // offer /n+1 … /n+8
const MAX_PING = 4096; // as internal/ping takes (a /20 still fits)

const copy = (text) => { clipboard.set(text); toast(`„${text}“ kopiert.`); };
const fmt = (n) => n.toLocaleString("de-DE");
const OCTET = ["", "1.", "2.", "3.", "4."];
const TABLE_FROM = 8; // the cheat sheet lists /8 … /32
const STARTS_SHOWN = 16;

/** A value that copies itself on click. */
const val = (text, cls = "") => h("button", { class: "sn-val " + cls, type: "button", title: "Klicken: kopieren", onclick: () => copy(text) }, text);

/** Binary address with the network bits in bold. */
function binary(n, prefix) {
  const bits = toBin(n);
  const at = prefix === 0 ? 0 : prefix + Math.floor((prefix - 1) / 8); // skip the dots before the cut
  return h("span", { class: "sn-bin" }, h("b", {}, bits.slice(0, at)), bits.slice(at));
}

/**
 * Opens the calculator. hooks.ping(spec, title) opens the ping scan;
 * start: text to calculate first (else the last input).
 */
export function openSubnet(hooks = {}, start = "") {
  const input = h("input", { class: "sn-input", spellcheck: false, autofocus: true,
    placeholder: "10.1.2.77/26 · 10.1.2.77 255.255.255.192 · 10.1.2.64 0.0.0.63",
    value: start || store.get(LAST_KEY, "") });
  const out = h("div", { class: "sn-out" });
  const pingBtn = h("button", { class: "btn", type: "button",
    onclick: () => cur && ping({ spec: `${toIp(cur.network)}/${cur.prefix}`, title: `${toIp(cur.network)}/${cur.prefix}`, ip: cur.inputIp, first: toIp(cur.first), autoStart: false }) }, "In Ping & Scan öffnen");
  const splitSel = h("select", {});
  const splitOut = h("div", { class: "sn-split" });
  const splitBox = h("div", { class: "sn-split-box" },
    h("div", { class: "sn-section" }, "Aufteilen"),
    h("div", { class: "row sn-split-pick" }, splitSel),
    splitOut);
  let cur = null;
  let close;

  const ping = (preset) => { close?.(); hooks.ping?.(preset); };

  const renderSplit = () => {
    if (!cur || !splitSel.value) { splitOut.replaceChildren(); return; }
    const { count, subnets } = split(cur.network, cur.prefix, +splitSel.value);
    splitOut.replaceChildren(
      h("div", { class: "hint" }, `${fmt(count)} Netze à ${fmt(subnets[0].usable)} nutzbare Adressen` + (count > subnets.length ? `, die ersten ${subnets.length} stehen hier` : "")),
      h("div", { class: "sn-split-list" }, subnets.map((s, k) => h("div", { class: "sn-split-row" },
        h("span", { class: "k" }, String(k + 1)),
        val(`${toIp(s.network)}/${s.prefix}`),
        h("span", {}, `${toIp(s.first)} – ${toIp(s.last)}`),
        h("span", { class: "muted" }, `Broadcast ${toIp(s.broadcast)}`),
        h("button", { class: "btn small", type: "button", title: "Dieses Netz in Ping & Scan öffnen (vor Start anpassbar)",
          onclick: () => ping({ spec: `${toIp(s.network)}/${s.prefix}`, title: `${toIp(s.network)}/${s.prefix}`, first: toIp(s.first), autoStart: false }) }, "Ping & Scan")))));
  };

  const row = (label, ...v) => [h("span", { class: "sn-label" }, label), h("div", { class: "sn-cell" }, ...v)];

  const noNetwork = () => {
    cur = null;
    splitBox.hidden = true;
    pingBtn.disabled = true;
    splitSel.replaceChildren();
    renderSplit();
  };

  /** Empty field: all prefixes at a glance; a click takes one. */
  const cheatSheet = () => h("div", {},
    h("div", { class: "hint" }, "Adresse mit Präfix (10.1.2.77/26) oder nur ein Präfix (/27), eine Maske oder eine Wildcard. Oder hier eine Zeile anklicken:"),
    h("div", { class: "sn-table" },
      h("div", { class: "sn-trow head" }, h("span", {}, "Präfix"), h("span", {}, "Maske"), h("span", {}, "Wildcard"), h("span", {}, "nutzbar"), h("span", {}, "Adressen")),
      Array.from({ length: 33 - TABLE_FROM }, (_, k) => prefixInfo(TABLE_FROM + k)).map((i) => h("button", {
        class: "sn-trow", type: "button", title: `/${i.prefix} ansehen`,
        onclick: () => { input.value = `/${i.prefix}`; render(); input.focus(); },
      }, h("span", {}, `/${i.prefix}`), h("span", {}, toIp(i.mask)), h("span", {}, toIp(i.wildcard)), h("span", {}, fmt(i.usable)), h("span", {}, fmt(i.total))))));

  /** A prefix, mask or wildcard without an address: what follows from it alone. */
  const prefixOnly = (r) => {
    const i = prefixInfo(r.prefix);
    const starts = i.starts.length > STARTS_SHOWN ? [...i.starts.slice(0, STARTS_SHOWN / 2).map(String), "…", String(i.starts.at(-1))] : i.starts.map(String);
    return h("div", {},
      r.from ? h("div", { class: "hint" }, `Als ${r.from === "mask" ? "Netzmaske" : "Cisco-Wildcard"} gelesen.`) : "",
      h("div", { class: "sn-grid" },
        ...row("Präfix", val(`/${i.prefix}`, "big")),
        ...row("Netzmaske", val(toIp(i.mask))),
        ...row("Wildcard", val(toIp(i.wildcard)), h("span", { class: "muted" }, "für ACLs und OSPF")),
        ...row("Anzahl", h("span", {}, `${fmt(i.usable)} nutzbar`), h("span", { class: "muted" }, `von ${fmt(i.total)} Adressen pro Netz`)),
        ...row("Schrittweite", h("span", {}, `${i.block} im ${OCTET[i.octet]} Oktett`),
          h("span", { class: "muted" }, i.prefix > 0 ? `${fmt(i.perParent)} Netze pro /${i.parent}` : "das ganze Internet")),
        ...row("Netze beginnen bei", h("span", { class: "sn-starts" }, starts.join("  ")),
          h("span", { class: "muted" }, `(im ${OCTET[i.octet]} Oktett)`)),
        ...row("Binär", h("div", { class: "sn-bins" }, h("div", {}, h("span", { class: "muted" }, "Maske   "), binary(i.mask, i.prefix))))),
      h("div", { class: "hint" }, `Mit Adresse davor (z. B. 10.1.2.77/${i.prefix}) rechnet er das konkrete Netz aus, mit Broadcast, Hosts und Aufteilen.`));
  };

  const render = () => {
    const r = parseInput(input.value);
    if (!input.value.trim()) {
      noNetwork();
      out.replaceChildren(cheatSheet());
      return;
    }
    if (r.error || r.prefixOnly) {
      noNetwork();
      out.replaceChildren(r.error ? h("div", { class: "sn-err" }, r.error) : prefixOnly(r));
      if (r.prefixOnly) store.set(LAST_KEY, input.value.trim());
      return;
    }
    store.set(LAST_KEY, input.value.trim());
    splitBox.hidden = false;
    const c = calc(r.ip, r.prefix);
    cur = { ...c, inputIp: toIp(r.ip) };
    pingBtn.disabled = false;
    pingBtn.title = c.total > MAX_PING
      ? `Im Ping-Tool öffnen (das ganze /${c.prefix} hat mehr als ${fmt(MAX_PING)} Adressen – dort Bereich, einzelne IP oder Dauerping wählen)`
      : "Im Ping-Tool öffnen (Netz, einzelne IP oder Dauerping wählen)";
    const net = `${toIp(c.network)}/${c.prefix}`;
    const ciscoLines = [
      ["Interface", `ip address ${toIp(c.first)} ${toIp(c.mask)}`],
      ["Route", `ip route ${toIp(c.network)} ${toIp(c.mask)} NEXT-HOP`],
      ["ACL", `permit ip ${toIp(c.network)} ${toIp(c.wildcard)} any`],
      ["OSPF", `network ${toIp(c.network)} ${toIp(c.wildcard)} area 0`],
    ];
    out.replaceChildren(
      // "" not null: replaceChildren would print "null"
      r.assumed ? h("div", { class: "hint" }, "Ohne Maske gerechnet als /24. Schreib /26 oder die Maske dazu.") : "",
      r.wildcard ? h("div", { class: "hint" }, `Als Cisco-Wildcard gelesen (${toIp(c.wildcard)} = /${c.prefix}).`) : "",
      h("div", { class: "sn-grid" },
        ...row("Netz", val(net, "big"), h("span", { class: "muted" }, c.kind)),
        ...row("Netzmaske", val(toIp(c.mask)), val(`/${c.prefix}`)),
        ...row("Wildcard", val(toIp(c.wildcard)), h("span", { class: "muted" }, "für ACLs und OSPF")),
        ...row(c.prefix >= 31 ? "Adressen" : "Hosts", val(toIp(c.first)), h("span", {}, "bis"), val(toIp(c.last))),
        ...row("Broadcast", c.prefix >= 31 ? h("span", { class: "muted" }, c.prefix === 32 ? "– (einzelne Adresse)" : "– (Punkt-zu-Punkt nach RFC 3021)") : val(toIp(c.broadcast))),
        ...row("Anzahl", h("span", {}, `${fmt(c.usable)} nutzbar`), h("span", { class: "muted" }, `von ${fmt(c.total)} Adressen`)),
        ...row("Binär", h("div", { class: "sn-bins" },
          h("div", {}, h("span", { class: "muted" }, "Adresse "), binary(c.ip, c.prefix)),
          h("div", {}, h("span", { class: "muted" }, "Maske   "), binary(c.mask, c.prefix)))),
      ),
      h("div", { class: "sn-section" }, "Für Cisco"),
      h("div", { class: "sn-cisco" }, ciscoLines.map(([label, line]) => h("div", { class: "sn-cisco-row" },
        h("span", { class: "muted" }, label), h("code", {}, line),
        h("button", { class: "btn small", type: "button", onclick: () => copy(line) }, "Kopieren")))),
    );
    const steps = [];
    for (let p = c.prefix + 1; p <= Math.min(32, c.prefix + SPLIT_STEPS); p++) steps.push(p);
    const keep = splitSel.value;
    splitSel.replaceChildren(h("option", { value: "" }, steps.length ? "nicht aufteilen" : "kleiner geht nicht"),
      ...steps.map((p) => h("option", { value: p, selected: String(p) === keep }, `in /${p} (${fmt(2 ** (p - c.prefix))} Netze)`)));
    renderSplit();
  };

  input.addEventListener("input", render);
  splitSel.addEventListener("change", renderSplit);
  render();

  return modal((c) => {
    close = c;
    return {
      head: "Subnetz-Rechner",
      wide: true,
      onKey: (e) => { if (e.key === "Enter" && e.target === input && cur) { e.preventDefault(); copy(`${toIp(cur.network)}/${cur.prefix}`); } },
      body: h("div", { class: "sn" },
        h("label", { class: "field" }, h("span", {}, "Adresse mit Präfix, Maske oder Wildcard – oder nur /27, eine Maske, eine Wildcard (Enter kopiert das Netz)"), input),
        out,
        splitBox),
      foot: [
        pingBtn,
        h("button", { class: "btn primary", onclick: () => c() }, "Schließen"),
      ],
    };
  });
}

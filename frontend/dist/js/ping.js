// Ping pool: pings many addresses at once (ranges, networks, names), once or
// again and again, e.g. to watch switches come back after a reload. The run
// lives in the backend, so the dialog can close while it keeps watching.
import { api, clipboard, errMsg, events } from "./api.js";
import { contextMenu, h, modal, store, toast } from "./ui.js";

const CFG_KEY = "easytty.ping";
const DEFAULTS = { spec: "", timeoutMs: 1000, repeat: false, intervalSec: 5, names: false };
const TIMEOUTS = [500, 1000, 2000, 3000];
const MAX_TOASTS = 3; // changes shown one by one while the dialog is closed

let state = null; // last run as the backend reported it
let onUpdate = null; // set while the dialog is open
let onRunning = () => {};
let hooks = { sessions: () => [], connect: () => {}, quick: () => {}, newSession: () => {} };

/**
 * Call once at startup. running(bool) marks the header button; app hooks:
 * sessions() saved sessions, connect(session), quick(target), newSession(preset).
 */
export function initPing(running, appHooks) {
  onRunning = running;
  hooks = { ...hooks, ...appHooks };
  events.on("ping:update", (u) => {
    if (state && u.run === state.run) apply(u);
    onRunning(u.running);
    if (onUpdate) onUpdate(u);
    else announce(u.changes || []);
  });
}

function apply(u) {
  for (const x of u.hosts || []) state.hosts[x.index] = x;
  state = { ...state, round: u.round, running: u.running, up: u.up, down: u.down };
}

const hostLabel = (x) => (x.name || x.ip) && x.target !== (x.name || x.ip) ? `${x.target} (${x.name || x.ip})` : x.target;

/** While the dialog is closed, a repeated run reports devices that come and go. */
function announce(changes) {
  if (!changes.length) return;
  if (changes.length > MAX_TOASTS) {
    const up = changes.filter((c) => c.alive).length;
    toast(`Ping-Pool: ${up} wieder erreichbar, ${changes.length - up} ohne Antwort.`, "info", 8000,
      [{ label: "Anzeigen", close: true, action: () => openPing() }]);
    return;
  }
  for (const c of changes) {
    toast(c.alive ? `${hostLabel(c)} antwortet wieder.` : `${hostLabel(c)} antwortet nicht mehr.`, c.alive ? "ok" : "err", 8000,
      [{ label: "Ping-Pool", close: true, action: () => openPing() }]);
  }
}

/** TTL on arrival hints at the system: start values 255, 128 and 64 minus the hops. */
function ttlHint(ttl) {
  if (!ttl) return "";
  if (ttl > 128) return "Startwert 255: meist Netzwerkgerät (Cisco, Switch, Router)";
  if (ttl > 64) return "Startwert 128: meist Windows";
  return "Startwert 64: meist Linux, Unix, Mac oder ein Embedded-Gerät";
}

const clock = (ms) => new Date(ms).toLocaleTimeString("de-DE");

/** The saved session for a host, if one points at its name or address. */
function sessionFor(x, sessions) {
  const keys = [x.target, x.ip].filter(Boolean).map((v) => v.toLowerCase());
  return sessions.find((s) => s.host && keys.includes(s.host.toLowerCase()));
}

/**
 * Opens the ping pool. preset: {spec, title} from a folder; it starts right away.
 */
export async function openPing(preset = null) {
  let info;
  try { info = await api.PingState(); } catch (e) { toast(errMsg(e), "err"); return; }
  state = info;
  const cfg = { ...DEFAULTS, ...store.get(CFG_KEY, {}) };
  const running = () => state.running;
  const sessions = hooks.sessions();
  let filter = "all";

  const spec = h("textarea", { rows: 3, spellcheck: false, class: "ping-spec",
    placeholder: "10.0.0.1-50   192.168.1.0/24   10.0.1.*   core-sw1, 10.0.2.5 …" });
  spec.value = preset?.spec ?? (state.hosts.length ? state.config.spec : cfg.spec);
  const timeout = h("select", {}, TIMEOUTS.map((ms) => h("option", { value: ms, selected: ms === (state.hosts.length ? state.config.timeoutMs : cfg.timeoutMs) }, ms < 1000 ? `${ms} ms` : `${ms / 1000} s`)));
  const repeat = h("input", { type: "checkbox", checked: state.hosts.length ? state.config.intervalSec > 0 : cfg.repeat });
  const interval = h("input", { type: "number", min: 2, max: 3600, value: state.config?.intervalSec || cfg.intervalSec, class: "ping-interval" });
  const names = h("input", { type: "checkbox", checked: state.hosts.length ? state.config.names : cfg.names });
  const startBtn = h("button", { class: "btn primary" });
  const statusEl = h("div", { class: "fw-status" });
  const counts = h("div", { class: "ping-filter" });
  const list = h("div", { class: "ping-list" });
  const configEls = [spec, timeout, repeat, interval, names];
  let rows = []; // row elements by host index

  const nets = (info.networks || []).map((n) => h("button", {
    class: "chip", type: "button", title: `${n.interface}, dieser PC: ${n.ip}`,
    onclick: () => { spec.value = n.cidr; spec.focus(); },
  }, `Eigenes Netz ${n.cidr}`));

  const renderStatus = () => {
    configEls.forEach((el) => { el.disabled = running(); });
    startBtn.textContent = running() ? "Stoppen" : "Starten";
    startBtn.classList.toggle("danger", running());
    const total = state.hosts.length;
    const open = total - state.up - state.down;
    if (!total) {
      statusEl.replaceChildren(h("div", { class: "hint" }, "Adressen eintragen: einzelne IPs, Bereiche (10.0.0.1-50), Netze (10.0.0.0/24, ohne Netz- und Broadcast-Adresse), 10.0.0.* oder Namen. Höchstens 4096 auf einmal. Strg+Enter startet."));
      return;
    }
    const parts = [`${state.up} erreichbar`, `${state.down} ohne Antwort`, open > 0 ? `${open} offen` : ""].filter(Boolean).join(" · ");
    statusEl.replaceChildren(running()
      ? h("div", { class: "fw-on" }, h("b", {}, "● läuft"),
        h("span", {}, state.config.intervalSec ? `Runde ${state.round || 1}, alle ${state.config.intervalSec} s` : "eine Runde"),
        h("span", {}, parts))
      : h("div", { class: "fw-on" }, h("span", {}, `Fertig${state.round > 1 ? ` nach ${state.round} Runden` : ""}: ${parts}`)));
  };

  const renderCounts = () => {
    const chip = (key, label, n) => h("button", { class: "chip" + (filter === key ? " on" : ""), type: "button",
      onclick: () => { filter = key; renderCounts(); rows.forEach((r, i) => showRow(r, state.hosts[i])); } }, `${label} (${n})`);
    counts.replaceChildren(
      chip("all", "Alle", state.hosts.length), chip("up", "Erreichbar", state.up), chip("down", "Ohne Antwort", state.down),
      h("button", { class: "btn small", type: "button", disabled: !state.up, title: "Erreichbare Adressen, eine pro Zeile",
        onclick: () => { clipboard.set(state.hosts.filter((x) => x.alive).map((x) => x.ip || x.target).join("\n")); toast(`${state.up} Adressen kopiert.`); } }, "Erreichbare kopieren"));
  };

  const showRow = (row, x) => {
    row.hidden = filter === "up" ? !x.alive : filter === "down" ? !(x.pinged && !x.alive) : false;
  };

  const fillRow = (row, x) => {
    const s = sessionFor(x, sessions);
    const repeatRun = state.config.intervalSec > 0;
    const lost = x.sent - x.received;
    const changed = x.pinged && state.round > 1 && x.since > state.started && Date.now() - x.since < (state.config.intervalSec + 2) * 1000;
    row.className = "ping-row " + (!x.pinged ? "wait" : x.alive ? "up" : "down") + (changed ? " changed" : "");
    row.title = x.alive ? "" : x.status || "";
    row.replaceChildren(
      h("span", { class: "dot" }),
      h("span", { class: "addr", title: x.ip && x.ip !== x.target ? `${x.target} → ${x.ip}` : x.target }, x.target),
      h("span", { class: "nm", title: s ? `Session „${s.name}“${x.name ? `, DNS: ${x.name}` : ""}` : x.name },
        s ? s.name : x.target !== x.ip && x.ip ? x.ip : x.name || ""),
      h("span", { class: "rtt" }, x.alive ? (x.rttMs < 1 ? "<1 ms" : `${Math.round(x.rttMs)} ms`) : x.pinged ? x.status : "…"),
      h("span", { class: "ttl", title: ttlHint(x.ttl) }, x.alive && x.ttl ? `TTL ${x.ttl}` : ""),
      h("span", { class: "loss", title: repeatRun ? `${x.received} von ${x.sent} beantwortet` : "" },
        repeatRun && x.sent ? `${Math.round((lost / x.sent) * 100)} % Verlust` : ""),
      h("span", { class: "since", title: "Status unverändert seit" }, repeatRun && x.since ? `seit ${clock(x.since)}` : ""));
    showRow(row, x);
  };

  const buildRows = () => {
    rows = state.hosts.map((x) => {
      const row = h("div", { class: "ping-row" });
      row.addEventListener("dblclick", () => openHost(x.index));
      row.addEventListener("contextmenu", (e) => { e.preventDefault(); hostMenu(x.index, e.clientX, e.clientY); });
      fillRow(row, x);
      return row;
    });
    list.replaceChildren(...(rows.length ? rows : [h("div", { class: "sftp-msg" }, "Noch nichts gepingt.")]));
  };

  let close;
  const openHost = (i) => {
    const x = state.hosts[i];
    const s = sessionFor(x, sessions);
    close?.(true);
    if (s) hooks.connect(s); else hooks.quick(x.ip || x.target);
  };

  const hostMenu = (i, mx, my) => {
    const x = state.hosts[i];
    const s = sessionFor(x, sessions);
    const addr = x.ip || x.target;
    contextMenu(mx, my, [
      s ? { label: `Session „${s.name}“ verbinden`, hint: "Doppelklick", action: () => { close?.(true); hooks.connect(s); } }
        : { label: `SSH zu ${addr} (Quick Connect)`, hint: "Doppelklick", action: () => { close?.(true); hooks.quick(addr); } },
      ...(s ? [{ label: `SSH zu ${addr} (Quick Connect)`, action: () => { close?.(true); hooks.quick(addr); } }] : []),
      { label: "Als Session anlegen…", action: () => { close?.(true); hooks.newSession({ name: x.name || x.target, host: addr }); } },
      "-",
      { label: "Adresse kopieren", action: () => { clipboard.set(addr); toast("Kopiert"); } },
      ...(x.name ? [{ label: "Namen kopieren", action: () => { clipboard.set(x.name); toast("Kopiert"); } }] : []),
    ]);
  };

  const toggle = async () => {
    startBtn.disabled = true;
    try {
      if (running()) {
        await api.PingStop();
      } else {
        const next = { spec: spec.value.trim(), timeoutMs: +timeout.value, repeat: repeat.checked,
          intervalSec: Math.max(2, Math.min(3600, parseInt(interval.value, 10) || 5)), names: names.checked };
        store.set(CFG_KEY, next);
        interval.value = next.intervalSec;
        state = await api.PingStart({ spec: next.spec, timeoutMs: next.timeoutMs, intervalSec: next.repeat ? next.intervalSec : 0, names: next.names });
        onRunning(true);
        buildRows();
      }
    } catch (e) { toast(errMsg(e), "err", 9000); }
    startBtn.disabled = false;
    renderStatus();
    renderCounts();
  };

  startBtn.addEventListener("click", toggle);
  onUpdate = (u) => {
    if (u.run !== state.run) return;
    for (const x of u.hosts || []) if (rows[x.index]) fillRow(rows[x.index], x);
    if (u.roundDone) rows.forEach((r, i) => fillRow(r, state.hosts[i])); // let "changed" marks fade
    renderStatus();
    renderCounts();
  };
  buildRows();
  renderStatus();
  renderCounts();
  if (preset?.spec && spec.value.trim()) {
    if (running()) await api.PingStop().catch(() => {});
    state = { ...state, running: false };
    toggle();
  }

  await modal((c) => {
    close = c;
    return {
      head: preset?.title ? `Ping-Pool – ${preset.title}` : "Ping-Pool",
      wide: true,
      onKey: (e) => { if (e.key === "Enter" && e.ctrlKey && !running()) { e.preventDefault(); toggle(); } },
      body: h("div", { class: "grid ping" },
        h("label", { class: "field full" }, h("span", {}, "Adressen"), spec,
          nets.length ? h("div", { class: "ping-nets" }, nets) : null),
        h("label", { class: "field" }, h("span", {}, "Wartezeit pro Ping"), timeout),
        h("div", { class: "field" }, h("span", {}, "Optionen"),
          h("label", { class: "check", title: "Pingt immer wieder; geht ein Gerät aus oder kommt zurück, meldet easyTTY das auch bei geschlossenem Fenster." }, repeat, "Wiederholen alle", interval, "s"),
          h("label", { class: "check", title: "Holt für erreichbare Adressen den Namen per Reverse-DNS" }, names, "Namen per DNS auflösen")),
        h("div", { class: "full fw-bar" }, statusEl, startBtn),
        h("div", { class: "full ping-head" }, counts),
        h("div", { class: "full" }, list),
        h("div", { class: "full hint" }, "Doppelklick verbindet (gespeicherte Session, sonst SSH), Rechtsklick für mehr. Läuft „Wiederholen“, kannst du das Fenster schließen: Wechsel kommen als Meldung.")),
      foot: [h("button", { class: "btn", onclick: () => c(false) }, "Schließen")],
    };
  });
  onUpdate = null;
}

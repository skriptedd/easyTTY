// Ping scan: pings many addresses at once (ranges, networks, names), once or
// again and again, e.g. to watch switches come back after a reload. The run
// lives in the backend, so the dialog can close while it keeps watching.
import { api, clipboard, errMsg, events } from "./api.js";
import { contextMenu, h, modal, store, toast } from "./ui.js";
import { parsePorts } from "./pingPorts.js";
import { attention } from "./attention.js";

const CFG_KEY = "easytty.ping";
const WATCH_KEY = "easytty.ping.watch";
const DEFAULTS = { spec: "", timeoutMs: 1000, repeat: false, intervalSec: 5, names: false, ports: "" };
const WATCH_DEFAULTS = { targets: [], timeoutMs: 1000, intervalSec: 1, names: false };
const PORT_PICKS = [["SSH", 22], ["Telnet", 23], ["HTTPS", 443], ["RDP", 3389]];
const TIMEOUTS = [500, 1000, 2000, 3000];
const WATCH_INTERVALS = [1, 2, 5];
const MAX_TOASTS = 3; // changes shown one by one while the dialog is closed
const MAX_EVENTS = 100;

let state = null; // last run as the backend reported it
let activeMode = "scan"; // "scan" or "watch" for the current/last run
let eventLog = []; // {time, target, ip, name, alive} for the current/last run
let onUpdate = null; // set while the dialog is open
let closeOpen = null; // closes an already open ping dialog
let opening = false;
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
    const sameRun = !state || u.run === state.run;
    if (state && u.run === state.run) apply(u);
    if (sameRun && u.changes?.length) {
      const now = Date.now();
      for (const c of u.changes) eventLog.unshift({ time: now, ...c });
      if (eventLog.length > MAX_EVENTS) eventLog.length = MAX_EVENTS;
    }
    onRunning(u.running);
    if (onUpdate) onUpdate(u);
    else announce(u.changes || [], u.cameUp || 0, u.wentDown || 0);
  });
}

function apply(u) {
  for (const x of u.hosts || []) state.hosts[x.index] = x;
  state = { ...state, round: u.round, running: u.running, up: u.up, down: u.down };
}

const hostLabel = (x) => (x.name || x.ip) && x.target !== (x.name || x.ip) ? `${x.target} (${x.name || x.ip})` : x.target;

/** While the dialog is closed, a repeated run reports devices that come and go. */
function announce(changes, cameUp = 0, wentDown = 0) {
  if (!changes.length) return;
  attention();
  // The list holds at most 50 hosts; the counts come complete from the backend.
  if (cameUp + wentDown > MAX_TOASTS || changes.length > MAX_TOASTS) {
    const up = cameUp || changes.filter((c) => c.alive).length;
    const down = wentDown || changes.length - up;
    toast(`Ping & Scan: ${up} wieder erreichbar, ${down} ohne Antwort.`, "info", 8000,
      [{ label: "Anzeigen", close: true, action: () => openPing() }]);
    return;
  }
  for (const c of changes) {
    toast(c.alive ? `${hostLabel(c)} antwortet wieder.` : `${hostLabel(c)} antwortet nicht mehr.`, c.alive ? "ok" : "err", 8000,
      [{ label: "Ping & Scan", close: true, action: () => openPing() }]);
  }
}

const portOf = (x, port) => x.ports?.find((p) => p.port === port)?.state || "";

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

/** The best name for a host: its session, the name that was typed, else its DNS name. */
function nameOf(x, sessions) {
  return sessionFor(x, sessions)?.name || (x.ip && x.target !== x.ip ? x.target : "") || x.name;
}

/** One host per line; with names "address<Tab>name", so it pastes into two Excel columns. */
export function copyLines(hosts, sessions, withNames) {
  return hosts.map((x) => {
    const addr = x.ip || x.target;
    const name = withNames ? nameOf(x, sessions) : "";
    return name ? `${addr}\t${name}` : addr;
  }).join("\n");
}

const fmtMs = (v) => v < 1 ? "<1" : String(Math.round(v * 10) / 10).replace(".", ",");

/** Split user input into unique non-empty targets (preserving order). */
function parseTargetList(text) {
  const out = [];
  const seen = new Set();
  for (const part of String(text || "").split(/[\s,;]+/)) {
    const t = part.trim();
    if (!t) continue;
    const key = t.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(t);
  }
  return out;
}

/** Every host with status, tab-separated with a header row. */
export function copyTable(st, sessions) {
  const repeatRun = st.config?.intervalSec > 0;
  const ports = st.config?.ports || [];
  const head = ["Adresse", "Name", "Status", "Antwort (ms)", "TTL", ...ports.map((p) => `Port ${p}`),
    ...(repeatRun ? ["Min (ms)", "Ø (ms)", "Max (ms)", "Gesendet", "Beantwortet"] : [])];
  const rows = st.hosts.map((x) => [
    x.ip || x.target, nameOf(x, sessions),
    !x.pinged ? "wartet" : x.alive ? (x.noPing ? "erreichbar (kein Ping, Port offen)" : "erreichbar") : x.status || "ohne Antwort",
    x.alive ? fmtMs(x.rttMs) : "",
    x.alive && x.ttl ? String(x.ttl) : "",
    ...ports.map((p) => portOf(x, p)),
    ...(repeatRun ? [
      x.received ? fmtMs(x.minRttMs) : "",
      x.received ? fmtMs(x.avgRttMs) : "",
      x.received ? fmtMs(x.maxRttMs) : "",
      String(x.sent), String(x.received),
    ] : []),
  ]);
  return [head, ...rows].map((r) => r.join("\t")).join("\n");
}

/**
 * Opens the ping tool (Ping-Scan & Dauerping).
 * preset:
 * - {spec, title} from a folder or subnet calc -> Ping-Scan, starts right away.
 * - {mode: "watch", targets: [...], title} from a session -> Dauerping, starts right away.
 */
export async function openPing(preset = null) {
  if (opening) return;
  if (closeOpen) {
    if (!preset?.spec && !preset?.targets?.length) return;
    closeOpen(false);
  }
  opening = true;
  let info;
  try { info = await api.PingState(); } catch (e) { opening = false; toast(errMsg(e), "err"); return; }
  opening = false;
  state = info;
  const cfg = { ...DEFAULTS, ...store.get(CFG_KEY, {}) };
  const wcfg = { ...WATCH_DEFAULTS, ...store.get(WATCH_KEY, {}) };
  const running = () => state.running;
  const sessions = hooks.sessions();
  let filter = "all";
  let mode = preset?.mode === "watch" ? "watch"
    : preset?.spec ? "scan"
    : (state.running || state.hosts.length) ? activeMode
    : "scan";

  // --- Ping-Scan inputs ---
  const spec = h("textarea", { rows: 3, spellcheck: false, class: "ping-spec",
    placeholder: "10.0.0.1-50   192.168.1.0/24   10.0.1.*   core-sw1, 10.0.2.5 …" });
  spec.value = preset?.spec ?? (activeMode === "scan" && state.hosts.length ? state.config.spec : cfg.spec);
  const timeout = h("select", {}, TIMEOUTS.map((ms) => h("option", { value: ms, selected: ms === (activeMode === "scan" && state.hosts.length ? state.config.timeoutMs : cfg.timeoutMs) }, ms < 1000 ? `${ms} ms` : `${ms / 1000} s`)));
  const repeat = h("input", { type: "checkbox", checked: activeMode === "scan" && state.hosts.length ? state.config.intervalSec > 0 : cfg.repeat });
  const interval = h("input", { type: "number", min: 1, max: 3600, value: (activeMode === "scan" && state.config?.intervalSec) || cfg.intervalSec, class: "ping-interval" });
  const names = h("input", { type: "checkbox", checked: activeMode === "scan" && state.hosts.length ? state.config.names : cfg.names });
  const portsIn = h("input", { class: "ping-ports", spellcheck: false, placeholder: "z. B. 22, 23, 443 (leer: nur Ping)",
    value: activeMode === "scan" && state.hosts.length ? (state.config.ports || []).join(", ") : cfg.ports });
  const portPicks = PORT_PICKS.map(([label, port]) => h("button", {
    class: "chip", type: "button", title: `Port ${port} dazu oder weg`,
    onclick: () => {
      const cur = parsePorts(portsIn.value).ports || [];
      portsIn.value = (cur.includes(port) ? cur.filter((p) => p !== port) : [...cur, port]).join(", ");
      markPicks();
    },
  }, `${label} ${port}`));
  const markPicks = () => {
    const cur = parsePorts(portsIn.value).ports || [];
    portPicks.forEach((b, k) => b.classList.toggle("on", cur.includes(PORT_PICKS[k][1])));
  };
  portsIn.addEventListener("input", markPicks);
  markPicks();

  // --- Dauerping inputs ---
  let watchTargets = preset?.targets?.length
    ? parseTargetList(preset.targets.join(" "))
    : parseTargetList((Array.isArray(wcfg.targets) ? wcfg.targets : []).join(" "));
  const saveWatch = () => store.set(WATCH_KEY, {
    targets: watchTargets,
    intervalSec: Math.max(1, Math.min(3600, parseInt(watchInterval.value, 10) || 1)),
    timeoutMs: +watchTimeout.value,
    names: watchNames.checked,
  });
  const watchIn = h("input", { class: "ping-watch-in", spellcheck: false,
    placeholder: "IP oder Hostname eingeben (z. B. 10.0.0.1, 8.8.8.8) – Enter zum Hinzufügen",
    value: preset?.autoStart === false ? (preset.ip || preset.first || "") : "" });
  const watchAddBtn = h("button", { class: "btn small", type: "button" }, "+ Hinzufügen");
  const watchChips = h("div", { class: "ping-watch-chips" });
  const watchInterval = h("input", { type: "number", min: 1, max: 3600,
    value: (activeMode === "watch" && state.config?.intervalSec) || wcfg.intervalSec || 1, class: "ping-interval" });
  const watchIntPicks = WATCH_INTERVALS.map((sec) => h("button", {
    class: "chip", type: "button",
    onclick: () => { watchInterval.value = sec; markWatchInt(); saveWatch(); },
  }, `${sec} s`));
  const markWatchInt = () => {
    const v = parseInt(watchInterval.value, 10);
    watchIntPicks.forEach((b, k) => b.classList.toggle("on", v === WATCH_INTERVALS[k]));
  };
  watchInterval.addEventListener("input", markWatchInt);
  markWatchInt();
  const watchTimeout = h("select", {}, TIMEOUTS.map((ms) => h("option", { value: ms, selected: ms === (activeMode === "watch" && state.hosts.length ? state.config.timeoutMs : wcfg.timeoutMs) }, ms < 1000 ? `${ms} ms` : `${ms / 1000} s`)));
  const watchNames = h("input", { type: "checkbox", checked: activeMode === "watch" && state.hosts.length ? state.config.names : wcfg.names });

  const renderWatchChips = () => {
    const dis = running();
    const chipFor = (t) => {
      const s = sessions.find((x) => x.host && x.host.toLowerCase() === t.toLowerCase());
      const rm = h("button", { class: "chip-x", type: "button", disabled: dis, title: `${t} entfernen`,
        onclick: () => { watchTargets = watchTargets.filter((x) => x !== t); saveWatch(); renderWatchChips(); } }, "×");
      return h("span", { class: "ping-wchip", title: s ? `Session „${s.name}“` : t },
        h("span", { class: "mono" }, t),
        s ? h("span", { class: "muted" }, `(${s.name})`) : null,
        rm);
    };
    const clearBtn = watchTargets.length > 1 ? h("button", {
      class: "chip", type: "button", disabled: dis, title: "Alle Adressen aus der Liste entfernen",
      onclick: () => { watchTargets = []; saveWatch(); renderWatchChips(); watchIn.focus(); },
    }, "Alle entfernen") : null;
    watchChips.replaceChildren(...(watchTargets.length
      ? [...watchTargets.map(chipFor), clearBtn]
      : [h("span", { class: "hint" }, "Noch keine IPs in der Liste – oben eingeben oder im Netz- & Port-Scan per Rechtsklick hinzufügen.")]));
  };

  const commitWatchInput = () => {
    const added = parseTargetList(watchIn.value);
    if (!added.length) return 0;
    const seen = new Set(watchTargets.map((x) => x.toLowerCase()));
    let n = 0;
    for (const t of added) {
      if (!seen.has(t.toLowerCase())) {
        seen.add(t.toLowerCase());
        watchTargets.push(t);
        n++;
      }
    }
    watchIn.value = "";
    saveWatch();
    renderWatchChips();
    return n;
  };
  watchAddBtn.addEventListener("click", () => { commitWatchInput(); watchIn.focus(); });
  watchIn.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !e.ctrlKey) {
      e.preventDefault();
      commitWatchInput();
    }
  });

  // --- Shared UI ---
  const tabScan = h("button", { class: "chip", type: "button" }, "Netz- & Port-Scan");
  const tabWatch = h("button", { class: "chip", type: "button" }, "Dauerping");
  const startBtn = h("button", { class: "btn primary" });
  const statusEl = h("div", { class: "fw-status" });
  const counts = h("div", { class: "ping-filter" });
  const list = h("div", { class: "ping-list" });
  const logBox = h("div", { class: "ping-log", hidden: true });
  const hintEl = h("div", { class: "full hint" });
  const scanSection = h("div", { class: "full grid ping-section" });
  const watchSection = h("div", { class: "full ping-watch-sec" });
  const configEls = [spec, timeout, repeat, interval, names, portsIn, ...portPicks,
    watchIn, watchAddBtn, watchInterval, ...watchIntPicks, watchTimeout, watchNames];
  let rows = []; // row elements by host index

  // Before a start: how many addresses the input stands for, or what is wrong with it.
  const preview = h("div", { class: "ping-preview hint" });
  let previewSeq = 0;
  let previewTimer = 0;
  const showPreview = async () => {
    const mine = ++previewSeq;
    const text = spec.value.trim();
    if (!text) { preview.replaceChildren(); return; }
    try {
      const n = await api.PingPreview(text);
      if (mine !== previewSeq) return;
      preview.className = "ping-preview hint";
      preview.textContent = `ergibt ${n.toLocaleString("de-DE")} Adresse${n === 1 ? "" : "n"}`;
    } catch (e) {
      if (mine !== previewSeq) return;
      preview.className = "ping-preview hint bad";
      preview.textContent = errMsg(e);
    }
  };
  spec.addEventListener("input", () => { clearTimeout(previewTimer); previewTimer = setTimeout(showPreview, 250); });
  showPreview();

  const presetPicks = [];
  if (preset?.autoStart === false) {
    if (preset.spec) {
      presetPicks.push(h("button", { class: "chip", type: "button", title: "Ganzes Netz übernehmen",
        onclick: () => { spec.value = preset.spec; showPreview(); spec.focus(); } }, `Netz ${preset.spec}`));
    }
    if (preset.ip && preset.ip !== preset.spec) {
      presetPicks.push(h("button", { class: "chip", type: "button", title: "Nur die eingegebene IP übernehmen",
        onclick: () => { spec.value = preset.ip; showPreview(); spec.focus(); } }, `Nur ${preset.ip}`));
    }
    if (preset.first && preset.first !== preset.ip) {
      presetPicks.push(h("button", { class: "chip", type: "button", title: "Erste nutzbare Host-IP übernehmen",
        onclick: () => { spec.value = preset.first; showPreview(); spec.focus(); } }, `Erste IP ${preset.first}`));
    }
  }
  const nets = [
    ...presetPicks,
    ...(info.networks || []).map((n) => h("button", {
      class: "chip", type: "button", title: `${n.interface}, dieser PC: ${n.ip}`,
      onclick: () => { spec.value = n.cidr; showPreview(); spec.focus(); },
    }, `Eigenes Netz ${n.cidr}`)),
  ];

  scanSection.replaceChildren(
    h("label", { class: "field full" }, h("span", {}, "Adressen"), spec, preview,
      nets.length ? h("div", { class: "ping-nets" }, nets) : null),
    h("div", { class: "field ping-left" },
      h("label", { class: "field" }, h("span", {}, "Wartezeit pro Ping und Port"), timeout),
      h("label", { class: "field", title: "TCP-Ports, die auf jedem Gerät geprüft werden. Auch Geräte, die Ping blocken, zählen als erreichbar, wenn ein Port offen ist." },
        h("span", {}, "Ports prüfen (TCP, höchstens 8)"), portsIn),
      h("div", { class: "ping-nets" }, portPicks)),
    h("div", { class: "field" }, h("span", {}, "Optionen"),
      h("label", { class: "check", title: "Pingt immer wieder; geht ein Gerät aus oder kommt zurück, meldet easyTTY das auch bei geschlossenem Fenster." }, repeat, "Wiederholen alle", interval, "s"),
      h("label", { class: "check", title: "Holt für erreichbare Adressen den Namen per Reverse-DNS" }, names, "Namen per DNS auflösen")));

  watchSection.replaceChildren(
    h("div", { class: "field" },
      h("span", {}, "Ziel-IPs / Hostnamen für Dauerping"),
      h("div", { class: "ping-watch-add" }, watchIn, watchAddBtn),
      watchChips),
    h("div", { class: "ping-watch-opts" },
      h("label", { class: "check" }, "Intervall", watchInterval, "s", ...watchIntPicks),
      h("label", { class: "check" }, "Wartezeit", watchTimeout),
      h("label", { class: "check", title: "Holt für erreichbare Adressen den Namen per Reverse-DNS" }, watchNames, "DNS-Namen")));

  const isWatchView = () => mode === "watch" && (activeMode === "watch" || !state.hosts.length);

  const renderLog = () => {
    const show = mode === "watch" && activeMode === "watch" && eventLog.length > 0;
    logBox.hidden = !show;
    if (!show) return;
    const copyLog = () => {
      const txt = eventLog.map((e) => `${clock(e.time)}\t${e.ip || e.target}\t${e.alive ? "wieder erreichbar" : "antwortet nicht mehr"}`).join("\n");
      clipboard.set(txt);
      toast(`${eventLog.length} Ereignisse kopiert.`);
    };
    logBox.replaceChildren(
      h("div", { class: "ping-log-head" },
        h("span", {}, `Ereignisse (${eventLog.length})`),
        h("button", { class: "btn small", type: "button", onclick: copyLog }, "Log kopieren")),
      h("div", { class: "ping-log-list" }, eventLog.map((e) => h("div", { class: "ping-log-row " + (e.alive ? "up" : "down") },
        h("span", { class: "t" }, clock(e.time)),
        h("span", { class: "dot" }),
        h("span", { class: "addr" }, hostLabel(e)),
        h("span", { class: "msg" }, e.alive ? "antwortet wieder" : "antwortet nicht mehr")))));
  };

  const renderMode = () => {
    const run = running();
    tabScan.classList.toggle("on", mode === "scan");
    tabWatch.classList.toggle("on", mode === "watch");
    tabScan.disabled = run;
    tabWatch.disabled = run;
    tabScan.title = run ? "Erst laufenden Ping stoppen" : "Netze, Bereiche und Ports scannen";
    tabWatch.title = run ? "Erst laufenden Ping stoppen" : "Bestimmte IPs dauerhaft anpingen (wie ping -t)";
    scanSection.hidden = mode !== "scan";
    watchSection.hidden = mode !== "watch";
    hintEl.textContent = mode === "watch"
      ? "Dauerping läuft wie ping -t im Hintergrund weiter, auch wenn du das Fenster schließt. Balken: grün = Antwortzeit, rot = Paketverlust. Doppelklick verbindet, Rechtsklick für mehr."
      : "Doppelklick verbindet (gespeicherte Session, sonst SSH), Rechtsklick für mehr (auch Dauerping). Ports: grün offen, durchgestrichen zu, blass keine Antwort.";
    renderWatchChips();
    renderStatus();
    renderCounts();
    buildRows();
    renderLog();
  };

  tabScan.addEventListener("click", () => { if (!running() && mode !== "scan") { mode = "scan"; renderMode(); } });
  tabWatch.addEventListener("click", () => { if (!running() && mode !== "watch") { mode = "watch"; renderMode(); watchIn.focus(); } });

  const renderStatus = () => {
    const run = running();
    configEls.forEach((el) => { el.disabled = run; });
    tabScan.disabled = run;
    tabWatch.disabled = run;
    watchChips.querySelectorAll("button").forEach((b) => { b.disabled = run; });
    startBtn.textContent = run ? "Stoppen" : (mode === "watch" ? "Dauerping starten" : "Starten");
    startBtn.classList.toggle("danger", run);
    const total = state.hosts.length;
    const open = total - state.up - state.down;
    if (!total || activeMode !== mode) {
      statusEl.replaceChildren(h("div", { class: "hint" }, mode === "watch"
        ? "Bestimmte IPs oder Hostnamen oben hinzufügen und starten. Strg+Enter startet."
        : "Adressen eintragen: einzelne IPs, Bereiche (10.0.0.1-50), Netze (10.0.0.0/24), 10.0.0.* oder Namen. Höchstens 4096 auf einmal. Strg+Enter startet."));
      return;
    }
    const parts = [`${state.up} erreichbar`, `${state.down} ohne Antwort`, open > 0 ? `${open} offen` : ""].filter(Boolean).join(" · ");
    statusEl.replaceChildren(run
      ? h("div", { class: "fw-on" }, h("b", {}, "● läuft"),
        h("span", {}, state.config.intervalSec ? `Runde ${state.round || 1}, alle ${state.config.intervalSec} s` : "eine Runde"),
        h("span", {}, parts))
      : h("div", { class: "fw-on" }, h("span", {}, `${mode === "watch" ? "Gestoppt" : "Fertig"}${state.round > 1 ? ` nach ${state.round} Runden` : ""}: ${parts}`)));
  };

  const renderCounts = () => {
    const hasData = state.hosts.length > 0 && activeMode === mode;
    const chip = (key, label, n) => h("button", { class: "chip" + (filter === key ? " on" : ""), type: "button",
      onclick: () => { filter = key; renderCounts(); rows.forEach((r, i) => showRow(r, state.hosts[i])); } }, `${label} (${n})`);
    counts.replaceChildren(
      chip("all", "Alle", hasData ? state.hosts.length : 0),
      chip("up", "Erreichbar", hasData ? state.up : 0),
      chip("down", "Ohne Antwort", hasData ? state.down : 0),
      ...(hasData ? (state.config.ports || []).map((p) => chip(`port:${p}`, `${p} offen`, state.hosts.filter((x) => portOf(x, p) === "offen").length)) : []),
      h("button", { class: "btn small", type: "button", disabled: !hasData || !state.hosts.some((x) => x.pinged),
        title: "Erreichbare, unerreichbare oder alle Adressen kopieren, auf Wunsch mit Namen",
        onclick: (e) => { const r = e.currentTarget.getBoundingClientRect(); copyMenu(r.left, r.bottom + 4); } }, "Kopieren ▾"));
  };

  const copyMenu = (mx, my) => {
    const groups = [
      ["Erreichbare", state.hosts.filter((x) => x.alive)],
      ["Ohne Antwort", state.hosts.filter((x) => x.pinged && !x.alive)],
      ...(state.config.ports || []).map((p) => [`Port ${p} offen`, state.hosts.filter((x) => portOf(x, p) === "offen")]),
      ["Alle", state.hosts],
    ];
    const put = (text, n, what) => { clipboard.set(text); toast(`${n} ${what} kopiert.`); };
    contextMenu(mx, my, [
      ...groups.flatMap(([label, list], i) => [
        ...(i ? ["-"] : []),
        { label: `${label} (${list.length}): nur Adressen`, disabled: !list.length,
          action: () => put(copyLines(list, sessions, false), list.length, "Adressen") },
        { label: `${label}: Adressen mit Namen`, disabled: !list.length,
          action: () => put(copyLines(list, sessions, true), list.length, "Adressen mit Namen") },
      ]),
      "-",
      { label: "Alle als Tabelle (für Excel)", hint: "mit Status & Statistik", action: () => put(copyTable(state, sessions), state.hosts.length, "Zeilen") },
    ]);
  };

  const showRow = (row, x) => {
    row.hidden = filter === "up" ? !x.alive : filter === "down" ? !(x.pinged && !x.alive)
      : filter.startsWith("port:") ? portOf(x, +filter.slice(5)) !== "offen" : false;
  };

  const fillWatchRow = (row, x) => {
    const s = sessionFor(x, sessions);
    const lost = x.sent - x.received;
    const lossPct = x.sent ? Math.round((lost / x.sent) * 100) : 0;
    const changed = x.pinged && state.round > 1 && x.since > state.started && Date.now() - x.since < (state.config.intervalSec + 2) * 1000;
    const hist = x.history || [];
    const scale = Math.max(x.maxRttMs || 0, 20);
    row.className = "ping-wrow " + (!x.pinged ? "wait" : x.alive ? "up" : "down") + (changed ? " changed" : "");
    row.title = x.alive ? "" : x.status || "";
    row.replaceChildren(
      h("div", { class: "wtop" },
        h("span", { class: "dot" }),
        h("span", { class: "addr", title: x.ip && x.ip !== x.target ? `${x.target} → ${x.ip}` : x.target }, x.target),
        h("span", { class: "nm", title: s ? `Session „${s.name}“${x.name ? `, DNS: ${x.name}` : ""}` : x.name },
          s ? s.name : x.target !== x.ip && x.ip ? x.ip : x.name || ""),
        h("span", { class: "rtt" }, x.alive ? `${fmtMs(x.rttMs)} ms` : x.pinged ? (x.status || "ohne Antwort") : "…"),
        h("span", { class: "wstats", title: "Minimum / Durchschnitt / Maximum" },
          x.received ? `Min ${fmtMs(x.minRttMs)} · Ø ${fmtMs(x.avgRttMs)} · Max ${fmtMs(x.maxRttMs)} ms` : ""),
        h("span", { class: "loss" + (lost > 0 ? " has-loss" : ""), title: `${x.received} von ${x.sent} beantwortet (${lost} verloren)` },
          x.sent ? `${lossPct} % (${x.received}/${x.sent})` : ""),
        h("span", { class: "since", title: "Status unverändert seit" }, x.since ? `seit ${clock(x.since)}` : "")),
      h("div", { class: "whist", title: hist.length ? `Letzte ${hist.length} Pings (grün = Antwort, rot = Verlust)` : "Wartet auf erste Antwort…" },
        hist.map((v) => {
          if (v < 0) return h("span", { class: "wbar lost", title: "Zeitüberschreitung / Verlust" });
          const pct = Math.max(18, Math.min(100, Math.round((v / scale) * 100)));
          const bar = h("span", { class: "wbar ok", title: `${fmtMs(v)} ms` });
          bar.style.height = `${pct}%`;
          return bar;
        })));
    showRow(row, x);
  };

  const fillRow = (row, x) => {
    if (isWatchView()) { fillWatchRow(row, x); return; }
    const s = sessionFor(x, sessions);
    const repeatRun = state.config.intervalSec > 0;
    const lost = x.sent - x.received;
    const changed = x.pinged && state.round > 1 && x.since > state.started && Date.now() - x.since < (state.config.intervalSec + 2) * 1000;
    const ports = state.config.ports || [];
    row.className = "ping-row " + (!x.pinged ? "wait" : x.alive ? "up" : "down") + (changed ? " changed" : "") + (ports.length ? " with-ports" : "");
    row.title = x.alive ? "" : x.status || "";
    row.replaceChildren(
      h("span", { class: "dot" }),
      h("span", { class: "addr", title: x.ip && x.ip !== x.target ? `${x.target} → ${x.ip}` : x.target }, x.target),
      h("span", { class: "nm", title: s ? `Session „${s.name}“${x.name ? `, DNS: ${x.name}` : ""}` : x.name },
        s ? s.name : x.target !== x.ip && x.ip ? x.ip : x.name || ""),
      h("span", { class: "rtt", title: x.noPing ? "Antwortet nicht auf Ping, aber ein Port ist offen (Zeit: TCP-Verbindung)" : "" },
        x.alive ? (x.rttMs < 1 ? "<1 ms" : `${Math.round(x.rttMs)} ms`) + (x.noPing ? " (kein Ping)" : "") : x.pinged ? x.status : "…"),
      h("span", { class: "ttl", title: ttlHint(x.ttl) }, x.alive && x.ttl ? `TTL ${x.ttl}` : ""),
      ports.length ? h("span", { class: "pports" }, ports.map((p) => {
        const st = portOf(x, p);
        return h("span", { class: "pp " + (st === "offen" ? "open" : st === "zu" ? "closed" : st ? "silent" : "wait"),
          title: `Port ${p}: ${st || "…"}` }, String(p));
      })) : null,
      h("span", { class: "loss", title: repeatRun ? `${x.received} von ${x.sent} beantwortet` : "" },
        repeatRun && x.sent ? `${Math.round((lost / x.sent) * 100)} % Verlust` : ""),
      h("span", { class: "since", title: "Status unverändert seit" }, repeatRun && x.since ? `seit ${clock(x.since)}` : ""));
    showRow(row, x);
  };

  const buildRows = () => {
    if (!state.hosts.length || activeMode !== mode) {
      rows = [];
      list.replaceChildren(h("div", { class: "sftp-msg" }, mode === "watch"
        ? "Noch kein Dauerping gestartet."
        : "Noch nichts gepingt."));
      return;
    }
    rows = state.hosts.map((x) => {
      const row = h("div", { class: isWatchView() ? "ping-wrow" : "ping-row" });
      row.addEventListener("dblclick", () => openHost(x.index));
      row.addEventListener("contextmenu", (e) => { e.preventDefault(); hostMenu(x.index, e.clientX, e.clientY); });
      fillRow(row, x);
      return row;
    });
    list.replaceChildren(...rows);
  };

  let close;
  const openHost = (i) => {
    const x = state.hosts[i];
    const s = sessionFor(x, sessions);
    close?.(true);
    if (s) hooks.connect(s); else hooks.quick(x.ip || x.target);
  };

  const startWatchFor = async (addr) => {
    if (running()) await api.PingStop().catch(() => {});
    state = { ...state, running: false };
    mode = "watch";
    watchTargets = [addr];
    saveWatch();
    renderMode();
    toggle();
  };

  const addWatchTarget = (addr) => {
    if (!watchTargets.some((t) => t.toLowerCase() === addr.toLowerCase())) {
      watchTargets.push(addr);
      saveWatch();
      renderWatchChips();
      toast(`${addr} zur Dauerping-Liste hinzugefügt.`, "ok");
    } else {
      toast(`${addr} ist schon in der Dauerping-Liste.`);
    }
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
      ...(mode === "scan" ? [
        "-",
        { label: `Dauerping auf ${addr} starten`, action: () => startWatchFor(addr) },
        { label: "Zur Dauerping-Liste hinzufügen", action: () => addWatchTarget(addr) },
      ] : []),
      "-",
      { label: "Adresse kopieren", action: () => { clipboard.set(addr); toast("Kopiert"); } },
      ...(x.name ? [{ label: "Namen kopieren", action: () => { clipboard.set(x.name); toast("Kopiert"); } }] : []),
    ]);
  };

  const toggle = async () => {
    if (startBtn.disabled) return;
    startBtn.disabled = true;
    try {
      if (running()) {
        await api.PingStop();
      } else if (mode === "watch") {
        commitWatchInput();
        if (!watchTargets.length) throw "Mindestens eine IP oder einen Hostnamen hinzufügen.";
        const sec = Math.max(1, Math.min(3600, parseInt(watchInterval.value, 10) || 1));
        watchInterval.value = sec;
        markWatchInt();
        saveWatch();
        const nextState = await api.PingStart({ spec: watchTargets.join("\n"), timeoutMs: +watchTimeout.value, intervalSec: sec, names: watchNames.checked, ports: [] });
        activeMode = "watch";
        eventLog = [];
        filter = "all";
        state = nextState;
        onRunning(true);
        buildRows();
        renderLog();
      } else {
        const pp = parsePorts(portsIn.value);
        if (pp.error) throw pp.error;
        const next = { spec: spec.value.trim(), timeoutMs: +timeout.value, repeat: repeat.checked,
          intervalSec: Math.max(1, Math.min(3600, parseInt(interval.value, 10) || 5)), names: names.checked, ports: portsIn.value.trim() };
        store.set(CFG_KEY, next);
        interval.value = next.intervalSec;
        const nextState = await api.PingStart({ spec: next.spec, timeoutMs: next.timeoutMs, intervalSec: next.repeat ? next.intervalSec : 0, names: next.names, ports: pp.ports });
        activeMode = "scan";
        eventLog = [];
        filter = "all";
        state = nextState;
        onRunning(true);
        buildRows();
        renderLog();
      }
    } catch (e) { toast(errMsg(e), "err", 9000); }
    startBtn.disabled = false;
    renderStatus();
    renderCounts();
  };

  startBtn.addEventListener("click", toggle);
  onUpdate = (u) => {
    if (u.run !== state.run) return;
    if (activeMode === mode) {
      for (const x of u.hosts || []) if (rows[x.index]) fillRow(rows[x.index], x);
      if (u.roundDone) rows.forEach((r, i) => fillRow(r, state.hosts[i])); // let "changed" marks fade
      if (u.changes?.length) renderLog();
    }
    renderStatus();
    renderCounts();
  };
  renderMode();
  if (preset?.autoStart !== false && ((preset?.spec && spec.value.trim()) || (preset?.mode === "watch" && watchTargets.length))) {
    if (running()) await api.PingStop().catch(() => {});
    state = { ...state, running: false };
    toggle();
  }

  await modal((c) => {
    close = c;
    closeOpen = c;
    return {
      head: preset?.title ? `${mode === "watch" ? "Dauerping" : "Netz- & Port-Scan"} – ${preset.title}` : "Ping & Scan",
      wide: true,
      onKey: (e) => { if (e.key === "Enter" && e.ctrlKey && !running()) { e.preventDefault(); toggle(); } },
      body: h("div", { class: "grid ping" },
        h("div", { class: "full ping-modes" }, tabScan, tabWatch),
        scanSection,
        watchSection,
        h("div", { class: "full fw-bar" }, statusEl, startBtn),
        h("div", { class: "full ping-head" }, counts),
        h("div", { class: "full" }, list),
        h("div", { class: "full" }, logBox),
        hintEl),
      foot: [h("button", { class: "btn", onclick: () => c(false) }, "Schließen")],
    };
  });
  if (closeOpen === close) closeOpen = null;
  onUpdate = null;
}

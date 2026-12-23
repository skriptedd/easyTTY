// Generic UI helpers: element builder, modals, context menus, toasts.
import { tr } from "./i18n.js";

const TR_ATTRS = new Set(["title", "placeholder", "aria-label"]);

export function h(tag, attrs = {}, ...children) {
  const el = document.createElement(tag);
  const noI18n = !!attrs["data-no-i18n"];
  for (const [k, v] of Object.entries(attrs)) {
    if (v === undefined || v === null || v === false) continue;
    if (k === "class") el.className = v;
    else if (k === "style" && typeof v === "object") Object.assign(el.style, v);
    else if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "value") el.value = v;
    else if (k === "checked") el.checked = !!v;
    else el.setAttribute(k, v === true ? "" : (!noI18n && TR_ATTRS.has(k) && typeof v === "string" ? tr(v) : v));
  }
  for (const c of children.flat(Infinity)) {
    if (c === null || c === undefined || c === false) continue;
    el.append(c instanceof Node ? c : document.createTextNode(!noI18n && typeof c === "string" ? tr(c) : String(c)));
  }
  return el;
}

const SVG_NS = "http://www.w3.org/2000/svg";

// Line icons (24×24 grid, stroke = currentColor) – crisper than unicode glyphs.
const ICONS = {
  refresh: ["M20 11a8 8 0 1 0-2.3 5.7", "M20 4v7h-7"],
  sidebar: ["M4 5h16v14H4z", "M9 5v14"],
  tasks: ["M9 6h11", "M9 12h11", "M9 18h11", "M4 5.5l1 1 2-2", "M4 11.5l1 1 2-2", "M4 17.5l1 1 2-2"],
  firmware: ["M4 4h16v6H4z", "M4 14h16v6H4z", "M8 7h.01", "M8 17h.01", "M15 7h2", "M15 17h2"],
  monitor: ["M3 4h18v12H3z", "M8 20h8", "M12 16v4"],
  collapse: ["M7 4l5 5 5-5", "M7 20l5-5 5 5", "M4 12h16"],
  tag: ["M3 12V4h8l10 10-8 8z", "M7.5 7.5h.01"],
  // Device types (settings: "Gerätetypen"): crisp, rounded network silhouettes.
  "dev-switch": ["M3 7a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z", "M7 10h10", "M14.5 7.5L17 10l-2.5 2.5", "M17 14H7", "M9.5 11.5L7 14l2.5 2.5"],
  "dev-router": ["M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18z", "M8 12h8", "M14 10l2 2-2 2", "M12 6.5v4", "M10.5 8L12 6.5 13.5 8", "M12 17.5v-4", "M10.5 16l1.5 1.5 1.5-1.5"],
  "dev-firewall": ["M12 3l7 3v5c0 4.5-3 8.2-7 10-4-1.8-7-5.5-7-10V6l7-3z", "M8.5 10.5h7", "M8.5 14h7", "M12 7v7"],
  "dev-console": ["M3 6a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z", "M7.5 10l2.5 2-2.5 2", "M12.5 14h4"],
  "dev-ap": ["M12 18.5h.01", "M9.2 15.6a4 4 0 0 1 5.6 0", "M6.5 12.8a7.8 7.8 0 0 1 11 0", "M3.8 10a11.6 11.6 0 0 1 16.4 0"],
  "dev-server": ["M3 5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z", "M3 15a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z", "M7 7h.01", "M7 17h.01", "M13 7h4", "M13 17h4"],
  "dev-pc": ["M3 5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z", "M8 20h8", "M12 16v4"],
  "dev-printer": ["M7 8V4h10v4", "M5 8h14a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2h-2", "M7 17H5a2 2 0 0 1-2-2v-5", "M7 14h10v6H7z"],
  "dev-device": ["M8 6h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2z", "M10 3v3", "M14 3v3", "M10 18v3", "M14 18v3", "M3 10h3", "M3 14h3", "M18 10h3", "M18 14h3"],
  "folder-open": ["M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v1H6l-3 9V7z", "M3 19l2.5-9h16l-2.5 9H3z"],
  layers: ["M12 3L3 8l9 5 9-5-9-5z", "M3 12.5l9 5 9-5", "M3 17l9 5 9-5"],
  serial: ["M7 7h10v4a5 5 0 0 1-10 0V7z", "M9 3v4", "M15 3v4", "M12 16v5"],
  search: ["M10.5 17a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13z", "M20 20l-4.8-4.8"],
  "zoom-in": ["M9 6l6 6-6 6"],
  "zoom-out": ["M15 6l-6 6 6 6"],
  subnet: ["M4 4h7v7H4z", "M13 4h7v7h-7z", "M4 13h7v7H4z", "M13 13h7v7h-7z"],
  ping: ["M12 12h.01", "M8.5 15.5a5 5 0 0 1 0-7", "M15.5 8.5a5 5 0 0 1 0 7", "M5.6 18.4a9 9 0 0 1 0-12.8", "M18.4 5.6a9 9 0 0 1 0 12.8"],
  // A packet trace: a pulse on a line.
  capture: ["M3 12h4l2-5 3 10 3-8 2 3h4"],
  // A line held low for a while: what a break is on the wire.
  break: ["M2 8h5v8h10V8h5"],
  settings: ["M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z", "M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.01a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.01a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"],
  save: ["M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z", "M17 21v-8H7v8", "M7 3v5h8"],
  folder: ["M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"],
  status: ["M4 19h16", "M7 16v-5", "M12 16V7", "M17 16v-8"],
  snippets: ["M13 2L4 14h7l-1 8 9-12h-7z"],
  log: ["M6 3h9l5 5v13a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1z", "M14 3v5h5", "M9 13h6", "M9 17h6"],
  terminal: ["M4 17l6-6-6-6", "M12 19h8"],
  play: ["M6 4l14 8-14 8z"],
  edit: ["M12 20h9", "M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"],
  trash: ["M3 6h18", "M8 6V4h8v2", "M6 6l1 14h10l1-14"],
};

/** <svg> icon that follows the text colour and size of its button. */
export function icon(name) {
  const svg = document.createElementNS(SVG_NS, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("class", "ico-svg");
  svg.setAttribute("data-icon", name);
  svg.setAttribute("aria-hidden", "true");
  for (const d of ICONS[name] || ICONS["dev-device"]) {
    const p = document.createElementNS(SVG_NS, "path");
    p.setAttribute("d", d);
    svg.append(p);
  }
  return svg;
}

const layer = () => document.getElementById("layer");

// Native windows (RDP) would cover dialogs and menus; they hide while one is open.
let modals = 0;
let menuShown = false;
let dragActive = false;
export const overlayOpen = () => modals > 0 || menuShown || dragActive;
const overlayChanged = () => dispatchEvent(new Event("easytty:overlay"));

/** A native window would swallow an HTML drag, so it steps aside during one too. */
export function setDragActive(on) {
  if (on === dragActive) return;
  dragActive = on;
  overlayChanged();
}

/**
 * Opens a modal. build(close) returns {head, body, foot, wide, danger, onKey}.
 * Returns a promise resolved with the value passed to close().
 */
export function modal(build) {
  return new Promise((resolve) => {
    let done = false;
    const prevFocus = document.activeElement;
    const close = (value) => {
      if (done) return;
      done = true;
      back.remove();
      modals--;
      overlayChanged();
      document.removeEventListener("keydown", onKey, true);
      if (prevFocus && prevFocus.focus) prevFocus.focus();
      resolve(value);
    };
    const spec = build(close);
    const box = h("div", { class: "modal" + (spec.wide ? " wide" : "") },
      h("div", { class: "modal-head" + (spec.danger ? " danger" : "") },
        h("span", {}, spec.head), closeX("Schließen (Esc)", () => close(undefined))),
      h("div", { class: "modal-body" }, spec.body),
      spec.foot ? h("div", { class: "modal-foot" }, spec.foot) : null,
    );
    const back = h("div", { class: "backdrop" }, box);
    back.addEventListener("mousedown", (e) => { if (e.target === back && !spec.sticky) close(undefined); });
    const onKey = (e) => {
      if (back !== layer().lastElementChild) return; // only the top-most modal reacts
      // Keys belong to the dialog: none may reach a terminal or the tree behind
      // it. Focus on the page itself (after a click on dialog text), a menu or a
      // message stays usable: Esc, Ctrl+C and their buttons must still work.
      const free = e.target === document.body || e.target === document.documentElement || e.target.closest?.(".menu, .toasts");
      if (!box.contains(e.target) && !free) {
        e.preventDefault(); e.stopPropagation();
        focusables(box)[0]?.focus();
        return;
      }
      if (e.key === "Tab") { trapTab(e, box); return; }
      if (e.key === "Escape" && e.target?.type === "search" && e.target.value) {
        // Esc in a filled search box clears it instead of throwing the dialog away.
        e.preventDefault(); e.stopPropagation();
        e.target.value = ""; e.target.dispatchEvent(new Event("input"));
      } else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(undefined); }
      else if (spec.onKey) spec.onKey(e);
    };
    document.addEventListener("keydown", onKey, true);
    layer().append(back);
    modals++;
    overlayChanged();
    const first = box.querySelector("[autofocus]") || box.querySelector("input, select, textarea, button.primary");
    if (first) setTimeout(() => first.focus(), 0);
  });
}

const FOCUSABLE = "input:not([disabled]), select:not([disabled]), textarea:not([disabled]), button:not([disabled]), [href], [tabindex]:not([tabindex='-1'])";

/** Visible elements Tab can reach inside el. */
function focusables(el) {
  return [...el.querySelectorAll(FOCUSABLE)].filter((x) => x.offsetParent !== null);
}

/** Tab and Shift+Tab go round inside the dialog instead of leaving it. */
function trapTab(e, box) {
  const list = focusables(box);
  if (!list.length) { e.preventDefault(); return; }
  const first = list[0];
  const last = list[list.length - 1];
  if (!box.contains(document.activeElement)) { e.preventDefault(); (e.shiftKey ? last : first).focus(); return; }
  if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
  else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
}

export function confirmDialog({ title, message, ok = "OK", danger = false }) {
  return modal((close) => ({
    head: title,
    danger,
    body: h("p", {}, message),
    foot: [
      h("button", { class: "btn", onclick: () => close(false) }, "Abbrechen"),
      h("button", { class: "btn primary" + (danger ? " danger" : ""), onclick: () => close(true) }, ok),
    ],
    onKey: (e) => {
      if (e.key !== "Enter" || (e.target.tagName === "BUTTON" && !e.target.classList.contains("primary"))) return;
      e.preventDefault();
      close(true);
    },
  })).then((v) => !!v);
}

export function inputDialog({ title, label, value = "", ok = "OK" }) {
  const input = h("input", { value, autofocus: true, spellcheck: "false" });
  return modal((close) => ({
    head: title,
    body: h("label", { class: "field" }, h("span", {}, label), input),
    foot: [
      h("button", { class: "btn", onclick: () => close(null) }, "Abbrechen"),
      h("button", { class: "btn primary", onclick: () => close(input.value) }, ok),
    ],
    onKey: (e) => { if (e.key === "Enter") { e.preventDefault(); close(input.value); } },
  })).then((v) => (v === undefined ? null : v));
}

let openMenu = null;
export function closeMenu() {
  if (openMenu) { openMenu.remove(); openMenu = null; }
  if (menuShown) { menuShown = false; overlayChanged(); }
}

/** items: [{label, action, hint, danger, disabled} | "-"]. Returns the menu element. */
export function contextMenu(x, y, items) {
  closeMenu();
  const menu = h("div", { class: "menu" },
    items.map((it) => it === "-" ? h("hr") : h("button", {
      class: it.danger ? "danger" : "",
      disabled: it.disabled,
      onclick: () => { closeMenu(); it.action(); },
    }, h("span", {}, it.label), it.hint ? h("span", { class: "k" }, it.hint) : null)),
  );
  document.body.append(menu);
  const r = menu.getBoundingClientRect();
  menu.style.left = Math.min(x, innerWidth - r.width - 4) + "px";
  menu.style.top = Math.min(y, innerHeight - r.height - 4) + "px";
  openMenu = menu;
  menuShown = true;
  overlayChanged();
  return menu;
}
addEventListener("mousedown", (e) => { if (openMenu && !openMenu.contains(e.target)) closeMenu(); }, true);
addEventListener("keydown", (e) => { if (e.key === "Escape") closeMenu(); }, true);
addEventListener("blur", closeMenu);

/** The small ✕ at the top right of floating bars, cards and messages. */
export function closeX(title, onclick) {
  return h("button", { class: "mini-x", type: "button", title, "aria-label": title, onclick }, "✕");
}

let toastBox = null;
/**
 * actions: optional [{label, action, close}] shown as small buttons under the
 * message; close: true also removes the message.
 */
export function toast(message, kind = "info", ms = 3800, actions = []) {
  if (!toastBox) { toastBox = h("div", { class: "toasts" }); document.body.append(toastBox); }
  const button = (a) => h("button", { class: "btn small", type: "button",
    onclick: () => { if (a.close) t.remove(); a.action?.(); } }, a.label);
  const t = h("div", { class: "toast " + kind }, h("span", {}, message),
    actions.length ? h("div", { class: "toast-actions" }, actions.map(button)) : null,
    closeX("Meldung schließen", () => t.remove()));
  toastBox.append(t);
  setTimeout(() => t.remove(), ms);
}

/** Makes a vertical splitter resize `target` horizontally. sign=-1 if target is right of the splitter. */
export function makeSplitter(splitter, target, { sign = 1, min = 160, max = 900, onEnd, storageKey } = {}) {
  if (storageKey) {
    try { const w = localStorage.getItem(storageKey); if (w) target.style.width = w + "px"; } catch { /* storage unavailable */ }
  }
  splitter.addEventListener("mousedown", (e) => {
    e.preventDefault();
    const startX = e.clientX;
    const startW = target.getBoundingClientRect().width;
    splitter.classList.add("drag");
    const move = (ev) => {
      const w = Math.max(min, Math.min(max, startW + sign * (ev.clientX - startX)));
      target.style.width = w + "px";
    };
    const up = () => {
      splitter.classList.remove("drag");
      removeEventListener("mousemove", move);
      removeEventListener("mouseup", up);
      if (storageKey) {
        try { localStorage.setItem(storageKey, String(Math.round(target.getBoundingClientRect().width))); } catch { /* ignore */ }
      }
      if (onEnd) onEnd();
    };
    addEventListener("mousemove", move);
    addEventListener("mouseup", up);
  });
}

export function fmtSize(n) {
  if (n < 1024) return n + " B";
  const u = ["KB", "MB", "GB", "TB"];
  let i = -1;
  do { n /= 1024; i++; } while (n >= 1024 && i < u.length - 1);
  return n.toFixed(n < 10 ? 1 : 0) + " " + u[i];
}

export function fmtDate(ms) {
  if (!ms) return "";
  const d = new Date(ms);
  const p = (x) => String(x).padStart(2, "0");
  return `${p(d.getDate())}.${p(d.getMonth() + 1)}.${String(d.getFullYear()).slice(2)} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

export const store = {
  get(key, fallback) {
    try { const v = localStorage.getItem(key); return v === null ? fallback : (JSON.parse(v) ?? fallback); } catch { return fallback; }
  },
  set(key, value) {
    try { localStorage.setItem(key, JSON.stringify(value)); } catch { /* ignore */ }
  },
};

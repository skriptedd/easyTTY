// Session tree in the sidebar: folders, filtering, drag & drop, context menus.
import { sessionHow } from "./sessionInfo.js";
import { defaultsSummary } from "./folderDefaults.js";
import { PROTOCOL_GROUPS, allGroups, groupLabel, resolve } from "./groups.js";
import { guardedTagOf, tagDefOf } from "./tags.js";
import { h, icon, store } from "./ui.js";

export const DRAG_TYPE = "application/x-easytty";
const EXPANDED_KEY = "easytty.expanded";
const RECENT_COUNT = 5;

const INDENT = 16; // px per level
const TWISTY_MID = 12; // centre of a level-0 twisty (padding 6 + half its 12 px)

/** Padding plus one thin guide line per level, under each parent's twisty. */
function indent(depth) {
  const style = { paddingLeft: 6 + depth * INDENT + "px" };
  if (depth > 0) {
    style.backgroundImage = `repeating-linear-gradient(to right, var(--guide) 0 1px, transparent 1px ${INDENT}px)`;
    style.backgroundPosition = `${TWISTY_MID}px 0`;
    style.backgroundSize = `${(depth - 1) * INDENT + 1}px 100%`;
    style.backgroundRepeat = "no-repeat";
  }
  return style;
}

const ROOT_CLOSED_KEY = "easytty.rootClosed";
const RECENT_CLOSED_KEY = "easytty.recentClosed";
const VIEW_KEY = "easytty.treeView"; // "folders" | "groups"
const GROUP_PREFIX = "grp:"; // expanded-state key of a group node
const TAGS_KEY = "easytty.treeTags";
const FOCUS_KEY = "easytty.treeFocus"; // folder the tree is zoomed into ("" = all)
const ROW = 26; // px, matches .node height in style.css (sticky folder heads stack by it)
const CRUMBS = 32; // px, height of the path bar while zoomed in

export class SessionTree {
  /**
   * @param {HTMLElement} el
   * @param {object} handlers {connect(s), menuSession(s,x,y), menuFolder(f,x,y), menuRoot(x,y),
   *   dropSessions(ids, folderId, copy), moveFolder(id, parentId), edit(s), remove(item),
   *   dropOnGroup(ids, groupId)}
   */
  constructor(el, filterInput, handlers) {
    this.el = el;
    this.filterInput = filterInput;
    this.handlers = handlers;
    this.data = { folders: [], sessions: [] };
    const saved = store.get(EXPANDED_KEY, []);
    this.expanded = new Set(Array.isArray(saved) ? saved : []);
    this.rootClosed = store.get(ROOT_CLOSED_KEY) === true;
    this.recentClosed = store.get(RECENT_CLOSED_KEY) === true;
    this.selected = null; // {type, id}
    this.marked = new Set(); // extra sessions marked with Ctrl/Shift+click (multi-select)
    this.live = new Map(); // session id -> open tab accent colour
    this.filter = "";
    const tags = store.get(TAGS_KEY, []);
    this.tags = new Set(Array.isArray(tags) ? tags.filter((t) => typeof t === "string") : []); // active tag chips (all must match)
    this.tagBar = el.parentElement?.querySelector(".tree-tags") || null;
    this.view = store.get(VIEW_KEY) === "groups" ? "groups" : "folders";
    const focus = store.get(FOCUS_KEY, "");
    this.focusId = typeof focus === "string" ? focus : "";
    filterInput.addEventListener("input", () => { this.filter = filterInput.value.trim().toLowerCase(); this.render(); });
    filterInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") { const first = this.visibleSessions()[0]; if (first) this.open(e, [first]); }
      if (e.key === "Escape") { filterInput.value = ""; this.filter = ""; this.render(); }
      if (e.key === "ArrowDown") { e.preventDefault(); this.el.focus(); this.moveSelection(1); }
    });
    el.addEventListener("keydown", (e) => this.onKey(e));
    // The mouse's back button goes one level up, like in Explorer.
    el.addEventListener("mouseup", (e) => { if (e.button === 3 && this.focusUp()) e.preventDefault(); });
    el.addEventListener("animationend", () => el.classList.remove("zoom-in", "zoom-out"));
    el.addEventListener("contextmenu", (e) => {
      if (e.target === el || e.target.classList.contains("tree-empty")) { e.preventDefault(); handlers.menuRoot(e.clientX, e.clientY); }
    });
    this.bindRootDrop();
  }

  set(data) {
    this.data = { folders: data.folders || [], sessions: data.sessions || [] };
    for (const id of this.marked) if (!this.session(id)) this.marked.delete(id); // deleted meanwhile
    this.render();
  }

  setLive(liveMap) {
    const next = liveMap instanceof Map ? liveMap : new Map([...liveMap].map((id) => [id, ""]));
    if (this.live && next.size === this.live.size && [...next].every(([id, c]) => this.live.get(id) === c)) return; // a drag in progress survives
    this.live = next;
    this.render();
  }

  session(id) { return this.data.sessions.find((s) => s.id === id); }
  folder(id) { return this.data.folders.find((f) => f.id === id); }

  recent() {
    return this.data.sessions.filter((s) => s.lastUsed).sort((a, b) => b.lastUsed - a.lastUsed).slice(0, RECENT_COUNT);
  }

  matches(s) {
    const own = new Set((s.tags || []).map((t) => t.toLowerCase()));
    if ([...this.tags].some((t) => !own.has(t))) return false;
    if (!this.filter) return true;
    // "#pro" looks only at tags; plain text at everything, tags included.
    if (this.filter.startsWith("#")) return [...own].some((t) => t.startsWith(this.filter.slice(1)));
    return [s.name, s.host, s.user, s.serialPort, s.notes, resolve(s).type?.name, ...own].some((v) => (v || "").toLowerCase().includes(this.filter));
  }

  /** Text filter or tag chips active: folders open to show every match. */
  get filtering() { return !!this.filter || this.tags.size > 0; }

  /** All tags in use, most used first, with their counts. */
  allTags() {
    const n = new Map();
    const spelling = new Map();
    for (const s of this.data.sessions) {
      for (const t of s.tags || []) {
        const k = t.toLowerCase();
        n.set(k, (n.get(k) || 0) + 1);
        if (!spelling.has(k)) spelling.set(k, t);
      }
    }
    return [...n].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0], "de")).map(([k, c]) => ({ key: k, label: spelling.get(k), count: c }));
  }

  /** Chips above the tree: a click shows only sessions with that tag (several: all of them). */
  renderTags() {
    if (!this.tagBar) return;
    const all = this.allTags();
    for (const t of [...this.tags]) if (!all.some((x) => x.key === t)) this.tags.delete(t); // tag gone meanwhile
    this.tagBar.hidden = !all.length;
    this.tagBar.replaceChildren(...all.map((t) => {
      const def = tagDefOf(t.label);
      const dot = def ? h("span", { class: "tag-dot", style: { background: def.color } }) : null;
      return h("button", {
        type: "button", class: "tag-chip" + (this.tags.has(t.key) ? " on" : ""),
        title: this.tags.has(t.key) ? "Filter aufheben" : `Nur Sessions mit #${t.label} (${t.count})`,
        onclick: () => {
          if (this.tags.has(t.key)) this.tags.delete(t.key); else this.tags.add(t.key);
          store.set(TAGS_KEY, [...this.tags]);
          this.render();
        },
      }, dot, "#" + t.label, h("span", { class: "n" }, String(t.count)));
    }),
    ...(this.tags.size ? [h("button", {
      type: "button", class: "tag-chip clear", title: "Alle Tag-Filter aufheben",
      onclick: () => { this.tags.clear(); store.set(TAGS_KEY, []); this.render(); },
    }, "✕")] : [])); // replaceChildren would print a null
  }

  visibleSessions() {
    return [...this.el.querySelectorAll(".node[data-type=session]")].map((n) => this.session(n.dataset.id)).filter(Boolean);
  }

  saveExpanded() { store.set(EXPANDED_KEY, [...this.expanded]); }

  toggle(id, open) {
    const isOpen = open ?? !this.expanded.has(id);
    if (isOpen) this.expanded.add(id); else this.expanded.delete(id);
    this.saveExpanded();
    this.render();
  }

  /** "Ordner" or "Gerätetypen" as the tree's top level. */
  setView(view) {
    this.view = view === "groups" ? "groups" : "folders";
    store.set(VIEW_KEY, this.view);
    this.render();
  }

  /** Zooms into a folder: only its content shows, a path bar leads back ("" = all). */
  setFocus(id) {
    const from = this.focusId;
    this.focusId = id && this.folder(id) ? id : "";
    // Deeper slides in from the right, back up from the left.
    const dir = this.focusId === from ? "" : this.pathTo(this.focusId).some((f) => f.id === from) || !from ? "in" : "out";
    store.set(FOCUS_KEY, this.focusId);
    if (this.focusId) { this.expanded.add(this.focusId); this.saveExpanded(); }
    // The zoomed folder has no row of its own: F2, Entf or arrows must not act on it unseen.
    if (this.selected?.type === "folder" && this.selected.id === this.focusId) this.selected = null;
    // Coming back up, the folder we were in stays marked: one Enter goes back in.
    if (dir === "out" && from && this.folder(from)) this.selected = { type: "folder", id: from };
    this.render();
    this.el.scrollTop = 0;
    if (dir === "out") this.el.querySelector(".node.selected")?.scrollIntoView({ block: "nearest" });
    if (dir) {
      this.el.classList.remove("zoom-in", "zoom-out");
      void this.el.offsetWidth; // restart the animation on quick repeats
      this.el.classList.add("zoom-" + dir);
    }
  }

  /** One level up (Rücktaste, the mouse's back button, ‹ in the path bar). */
  focusUp() {
    if (!this.focusId || this.view !== "folders") return false;
    this.setFocus(this.folder(this.focusId)?.parentId || "");
    return true;
  }

  /** The folders from the top down to id. */
  pathTo(id) {
    const out = [];
    for (let f = this.folder(id), n = 0; f && n < 50; f = this.folder(f.parentId), n++) out.unshift(f);
    return out;
  }

  /** Path bar while zoomed in: "Alle › Rechenzentrum › Halle 3", each part a way back. */
  crumbs(count) {
    const part = (label, id, last) => {
      const b = h("button", {
        type: "button", class: "crumb" + (last ? " here" : ""),
        title: last ? "Hier bist du" : id ? `Zu „${label}“` : "Alle Sessions zeigen (Rücktaste geht eine Ebene hoch)",
        onclick: () => { if (!last) this.setFocus(id); },
      }, label);
      this.bindDrop(b, id); // dropping on a part moves into that folder
      return b;
    };
    const path = this.pathTo(this.focusId);
    const up = h("button", {
      type: "button", class: "crumb up", title: "Eine Ebene hoch (Rücktaste, Maus-Zurück)",
      onclick: () => this.focusUp(),
    }, icon("zoom-out"));
    const parts = [up, part("Alle", "", false)];
    path.forEach((f, i) => parts.push(h("span", { class: "sep" }, "›"), part(f.name, f.id, i === path.length - 1)));
    return h("div", { class: "crumbs", style: { height: CRUMBS + "px" } }, ...parts,
      h("span", { class: "count", title: "Sessions in diesem Ordner, mit Unterordnern" }, String(count)));
  }

  /** Whether anything below the root is open (decides what the button does). */
  anyExpanded() {
    const ids = this.view === "groups" ? allGroups().map((g) => GROUP_PREFIX + g.id) : this.data.folders.map((f) => f.id);
    return ids.some((id) => this.expanded.has(id));
  }

  /** Closes every folder (or group) – or, when all are closed, opens them all. */
  toggleAll() {
    const ids = this.view === "groups" ? allGroups().map((g) => GROUP_PREFIX + g.id) : this.data.folders.map((f) => f.id);
    const open = !this.anyExpanded();
    for (const id of ids) if (open) this.expanded.add(id); else this.expanded.delete(id);
    this.saveExpanded();
    this.render();
  }

  render() {
    this.renderTags();
    this.onRender?.();
    const { folders, sessions } = this.data;
    const kidsF = new Map();
    const kidsS = new Map();
    for (const f of folders) (kidsF.get(f.parentId) || kidsF.set(f.parentId, []).get(f.parentId)).push(f);
    for (const s of sessions) (kidsS.get(s.folderId) || kidsS.set(s.folderId, []).get(s.folderId)).push(s);
    const byName = (a, b) => a.name.localeCompare(b.name, "de", { numeric: true });

    // With a filter, a folder is shown if it contains a match somewhere below.
    const hasMatch = new Map();
    const check = (fid) => {
      if (hasMatch.has(fid)) return hasMatch.get(fid);
      const r = (kidsS.get(fid) || []).some((s) => this.matches(s)) || (kidsF.get(fid) || []).some((f) => check(f.id));
      hasMatch.set(fid, r);
      return r;
    };

    if (this.focusId && !this.folder(this.focusId)) this.focusId = ""; // deleted meanwhile
    // A search looks through all sessions, also while zoomed in: "no hits" must
    // not mean "somewhere else". The zoom comes back with an empty filter.
    const focused = this.view === "folders" && !this.filtering ? this.focusId : "";
    const frag = document.createDocumentFragment();
    if (!this.filtering && !focused) {
      const rec = this.recent();
      if (rec.length) {
        const open = !this.recentClosed;
        const head = h("button", {
          type: "button", class: "tree-section toggle", "aria-expanded": String(open),
          title: open ? "Zuletzt verwendet einklappen" : "Zuletzt verwendet ausklappen",
        }, h("span", { class: "twisty" }, open ? "▾" : "▸"), "Zuletzt verwendet", open ? null : h("span", { class: "count" }, String(rec.length)));
        head.addEventListener("click", () => {
          this.recentClosed = open;
          store.set(RECENT_CLOSED_KEY, this.recentClosed);
          this.render();
        });
        frag.append(head);
        if (open) rec.forEach((s) => frag.append(this.sessionNode(s, 0, true)));
      }
    }
    const rootOpen = !!this.filtering || !this.rootClosed || !!focused;
    // Sessions below a folder, subfolders included (shown on closed folders).
    const total = new Map();
    const count = (fid) => {
      if (!total.has(fid)) total.set(fid, (kidsS.get(fid) || []).length + (kidsF.get(fid) || []).reduce((n, f) => n + count(f.id), 0));
      return total.get(fid);
    };
    if (focused) frag.append(this.crumbs(count(focused)));
    else frag.append(this.rootNode(sessions.length, rootOpen));
    if (rootOpen && this.view === "groups") {
      this.walkGroups(frag, sessions, byName);
      this.el.replaceChildren(frag);
      if (this.filtering && !this.el.querySelector(".node[data-type=session]")) this.el.append(h("div", { class: "tree-empty" }, "Keine Treffer."));
      return;
    }
    // Each open folder is a box with its content, so its head can stick to
    // the top while its sessions scroll by (one row lower per level).
    const top = focused ? CRUMBS : 0;
    const walk = (parent, depth, into) => {
      const directSessions = (kidsS.get(parent) || []).sort(byName).filter((s) => this.matches(s));
      const subFolders = (kidsF.get(parent) || []).sort(byName).filter((f) => !this.filtering || check(f.id));
      // Direct sessions come first so they never visually sink below expanded subfolders.
      for (const s of directSessions) {
        const row = this.sessionNode(s, depth, false);
        row.style.scrollMarginTop = top + (depth - 1) * ROW + "px";
        into.append(row);
      }
      if (directSessions.length && subFolders.length) {
        const sep = h("div", { class: "tree-subsep", style: indent(depth) }, h("span", {}));
        into.append(sep);
      }
      for (const f of subFolders) {
        const open = this.filtering ? true : this.expanded.has(f.id);
        const head = this.folderNode(f, depth, open, count(f.id));
        head.style.scrollMarginTop = top + (depth - 1) * ROW + "px";
        if (!open) { into.append(head); continue; }
        head.classList.add("sticky");
        head.style.top = top + (depth - 1) * ROW + "px";
        head.style.zIndex = String(20 - Math.min(depth, 19));
        const box = h("div", { class: "fbox" }, head);
        walk(f.id, depth + 1, box);
        into.append(box);
      }
    };
    if (rootOpen) walk(focused || "", 1, frag);

    this.el.replaceChildren(frag);
    if (!sessions.length && !folders.length) {
      this.el.append(h("div", { class: "tree-empty" },
        "Noch keine Sessions.", h("br"), "„+ Session“ oben oder", h("br"), "Import in den Einstellungen."));
    } else if (this.filtering && !this.el.querySelector(".node[data-type=session], .node[data-type=folder]")) {
      this.el.append(h("div", { class: "tree-empty" }, "Keine Treffer."));
    }
  }

  /** Top level by device type; sessions without one under their protocol. */
  walkGroups(frag, sessions, byName) {
    const members = new Map();
    for (const s of sessions) {
      if (!this.matches(s)) continue;
      const r = resolve(s);
      const id = r.type?.id || r.proto?.id || "";
      (members.get(id) || members.set(id, []).get(id)).push(s);
    }
    for (const g of allGroups()) {
      const list = members.get(g.id);
      if (!list?.length) continue;
      const open = this.filtering ? true : this.expanded.has(GROUP_PREFIX + g.id);
      frag.append(this.groupNode(g, list.length, open));
      if (open) list.sort(byName).forEach((s) => frag.append(this.sessionNode(s, 2, false, true)));
    }
  }

  groupNode(g, count, open) {
    const proto = PROTOCOL_GROUPS.includes(g.id);
    const n = h("div", {
      class: "node group", "data-type": "group", "data-id": g.id, style: indent(1),
      title: proto
        ? `${g.name} ohne Gerätetyp\nSessions hierher ziehen nimmt ihren festen Gerätetyp weg.`
        : `${g.name}${g.match ? ` – Namensanfänge: ${g.match}` : ""}\nSessions hierher ziehen setzt den Gerätetyp.`,
    },
    h("span", { class: "twisty" }, open ? "▾" : "▸"),
    proto ? h("span", { class: "dot", style: { background: g.color } }) : h("span", { class: "ico" }, icon("dev-" + g.icon)),
    h("span", { class: "label" }, proto ? `${g.name} (ohne Typ)` : g.name),
    h("span", { class: "count" }, String(count)));
    n.addEventListener("click", () => this.toggle(GROUP_PREFIX + g.id));
    n.addEventListener("dragover", (e) => {
      if (!e.dataTransfer.types.includes(DRAG_TYPE)) return;
      e.preventDefault();
      e.stopPropagation();
      e.dataTransfer.dropEffect = "move";
      n.classList.add("drop");
    });
    n.addEventListener("dragleave", () => n.classList.remove("drop"));
    n.addEventListener("drop", (e) => {
      n.classList.remove("drop");
      const raw = e.dataTransfer.getData(DRAG_TYPE);
      if (!raw) return;
      e.preventDefault();
      e.stopPropagation();
      try {
        const item = JSON.parse(raw);
        if (item.type === "session") this.handlers.dropOnGroup?.(item.ids?.length ? item.ids : [item.id], g.id);
      } catch { /* foreign drag data */ }
    });
    return n;
  }

  isSelected(type, id) {
    if (type === "session" && this.marked.has(id)) return true;
    return this.selected && this.selected.type === type && this.selected.id === id;
  }

  /** Sessions the next action applies to: all marked ones, else the selected one. */
  markedSessions() {
    const ids = new Set(this.marked);
    if (this.selected?.type === "session") ids.add(this.selected.id);
    return [...ids].map((id) => this.session(id)).filter(Boolean);
  }

  /** Enter: own tab; Shift = into the open layout; Ctrl = as a new block. */
  open(e, sessions) {
    if (e.shiftKey) this.handlers.joinLayout(sessions);
    else if (e.ctrlKey) this.handlers.newBlock(sessions);
    else this.handlers.connect(sessions[0]);
  }

  /** Click on a session: plain = select, Ctrl = add/remove, Shift = range. */
  clickSession(e, id) {
    if (e.ctrlKey || e.metaKey) {
      if (this.selected?.type === "session") this.marked.add(this.selected.id);
      if (this.marked.has(id)) this.marked.delete(id); else this.marked.add(id);
      // Un-marking the selected session must really drop it from the selection.
      const last = this.marked.has(id) ? id : [...this.marked].pop();
      this.selected = last ? { type: "session", id: last } : null;
      this.paintMarks();
      return;
    }
    if (e.shiftKey && this.selected?.type === "session") {
      const nodes = [...this.el.querySelectorAll(".node[data-type=session]")].map((n) => n.dataset.id);
      const a = nodes.indexOf(this.selected.id), b = nodes.indexOf(id);
      if (a >= 0 && b >= 0) {
        for (const x of nodes.slice(Math.min(a, b), Math.max(a, b) + 1)) this.marked.add(x);
        this.paintMarks();
        return;
      }
    }
    this.select("session", id);
  }

  /** Ctrl+A: mark every visible session. */
  markAll() {
    for (const n of this.el.querySelectorAll(".node[data-type=session]")) this.marked.add(n.dataset.id);
    this.paintMarks();
  }

  paintMarks() {
    for (const n of this.el.querySelectorAll(".node[data-type=session], .node[data-type=folder]")) {
      n.classList.toggle("selected", this.isSelected(n.dataset.type, n.dataset.id));
    }
  }

  /** "Alle Sessions": the global level above all folders. */
  rootNode(count, open) {
    const n = h("div", {
      class: "node root" + (this.isSelected("root", "") ? " selected" : ""),
      "data-type": "root", "data-id": "", style: indent(0), title: "Alle Sessions – Rechtsklick: für alle ändern, neue Session, Import/Export",
    },
    h("span", { class: "twisty" }, open ? "▾" : "▸"),
    h("span", { class: "ico" }, icon("layers")),
    h("span", { class: "label" }, "Alle Sessions"),
    h("span", { class: "sub" }, String(count)));
    n.addEventListener("click", () => {
      this.select("root", "");
      if (this.filtering) return;
      this.rootClosed = !this.rootClosed;
      store.set(ROOT_CLOSED_KEY, this.rootClosed);
      this.render();
    });
    n.addEventListener("contextmenu", (e) => { e.preventDefault(); e.stopPropagation(); this.select("root", ""); this.handlers.menuRoot(e.clientX, e.clientY); });
    this.bindDrop(n, ""); // dropping on it = top level
    return n;
  }

  folderNode(f, depth, open, count = 0) {
    const n = h("div", {
      class: "node" + (this.isSelected("folder", f.id) ? " selected" : ""),
      "data-type": "folder", "data-id": f.id, draggable: "true",
      style: indent(depth), title: defaultsSummary(f, this.data.sessions) || null,
    },
    h("span", { class: "twisty" }, open ? "▾" : "▸"),
    h("span", { class: "ico" }, icon(open ? "folder-open" : "folder")),
    h("span", { class: "label" }, f.name),
    f.layout ? h("button", {
      class: "play", title: "Fenster-Layout öffnen (alle Sessions in ihren Fenstern)",
      onclick: (e) => { e.stopPropagation(); this.handlers.openLayout(f); },
    }, "▶ ▦") : null,
    count ? h("span", { class: "count" + (open ? " open" : ""), title: `${count} Session${count === 1 ? "" : "s"} darin` }, String(count)) : null,
    this.view === "folders" ? h("button", {
      type: "button", class: "zoom", title: "Nur diesen Ordner zeigen (Enter)",
      onclick: (e) => { e.stopPropagation(); this.setFocus(f.id); },
    }, icon("zoom-in")) : null);
    n.addEventListener("click", () => { this.select("folder", f.id); this.toggle(f.id); });
    n.addEventListener("contextmenu", (e) => { e.preventDefault(); this.select("folder", f.id); this.handlers.menuFolder(f, e.clientX, e.clientY); });
    this.bindDrag(n, "folder", f.id);
    this.bindDrop(n, f.id);
    return n;
  }

  /** "Rechenzentrum › Halle 3" for a session's folder ("" = top level). */
  folderPath(id) {
    const names = [];
    for (let f = this.folder(id), n = 0; f && n < 20; f = this.folder(f.parentId), n++) names.unshift(f.name);
    return names.join(" › ");
  }

  sessionNode(s, depth, inRecent, inGroups = false) {
    const how = s.protocol === "serial" ? `${s.serialPort} ${s.baud}` : sessionHow(s, { withPort: true });
    // Grouped by device, the host gives way to where the session lives.
    const path = inGroups ? this.folderPath(s.folderId) : "";
    const sub = inGroups ? path.split(" › ").pop() || how : how;
    const { type } = resolve(s);
    const liveColor = this.live.get(s.id);
    const isLive = this.live.has(s.id);
    const guardTag = guardedTagOf(s);
    const guardBadge = guardTag ? h("span", { class: "tree-prod", title: `Geschütztes Gerät (#${guardTag.name})` }, guardTag.name.toUpperCase()) : null;
    if (guardBadge && guardTag.color) guardBadge.style.setProperty("--tag-color", guardTag.color);
    const protoBadge = { serial: ["COM", "serial"], telnet: ["TEL", "telnet"], rdp: ["RDP", "rdp"], local: ["PS", "local"] }[s.protocol] || null;
    // Jump host and port forwards: one small mark, the details in the tooltip.
    const route = [
      s.jumpId ? `Über Sprung-Host: ${this.session(s.jumpId)?.name || "?"}` : "",
      ...(s.forwards || []).map((f) => `Weiterleitung: 127.0.0.1:${f.listen} → ${f.host}:${f.port}`),
    ].filter(Boolean);
    const n = h("div", {
      class: "node" + (this.isSelected("session", s.id) && !inRecent ? " selected" : "") + (isLive ? " is-live" : ""),
      "data-type": inRecent ? "recent" : "session", "data-id": s.id, draggable: inRecent ? "false" : "true",
      style: indent(depth),
      // Names are often cut off in the tree.
      title: [s.name, groupLabel(s), inGroups ? [how, path].filter(Boolean).join(" · ") : "", (s.tags || []).map((t) => "#" + t).join(" "), ...route, s.notes].filter(Boolean).join("\n"),
    },
    h("span", { class: "twisty" }),
    // Calm neutral device icon; protocol only stands out as a badge when not SSH.
    h("span", { class: "ico", title: type ? type.name : { rdp: "Remotedesktop", local: "Shell auf diesem PC", serial: "Serielle Konsole" }[s.protocol] || null },
      type ? icon("dev-" + type.icon) : icon({ serial: "serial", telnet: "dev-console", rdp: "dev-pc", local: "terminal" }[s.protocol] || "terminal")),
    h("span", { class: "label" }, s.name),
    guardBadge,
    protoBadge ? h("span", { class: "proto-badge p-" + protoBadge[1] }, protoBadge[0]) : null,
    route.length ? h("span", { class: "route", title: route.join("\n") }, "↪") : null,
    isLive ? h("span", { class: "live", style: liveColor ? { background: liveColor } : {}, title: "verbunden (Farbe = offener Tab)" }) : null,
    h("span", { class: "sub" }, sub));
    if (isLive && liveColor) n.style.setProperty("--live-color", liveColor);
    n.addEventListener("click", (e) => { if (inRecent) this.select("session", s.id); else this.clickSession(e, s.id); });
    n.addEventListener("dblclick", () => this.handlers.connect(s));
    n.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      const many = this.markedSessions();
      if (!inRecent && many.length > 1 && many.some((x) => x.id === s.id)) { this.handlers.menuSessions(many, e.clientX, e.clientY); return; }
      this.select("session", s.id);
      this.handlers.menuSession(s, e.clientX, e.clientY);
    });
    if (!inRecent) {
      this.bindDrag(n, "session", s.id);
      if (!inGroups) this.bindDrop(n, s.folderId); // dropping on a session = into its folder
    }
    return n;
  }

  clearSelection() {
    this.selected = null;
    this.marked.clear();
    this.el.querySelectorAll(".node.selected").forEach((n) => n.classList.remove("selected"));
  }

  select(type, id) {
    this.selected = { type, id };
    this.marked.clear();
    this.el.querySelectorAll(".node.selected").forEach((n) => n.classList.remove("selected"));
    const n = this.el.querySelector(`.node[data-type=${type}][data-id="${id}"]`);
    if (n) { n.classList.add("selected"); n.scrollIntoView({ block: "nearest" }); }
  }

  moveSelection(delta) {
    const nodes = [...this.el.querySelectorAll(".node[data-type=folder], .node[data-type=session]")];
    if (!nodes.length) return;
    const sel = this.selected;
    let i = nodes.findIndex((n) => n.dataset.type === sel?.type && n.dataset.id === sel?.id);
    i = Math.max(0, Math.min(nodes.length - 1, i < 0 ? 0 : i + delta));
    const { type, id } = nodes[i].dataset;
    if (!this.marked.size) { this.select(type, id); return; }
    this.selected = { type, id }; // marks made with the space bar stay while the cursor moves
    this.paintMarks();
    nodes[i].scrollIntoView({ block: "nearest" });
  }

  /** Space bar: marks the session under the cursor, or takes the mark off. */
  toggleMark(id) {
    if (this.marked.has(id)) this.marked.delete(id); else this.marked.add(id);
    this.paintMarks();
  }

  /** Where a new folder goes: into the selected folder, else beside the selected session. */
  folderForNew() {
    const sel = this.selected;
    if (sel?.type === "folder" && this.folder(sel.id)) return sel.id;
    if (sel?.type === "session") return this.session(sel.id)?.folderId || "";
    return this.here();
  }

  /** The folder the tree shows as its top: the zoomed one, else the top level. */
  here() { return this.view === "folders" ? this.focusId : ""; }

  onKey(e) {
    if (e.key === "Escape") { e.preventDefault(); this.handlers.leave?.(); return; }
    if (e.key === "F7") { e.preventDefault(); this.handlers.newFolder?.(this.folderForNew()); return; }
    if (e.key === "Backspace" && this.focusUp()) { e.preventDefault(); return; }
    const sel = this.selected;
    if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); this.moveSelection(e.key === "ArrowDown" ? 1 : -1); return; }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "a") { e.preventDefault(); this.markAll(); return; }
    if (!sel) return;
    // Only what is in sight: zoomed into a folder, a tab switch may have selected a
    // session elsewhere – Entf, F2 or Enter must not act on it unseen.
    if (!this.el.querySelector(`.node[data-type=${sel.type}][data-id="${sel.id}"]`)) return;
    const item = sel.type === "session" ? this.session(sel.id) : this.folder(sel.id);
    if (!item) return;
    if (e.key === "Enter") {
      e.preventDefault();
      if (sel.type === "session") this.open(e, e.shiftKey || e.ctrlKey ? this.markedSessions() : [item]);
      else this.setFocus(item.id); // Enter zooms in, arrows open and close
    } else if (e.key === " " && sel.type === "session") {
      e.preventDefault();
      this.toggleMark(sel.id);
    } else if (e.key === "ArrowRight" && sel.type === "folder") { this.toggle(item.id, true); }
    else if (e.key === "ArrowLeft" && sel.type === "folder") { this.toggle(item.id, false); }
    else if (e.key === "F2") { e.preventDefault(); this.handlers.edit(sel.type, item); }
    else if (e.key === "Delete") {
      e.preventDefault();
      const many = this.markedSessions();
      if (many.length > 1) this.handlers.removeSessions(many); else this.handlers.remove(sel.type, item);
    }
  }

  bindDrag(n, type, id) {
    n.addEventListener("dragstart", (e) => {
      // A marked session takes all marked ones along.
      const ids = type === "session" && this.marked.has(id) ? [...this.marked].filter((m) => this.session(m)) : [id];
      e.dataTransfer.setData(DRAG_TYPE, JSON.stringify({ type, id, ids }));
      e.dataTransfer.effectAllowed = type === "session" ? "copyMove" : "move";
    });
  }

  /** Ctrl while dropping sessions: copy instead of move. */
  static dropEffect(e) {
    e.dataTransfer.dropEffect = e.ctrlKey && e.dataTransfer.effectAllowed === "copyMove" ? "copy" : "move";
  }

  bindDrop(n, folderId) {
    n.addEventListener("dragover", (e) => {
      if (!e.dataTransfer.types.includes(DRAG_TYPE)) return;
      e.preventDefault();
      e.stopPropagation();
      SessionTree.dropEffect(e);
      n.classList.add("drop");
    });
    n.addEventListener("dragleave", () => n.classList.remove("drop"));
    n.addEventListener("drop", (e) => {
      n.classList.remove("drop");
      const raw = e.dataTransfer.getData(DRAG_TYPE);
      if (!raw) return;
      e.preventDefault();
      e.stopPropagation();
      try { this.dropOn(JSON.parse(raw), folderId, e.ctrlKey); } catch { /* foreign drag data */ }
    });
  }

  bindRootDrop() {
    this.el.addEventListener("dragover", (e) => {
      if (!e.dataTransfer.types.includes(DRAG_TYPE)) return;
      e.preventDefault();
      SessionTree.dropEffect(e);
      this.el.classList.add("drop-root");
    });
    this.el.addEventListener("dragleave", (e) => { if (e.target === this.el) this.el.classList.remove("drop-root"); });
    this.el.addEventListener("drop", (e) => {
      this.el.classList.remove("drop-root");
      const raw = e.dataTransfer.getData(DRAG_TYPE);
      if (!raw) return;
      e.preventDefault();
      try { this.dropOn(JSON.parse(raw), this.here(), e.ctrlKey); } catch { /* foreign drag data */ } // empty space = the shown folder
    });
    addEventListener("dragend", () => this.el.classList.remove("drop-root"));
  }

  dropOn(item, folderId, copy = false) {
    if (this.view === "groups") return; // no folders to drop into; group nodes take drops themselves
    if (item.type === "session") {
      const ids = Array.isArray(item.ids) && item.ids.length ? item.ids : [item.id];
      const moving = ids.filter((id) => copy || this.session(id)?.folderId !== folderId);
      if (moving.length) this.handlers.dropSessions(moving, folderId, copy);
    } else if (item.id !== folderId) {
      if (folderId) { this.expanded.add(folderId); this.saveExpanded(); }
      this.handlers.moveFolder(item.id, folderId);
    }
  }
}

// One terminal tab: an xterm.js instance wired to a backend connection.
import { sessionColor } from "./groups.js";
import { api, b64ToBytes, clipboard, errMsg, events, openURL } from "./api.js";
import { closeX, contextMenu, h, makeSplitter, modal, toast } from "./ui.js";
import { keyAction } from "./keys.js";
import { editPaste, stopOnErrorDefault } from "./pasteDialog.js";
import { openConfigDiff } from "./configDiff.js";
import { openFile, showFiles } from "./files.js";
import { HOLD_LIMIT_MS, HOLD_MS, Highlighter } from "./highlight.js";
import { SftpPanel } from "./sftp.js";
import { showSSHInfo } from "./sshInfo.js";
import { shellName } from "./sessionInfo.js";
import { confirmProd, isProd, riskyLines } from "./prodGuard.js";
import { attention } from "./attention.js";
import { openWatch } from "./watch.js";

/** Drag data of a tab or tile; the value is the tab id. */
export const TAB_DRAG = "application/x-easytty-tab";

/** More saved files than this open as their folder, not one window each. */
const MAX_OPEN_FILES = 8;

const THEMES = {
  dark: {
    background: "#0d0f14", foreground: "#d8dee9", cursor: "#4fb3ff", cursorAccent: "#0d0f14",
    selectionBackground: "rgba(79,179,255,0.32)",
    // ls colours must stay apart: executables green, links cyan, folders blue, text white.
    // Hues are spread on purpose: grass green ~105°, sky cyan ~190°, indigo blue ~228°.
    black: "#1b1f27", red: "#ff5d6c", green: "#5cc845", yellow: "#f2b84b", blue: "#5b7bff", magenta: "#d07cf0", cyan: "#22b8e6", white: "#d8dee9",
    brightBlack: "#6b7383", brightRed: "#ff7b86", brightGreen: "#8be06a", brightYellow: "#ffd27a", brightBlue: "#6f84ff", brightMagenta: "#e4a6ff", brightCyan: "#4fd8f5", brightWhite: "#ffffff",
  },
  // Catppuccin Latte: soft grey-blue instead of pure white, the most popular gentle light palette.
  light: {
    background: "#eff1f5", foreground: "#4c4f69", cursor: "#1e66f5", cursorAccent: "#eff1f5",
    selectionBackground: "rgba(30,102,245,0.20)",
    black: "#5c5f77", red: "#d20f39", green: "#40a02b", yellow: "#df8e1d", blue: "#1e66f5", magenta: "#ea76cb", cyan: "#179299", white: "#acb0be",
    brightBlack: "#6c6f85", brightRed: "#de293e", brightGreen: "#49af3d", brightYellow: "#eea02d", brightBlue: "#456eff", brightMagenta: "#fe85d8", brightCyan: "#2d9fa8", brightWhite: "#bcc0cc",
  },
};

const RESIZE_DEBOUNCE = 40;
const ACK_DELAY = 20;
const ECHO_MS = 300; // output this soon after a key press may be its echo
// A device waiting for an answer: password and login prompts, confirmations, pager.
const WAITING = /((pass(word|phrase|wort)|user ?name|login)\s*:|\[confirm\]|\[(y(es)?\/no?|j\/n)\]\??|\((y(es)?\/no?|j\/n)\)\??|--more--|\(press enter[^)]*\)|\[[^\]\n]{0,80}\]\s*[?:])\s*$/i; // "[startup-config]?", "[yes/no]:"
const WAIT_CHECK_MS = 150; // let xterm parse the chunk before reading the last line
const BROADCAST_KEY_MS = 100; // input this soon after a key press is the user's typing
// xterm's own answers (cursor position, device attributes, focus in/out):
// never typed, so never broadcast, however soon after a key they come.
const TERM_REPLY = /^\x1b\[[?>]?[\d;]*[cnRt]$|^\x1b\[[IO]$|^\x1b\][\d;]*[^\x07\x1b]*(\x07|\x1b\\)$/;
const GRAY = "\x1b[90m";
const RED = "\x1b[31m";
const RESET = "\x1b[0m";

let tabSeq = 0;
const newTabId = () => `t${Date.now().toString(36)}${(tabSeq++).toString(36)}`;

export class Tab {
  constructor(mgr, opts) {
    this.mgr = mgr;
    this.id = opts.id || newTabId(); // the backend picks the id when an AI run opens the tab
    this.session = opts.session || null;
    this.target = opts.target || "";
    this.local = opts.local || ""; // unsaved shell on this PC: powershell, pwsh, cmd
    this.sftpOnConnect = !!opts.sftp; // "Verbinden mit SFTP-Browser"
    this.groupId = opts.group || null; // window layout this tab belongs to
    this.slot = opts.slot ?? 0;
    this.title = this.session ? this.session.name : this.local ? shellName(this.local) : this.target;
    this.accentColor = opts.accentColor || "";
    this.state = "new";
    this.message = "";
    this.sftp = null;
    this.fontDelta = 0;
    this.build();
    this.pendingAck = 0;
    this.decoder = new TextDecoder("utf-8"); // streaming: a character may span two chunks
    this.hl = new Highlighter(mgr.settings.highlights);
    this.subs = [events.on("term:data:" + this.id, (b64) => {
      const bytes = b64ToBytes(b64);
      this.mgr.bcWatch?.output(this, bytes); // "input to all": answers are compared
      // The backend counts bytes for flow control, whatever is written here.
      if (this.hl.active) {
        const echo = performance.now() - (this.typedAt || 0) < ECHO_MS;
        this.term.write(this.hl.push(this.decoder.decode(bytes, { stream: true }), echo), () => this.ack(bytes.length));
        this.holdHighlight();
        this.noteOutput();
        return;
      }
      this.flushHighlight(); // rules just switched off: the held word must not get lost
      this.term.write(bytes, () => this.ack(bytes.length));
      this.noteOutput();
    })];
    this.unread = false; // output arrived while the tab was out of sight
    this.waiting = ""; // the device asks something ("Password:", "[confirm]" …)
  }

  /**
   * A word cut off at the end waits until no output came for HOLD_MS (more
   * of it may follow), but never longer than HOLD_LIMIT_MS in all.
   */
  holdHighlight() {
    clearTimeout(this.hlTimer);
    this.hlTimer = null;
    if (!this.hl.pending) { this.hlSince = 0; return; }
    const now = performance.now();
    if (!this.hl.grew || !this.hlSince) this.hlSince = now; // a new word waits afresh
    const wait = Math.min(HOLD_MS, Math.max(0, this.hlSince + HOLD_LIMIT_MS - now));
    this.hlTimer = setTimeout(() => this.flushHighlight(), wait);
  }

  /** Writes a word the highlighter held back because the output stopped mid-word. */
  flushHighlight() {
    clearTimeout(this.hlTimer);
    this.hlTimer = null;
    this.hlSince = 0;
    if (this.hl.pending) this.term.write(this.hl.flush());
  }

  // Flow control: tell the backend what has been rendered, batched to ~1 call per 20 ms.
  ack(n) {
    this.pendingAck += n;
    if (this.ackTimer) return;
    this.ackTimer = setTimeout(() => {
      this.ackTimer = 0;
      const sent = this.pendingAck;
      this.pendingAck = 0;
      api.Ack(this.id, sent).catch(() => {});
    }, ACK_DELAY);
  }

  get protocol() { return this.session ? this.session.protocol : this.local ? "local" : "ssh"; }

  build() {
    const s = this.mgr.settings;
    this.term = new Terminal({
      fontFamily: s.fontFamily,
      fontSize: s.fontSize,
      scrollback: s.scrollback,
      cursorBlink: s.cursorBlink,
      allowProposedApi: true,
      macOptionIsMeta: true,
      rightClickSelectsWord: false,
      theme: THEMES[s.theme] || THEMES.dark,
    });
    this.fit = new FitAddon.FitAddon();
    this.search = new SearchAddon.SearchAddon();
    this.term.loadAddon(this.fit);
    this.term.loadAddon(this.search);
    this.term.loadAddon(new WebLinksAddon.WebLinksAddon((e, uri) => { if (e.ctrlKey) openURL(uri); }));
    const uni = new Unicode11Addon.Unicode11Addon();
    this.term.loadAddon(uni);
    this.term.unicode.activeVersion = "11";

    this.termEl = h("div", { class: "term" });
    this.searchInput = h("input", { placeholder: "Suchen…", spellcheck: "false" });
    this.searchBar = h("div", { class: "searchbar" },
      this.searchInput,
      h("button", { class: "btn icon", title: "Vorheriger (Shift+Enter)", onclick: () => this.find(-1) }, "↑"),
      h("button", { class: "btn icon", title: "Nächster (Enter)", onclick: () => this.find(1) }, "↓"),
      h("button", { class: "btn icon", title: "Schließen (Esc)", onclick: () => this.closeSearch() }, "✕"));
    this.searchInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") { e.preventDefault(); this.find(e.shiftKey ? -1 : 1); }
      if (e.key === "Escape") { e.preventDefault(); this.closeSearch(); }
    });
    this.searchInput.addEventListener("input", () => this.find(1, true));

    this.reconnectMsg = h("span", {});
    this.reconnectBar = h("div", { class: "reconnect" }, this.reconnectMsg,
      h("button", { class: "btn primary", onclick: () => this.connect() }, "Neu verbinden ⏎"),
      h("button", { class: "btn", onclick: () => this.mgr.close(this.id) }, "Tab schließen"),
      closeX("Hinweis ausblenden (Enter verbindet trotzdem neu)", () => this.reconnectBar.classList.remove("open")));

    this.pasteMsg = h("span", {});
    this.pasteFill = h("i");
    this.pasteBar = h("div", { class: "reconnect pastebar" },
      h("div", { class: "pastebar-text" }, this.pasteMsg, h("div", { class: "bar" }, this.pasteFill)),
      h("button", { class: "btn", title: "Zur aktuellen Zeile, an der gerade eingefügt wird", onclick: () => { this.term.scrollToBottom(); this.focus(); } }, "⤓ Nach unten"),
      h("button", { class: "btn", title: "Esc zweimal", onclick: () => api.CancelPaste(this.id).catch(() => {}) }, "Abbrechen"),
      closeX("Ausblenden, das Einfügen läuft weiter", () => { this.pasteBarHidden = true; this.pasteBar.classList.remove("open"); }));

    this.termWrap = h("div", { class: "term-wrap" }, this.termEl, this.searchBar, this.reconnectBar, this.pasteBar);
    this.sftpSplit = h("div", { class: "sftp-split" });
    this.sftpEl = h("div", { class: "sftp" });
    this.view = this.makeView("tabview", this.termWrap, this.sftpSplit, this.sftpEl);
    makeSplitter(this.sftpSplit, this.sftpEl, { sign: -1, min: 280, max: 1100, storageKey: "easytty.sftpWidth", onEnd: () => this.refit() });

    this.makeTabEl();
    this.mgr.viewsEl.append(this.view);
    this.term.open(this.termEl);
    this.loadWebgl();
    this.wireTerminal();
  }

  /** The pane (label + content) shown in the workspace or a layout tile. */
  makeView(cls, ...content) {
    this.paneProd = h("span", { class: "pane-prod", hidden: true }, "PROD");
    this.paneSub = h("span", { class: "pane-sub" }, this.paneSubText());
    this.paneLabel = h("div", { class: "pane-label" },
      h("span", { class: "state" }),
      h("span", { class: "pane-name" }, this.title),
      this.paneProd,
      this.paneSub,
      h("button", { class: "pane-close", title: "Schließen (Alt+W)", onclick: (e) => { e.stopPropagation(); this.mgr.close(this.id); } }, "×"));
    const view = h("div", { class: cls }, this.paneLabel, ...content);
    if (this.groupId) view.style.gridArea = "s" + this.slot;
    this.paneLabel.addEventListener("contextmenu", (e) => { e.preventDefault(); this.menu(e.clientX, e.clientY); });
    // The label is the handle to move a tile within its layout.
    this.paneLabel.draggable = true;
    this.paneLabel.addEventListener("dragstart", (e) => {
      e.dataTransfer.setData(TAB_DRAG, this.id);
      this.mgr.draggedTab = this;
    });
    this.paneLabel.addEventListener("dragend", () => {
      if (this.mgr.draggedTab === this) this.mgr.draggedTab = null;
    });
    // In a tile layout a click into a tile makes it the active one.
    view.addEventListener("mousedown", () => { if (this.mgr.active !== this.id) this.mgr.activate(this.id); }, true);
    return view;
  }

  /** Short target shown quietly next to the title in split panes. */
  paneSubText() {
    const s = this.session;
    if (!s) return this.target && this.target !== this.title ? this.target : "";
    if (s.protocol === "serial") return s.serialPort || "";
    if (s.protocol === "local") return "";
    return s.host && s.host !== this.title ? s.host : "";
  }

  /** The entry in the tab bar. */
  makeTabEl() {
    this.tabEl = h("div", { class: "tab", draggable: "true", title: this.subtitle() },
      h("span", { class: "tab-num", hidden: true }),
      h("span", { class: "state" }),
      h("span", { class: "title" }, this.title),
      h("button", { class: "close", title: "Schließen (Alt+W)", onclick: (e) => { e.stopPropagation(); this.mgr.close(this.id); } }, "×"));
    this.paintColor();
    this.tabEl.addEventListener("mousedown", (e) => { if (e.button === 1) { e.preventDefault(); this.mgr.close(this.id); } });
    this.tabEl.addEventListener("click", () => this.mgr.activate(this.id));
    this.tabEl.addEventListener("dblclick", () => this.mgr.duplicate(this.id));
    this.tabEl.addEventListener("contextmenu", (e) => { e.preventDefault(); this.menu(e.clientX, e.clientY); });
  }

  loadWebgl() {
    try {
      const gl = new WebglAddon.WebglAddon();
      gl.onContextLoss(() => gl.dispose());
      this.term.loadAddon(gl);
    } catch (e) {
      console.warn("WebGL nicht verfügbar, nutze DOM-Renderer", e);
    }
  }

  wireTerminal() {
    const t = this.term;
    t.attachCustomKeyEventHandler((e) => {
      if (e.type === "keydown" || e.type === "keypress") this.keyAt = performance.now(); // see send()
      if (this.pasting) { // keystrokes would interleave with the pasted lines
        // Esc twice stops it: a single Esc (vim habit) must not cut a config in half.
        if (e.type === "keydown" && e.key === "Escape") {
          if (performance.now() - (this.escAt || 0) < 1500) api.CancelPaste(this.id).catch(() => {});
          else { this.escAt = performance.now(); toast("Noch einmal Esc bricht das Einfügen ab."); }
        }
        return false;
      }
      // App shortcuts are handled by the document listener; the terminal must not get them.
      if (keyAction(e, { altKeys: this.mgr.settings.altShortcuts !== false })) return false;
      // Smart Strg+C: copies when text is selected, otherwise sends SIGINT (^C) to the device.
      if (e.type === "keydown" && e.ctrlKey && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "c" && t.hasSelection()) {
        e.preventDefault();
        this.copy();
        t.clearSelection();
        return false;
      }
      // Strg+V: pastes via easyTTY's safe paced paste (preventDefault avoids double paste).
      if (e.type === "keydown" && e.ctrlKey && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "v") {
        e.preventDefault();
        this.paste();
        return false;
      }
      if (e.type === "keydown" && e.key === "Enter" && !e.ctrlKey && !e.altKey && this.state !== "connected" && this.state !== "connecting") {
        this.connect();
        return false;
      }
      return true;
    });
    t.onData((d) => {
      this.typedAt = performance.now(); // the next output is likely the echo (see highlighter)
      this.send(d);
    });
    t.onResize(({ cols, rows }) => { if (this.state === "connected") api.Resize(this.id, cols, rows).catch(() => {}); this.mgr.updateStatus(); });
    t.onSelectionChange(() => {
      // Search highlights matches via the selection; that must not hit the clipboard.
      if (this.mgr.settings.copyOnSelect && t.hasSelection() && !this.searchBar.classList.contains("open")) clipboard.set(t.getSelection());
    });
    // A quick-connect tab takes the remote's title; a local shell would only show its program path.
    t.onTitleChange((title) => { if (title && !this.session && !this.local) this.setTitle(title); });
    // Other browser paste paths (Shift+Einfg …) are not shortcuts any more: one way, Alt+V.
    this.termEl.addEventListener("paste", (e) => {
      e.preventDefault();
      e.stopPropagation();
      toast("Einfügen: Strg+V, Alt+V oder Rechtsklick");
    }, true);
    this.termEl.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      if (!this.mgr.settings.rightClickPaste) return;
      if (t.hasSelection() && !this.mgr.settings.copyOnSelect) { this.copy(); return; }
      this.paste();
    });
    this.resizeTimer = 0;
    this.ro = new ResizeObserver(() => { clearTimeout(this.resizeTimer); this.resizeTimer = setTimeout(() => { if (!this.disposed) this.refit(); }, RESIZE_DEBOUNCE); });
    this.ro.observe(this.termWrap);
  }

  subtitle() {
    const s = this.session;
    if (this.local) return shellName(this.local) + " auf diesem PC";
    if (!s) return "SSH " + this.target;
    if (s.protocol === "serial") return `Serial ${s.serialPort} @ ${s.baud}`;
    if (s.protocol === "telnet") return `Telnet ${s.host}:${s.port || 23} (unverschlüsselt)`;
    if (s.protocol === "local") return shellName(s.shell) + " auf diesem PC" + (s.startDir ? ` (${s.startDir})` : "");
    return `SSH ${s.user ? s.user + "@" : ""}${s.host}:${s.port}`;
  }

  /** Moves this tab into a tile of a view (gid null = plain tab). */
  setGroup(gid, slot = 0) {
    this.groupId = gid;
    this.slot = slot;
    this.view.style.gridArea = gid ? "s" + slot : "";
  }

  /** New output: unread when out of sight; a question on the last line marks the tab as waiting. */
  noteOutput() {
    if (!this.view?.classList.contains("active") && !this.unread) { this.unread = true; this.paintState(); }
    clearTimeout(this.waitTimer);
    this.waitTimer = setTimeout(() => {
      const b = this.term.buffer.active;
      const line = (b.getLine(b.baseY + b.cursorY)?.translateToString(true) || "").slice(0, 200);
      const ask = WAITING.test(line) ? line.trim() : "";
      if (ask !== this.waiting) { this.waiting = ask; this.paintState(); }
    }, WAIT_CHECK_MS);
  }

  /** The tab is in sight again: nothing unread any more. */
  seen() {
    if (this.unread) { this.unread = false; this.paintState(); }
  }

  /** Dot on the tab, in the pane label and in the tab block: state plus unread/waiting. */
  paintState() {
    const waiting = this.state === "connected" && this.waiting;
    const cls = "state " + this.state + (waiting ? " waiting" : "") + (this.unread && this.state === "connected" ? " unread" : "");
    const title = waiting ? `Wartet auf Eingabe: ${this.waiting}` : this.unread && this.state === "connected" ? "Neue Ausgabe" : null;
    for (const dot of [this.tabEl?.querySelector(".state"), this.paneLabel?.querySelector(".state")]) {
      if (!dot) continue;
      dot.className = cls;
      if (title) dot.title = title; else dot.removeAttribute("title");
    }
    this.mgr.blockDotsChanged?.(this);
  }

  /** Keyboard input: to this tab, and with broadcast on to every window of its view. */
  send(d) {
    if (this.waiting) { this.waiting = ""; this.paintState(); }
    if (this.state !== "connected") return;
    // Broadcast only what the user just typed: never a paste (a password from
    // the clipboard), never xterm's own answers to a device's queries
    // (cursor position, device attributes), which arrive without a key press.
    const typed = !this.pastingLocal && performance.now() - (this.keyAt || 0) <= BROADCAST_KEY_MS && !TERM_REPLY.test(d);
    const targets = typed ? this.mgr.broadcastTargets(this) : [];
    // Enter to several windows with a command that changes something on a
    // prod device: ask first, the line stays typed until then.
    if (targets.length && d.includes("\r") && !this.prodAsking) {
      const sessions = [this, ...targets].map((t) => t.session).filter(Boolean);
      const cmd = this.cursorLine().replace(/^[^#>$%]*[#>$%]\s*/, "");
      if (sessions.some(isProd) && riskyLines(cmd).length) {
        this.prodAsking = true;
        confirmProd({ sessions, text: cmd, what: "Die Eingabe an alle Fenster" }).then((ok) => {
          this.prodAsking = false;
          if (this.disposed) return;
          this.focus();
          if (!ok) { toast("Nicht gesendet – die Zeile steht noch da (Strg+U löscht sie)."); return; }
          const now = this.mgr.broadcastTargets(this);
          api.Write(this.id, d).catch(() => {});
          for (const t of now) api.Write(t.id, d).catch(() => {});
          if (now.length) this.mgr.bcWatch?.enter(this, now);
        });
        return;
      }
    }
    if (this.prodAsking) return; // the question is open: no keys in the meantime
    api.Write(this.id, d).catch(() => {});
    for (const t of targets) api.Write(t.id, d).catch(() => {});
    if (targets.length && d.includes("\r")) this.mgr.bcWatch?.enter(this, targets);
  }

  /** The line under the cursor (prompt and typed command), for comparing answers. */
  cursorLine() {
    const b = this.term?.buffer.active;
    return b ? (b.getLine(b.baseY + b.cursorY)?.translateToString(true) || "").trim() : "";
  }

  /** A paste into this tab only, also while broadcast is on. */
  localPaste(text) {
    this.pastingLocal = true;
    try { this.term.paste(text); } finally { this.pastingLocal = false; }
  }

  /** Serial line, telnet (IAC BRK) and SSH (RFC 4335, console servers) know a break. */
  canBreak() {
    return this.protocol === "serial" || this.protocol === "telnet" || this.protocol === "ssh";
  }

  /** Sends a break (e.g. into ROMMON); the session log notes it. */
  sendBreak() {
    if (!this.canBreak()) { toast("Break gibt es nur bei Serial, Telnet und SSH."); return; }
    if (this.state !== "connected") { toast("Nicht verbunden, Break geht erst nach dem Verbinden.", "err"); return; }
    api.SendBreak(this.id)
      .then(() => toast("Break gesendet.", "ok"))
      .catch((e) => toast(errMsg(e), "err"))
      .finally(() => this.focus());
  }

  menu(x, y) {
    contextMenu(x, y, [
      { label: this.protocol === "local" ? "Neu starten" : "Neu verbinden", action: () => this.connect(), disabled: this.state === "connecting" },
      ...(this.session || this.local ? [] : [{ label: "Als Session speichern…", action: () => this.mgr.onSaveSession?.(this) }]),
      { label: "Duplizieren", hint: "Alt+D", action: () => this.mgr.duplicate(this.id) },
      // The login may also come from the folder's defaults, so every saved console offers it.
      ...((this.protocol === "serial" || this.protocol === "telnet") && this.session
        ? [{ label: "Anmelden (Benutzer + Passwort)", disabled: this.state !== "connected", action: () => api.SerialLogin(this.id).catch((e) => toast(errMsg(e), "err")) }]
        : []),
      ...(this.groupId ? [
        { label: this.mgr.groupOf(this)?.broadcast ? "Eingabe an alle Fenster: aus" : "Eingabe an alle Fenster", hint: "Alt+X", action: () => this.mgr.toggleBroadcast(this) },
        { label: "Letzte Broadcast-Antworten vergleichen…", disabled: !this.mgr.groupOf(this)?.lastCheck, action: () => this.mgr.bcWatch.compare(this.mgr.groupOf(this)) },
        { label: "Aus der Ansicht lösen", action: () => this.mgr.detach(this.id) },
      ] : []),
      ...(this.canBreak()
        ? [{ label: "Break senden", hint: "Alt+R", disabled: this.state !== "connected", action: () => this.sendBreak() }]
        : []),
      { label: "SFTP-Browser", hint: "Alt+B", action: () => this.toggleSftp(), disabled: this.protocol !== "ssh" },
      ...(this.protocol === "ssh"
        ? [{ label: "SSH-Verbindungsdetails…", disabled: this.state !== "connected", action: () => showSSHInfo(this.id, this.title) }]
        : []),
      ...(this.protocol === "local" ? [] : [
        { label: "Running-Config sichern", disabled: this.state !== "connected" || this.pasting, action: () => this.saveRunningConfig() },
        { label: "Befehl beobachten…", disabled: this.state !== "connected" || this.pasting || this.protocol === "rdp", action: () => openWatch(this) },
        { label: "Configs vergleichen…", action: () => openConfigDiff() },
      ]),
      "-",
      { label: "Log dieser Sitzung öffnen", disabled: !this.logPath, action: () => openFile(this.logPath) },
      { label: "Logs & Dateien…", hint: "Alt+L", action: () => this.revealLog() },
      { label: "Einfüge-Bericht…", disabled: !this.lastPaste, action: () => this.showPasteReport() },
      "-",
      { label: "Schließen", hint: "Alt+W", danger: true, action: () => this.mgr.close(this.id) },
    ]);
  }

  /** The file list with this session's log under the cursor. */
  revealLog() {
    showFiles({ select: this.logPath });
  }

  /** A quick-connect tab becomes a saved session (title, colour, reconnect use it). */
  adoptSession(session) {
    this.session = session;
    this.setTitle(session.name);
    this.tabEl.title = this.subtitle() + (this.logPath ? `\nLog: ${this.logPath}` : "");
    this.paintColor();
    this.mgr.changed();
  }

  /** Distinct accent per open tab/window; #prod sessions always use red. */
  paintColor() {
    const prod = isProd(this.session);
    const c = prod ? "var(--err)" : (this.accentColor || (this.session ? sessionColor(this.session) : ""));
    if (this.tabEl) {
      this.tabEl.style.setProperty("--tab-accent", c || "transparent");
      this.tabEl.classList.toggle("is-prod", prod);
    }
    if (this.view) {
      this.view.style.setProperty("--tab-accent", c || "transparent");
      this.view.classList.toggle("is-prod", prod);
    }
    if (this.paneProd) this.paneProd.hidden = !prod;
    if (this.paneSub) this.paneSub.textContent = this.paneSubText();
  }

  /** Banner while an AI client types into this tab (null = gone). */
  setAI(client) {
    this.aiBar?.remove();
    this.aiBar = null;
    this.view.classList.toggle("ai-active", !!client);
    this.tabEl.classList.toggle("ai-active", !!client);
    this.mgr.updateTabbar();
    if (!client) return;
    this.aiBar = h("div", { class: "ai-bar" },
      h("span", { class: "ai-dot" }), h("b", {}, client), " tippt gerade Befehle in diesen Tab – bitte nicht dazwischentippen.",
      h("button", { class: "btn small", onclick: () => api.CancelAI(this.id).catch(() => {}) }, "Abbrechen"));
    this.termWrap.prepend(this.aiBar);
  }

  /** Keeps the full session folder path in the tab tooltip so the title has full width. */
  renderFolder() {
    const path = this.session ? this.mgr.folderPath(this.session.folderId) : [];
    const full = this.session ? (path.length ? path.join(" / ") : "oberste Ebene") : this.local ? "Lokal (nicht gespeichert)" : "Quick Connect (nicht gespeichert)";
    this.tabEl.title = `${full} › ${this.title}\n${this.subtitle()}`;
  }

  setTitle(title) {
    this.title = title;
    this.tabEl.querySelector(".title").textContent = title;
    this.paneLabel.querySelector(".pane-name").textContent = title;
    this.mgr.updateTabbar(); // a view's block is named after its sessions
  }

  refit() {
    if (!this.view.classList.contains("active")) return;
    try { this.fit.fit(); } catch { /* not visible yet */ }
  }

  focus() { this.term.focus(); }

  async connect() {
    this.refit();
    const { cols, rows } = this.term;
    this.reconnectBar.classList.remove("open");
    try {
      api.TrackTab(this.id, this.title, this.session?.id || "").catch(() => {});
      if (this.session) await api.Connect(this.id, this.session.id, cols, rows);
      else if (this.local) await api.OpenLocalShell(this.id, this.local, cols, rows);
      else this.quickTarget = await api.QuickConnect(this.id, this.target, cols, rows);
    } catch (e) {
      this.onState({ state: "error", message: errMsg(e) });
    }
  }

  onState(st) {
    const prev = this.state;
    this.state = st.state;
    this.message = st.message || "";
    if (st.state !== "connected") this.waiting = "";
    this.paintState();
    if (st.state === "connecting") {
      this.logPath = ""; // a reconnect gets its own log file
      if (prev !== "new") this.term.write("\r\n");
      this.term.write(`${GRAY}Verbinde mit ${st.message}…${RESET}\r\n`);
    } else if (st.state === "connected") {
      const { cols, rows } = this.term;
      api.Resize(this.id, cols, rows).catch(() => {});
      if (!this.session && !this.local && !this.saveHintShown) {
        this.saveHintShown = true;
        toast("Quick Connect – mit „💾 Speichern“ oben rechts als Session ablegen.", "info", 6000);
      }
      if (this.sftpOnConnect) { this.sftpOnConnect = false; this.openSftp(); }
      else if (this.sftp && this.sftpOpen) this.sftp.load(this.sftp.cwd);
    } else if (st.state === "closed" || st.state === "error") {
      this.pasting = false; // a paste cut by the disconnect must not keep the keyboard blocked
      this.pasteBar.classList.remove("open");
      const color = st.state === "error" ? RED : GRAY;
      this.term.write(`\r\n${color}${st.state === "error" ? "Fehler: " : ""}${this.message}${RESET}\r\n`);
      this.reconnectMsg.textContent = st.state === "error" ? "Verbindung fehlgeschlagen" : "Verbindung getrennt";
      this.reconnectBar.classList.add("open");
    }
    this.mgr.changed();
  }

  copy() {
    if (this.term.hasSelection()) clipboard.set(this.term.getSelection());
  }

  async paste() {
    const text = await clipboard.get().catch(() => "");
    this.pasteText(text);
  }

  /**
   * One line, or a program that understands bracketed paste (bash, vim):
   * hand it over at once. Otherwise (Cisco IOS & co.) the backend sends it
   * line by line and waits for each echo, so big configs arrive intact.
   */
  async pasteText(text, { offset = 0, resume = false, edit = null } = {}) {
    // Control characters in the clipboard could end bracketed paste early or send Ctrl+C/Ctrl+D.
    text = (text || "").replace(/[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]/g, "");
    if (resume && this.state !== "connected") { toast("Tab ist nicht mehr verbunden – Einfügen nicht fortgesetzt.", "err"); return; }
    if (!text || this.state !== "connected" || this.pasting || this.pasteDialog) return;
    const multi = text.replace(/\r\n?/g, "\n").replace(/\n$/, "").includes("\n");
    if (!multi && !resume) { this.localPaste(text); return; }
    const fastDefault = !resume && !!this.term.modes.bracketedPasteMode;
    let mode = fastDefault ? "fast" : "paced";
    let delay = -1; // backend default from the settings
    let stopOnError = stopOnErrorDefault();
    if (edit ?? this.mgr.settings.pasteConfirm) {
      this.pasteDialog = true;
      let res;
      try { res = await editPaste(text, this.title, { fastDefault, delay: this.mgr.settings.pasteLineDelay || 0 }); } finally { this.pasteDialog = false; }
      this.focus();
      if (!res || this.state !== "connected") return;
      ({ text, mode, delay, stopOnError } = res);
    }
    if (!resume && !(await confirmProd({ sessions: [this.session], text, what: `Das Einfügen in „${this.title}“` }))) { this.focus(); return; }
    if (this.state !== "connected") return;
    if (mode === "fast") { this.localPaste(text); return; }
    if (mode === "file") {
      toast("Befehle laufen, die Ausgabe kommt in eine Datei …");
      await this.toFile(() => api.RunSnippetToFile(this.id, "Ausgabe", text), "Ausgabe gespeichert");
      return;
    }
    const lines = text.replace(/\r\n?/g, "\n").replace(/\n$/, "").split("\n");
    // Kept to show a rejected line in its context; offset keeps the numbers of
    // the first paste when the rest is sent again after a fix.
    this.pasteSent = { lines, offset };
    try {
      this.pasting = true;
      this.pasteBarHidden = false;
      this.showPasteBar({ done: 0, total: lines.length, timeouts: 0 });
      await api.Paste(this.id, lines.join("\n"), delay, stopOnError);
    } catch (e) {
      this.pasting = false;
      this.pasteBar.classList.remove("open");
      toast(errMsg(e), "err");
    }
  }

  /**
   * Reads "show running-config" in this tab (works over a bare console too)
   * and stores it in the config folder.
   */
  async saveRunningConfig() {
    toast("Lese die Running-Config … (Seiten blättert easyTTY selbst um)");
    await this.toFile(() => api.SaveRunningConfig(this.id), "Running-Config gespeichert");
  }

  /** Runs a snippet command by command and saves the output as a text file. */
  async runSnippetToFile(sn) {
    if (this.state !== "connected") { toast("Tab ist nicht verbunden.", "err"); return; }
    if (this.pasting) { toast("In diesem Tab läuft gerade ein Einfügen.", "err"); return; }
    toast(`Schnipsel „${sn.name}“ läuft, die Ausgabe kommt in eine Datei …`);
    await this.toFile(() => api.RunSnippetToFile(this.id, sn.name, sn.text), "Ausgabe gespeichert");
  }

  /**
   * Runs save() (one path or several) and offers to open or show the files.
   * With the setting "outputOpen" they open right away; many files open
   * as the folder instead of a window each.
   */
  async toFile(save, done) {
    try {
      const got = await save();
      const paths = Array.isArray(got) ? got : [got];
      const path = paths[paths.length - 1];
      const fail = (e) => toast(errMsg(e), "err");
      const openAll = () => (paths.length > MAX_OPEN_FILES
        ? api.RevealLocal(path).catch(fail)
        : paths.forEach((p) => api.OpenConfigFile(p).catch(fail)));
      if (this.mgr.settings.outputOpen) openAll();
      const what = paths.length > 1 ? `${paths.length} Dateien, zuletzt ${path}` : path;
      toast(`${done}: ${what}`, "ok", 15000, [
        { label: "Öffnen", action: openAll },
        { label: "Im Ordner zeigen", action: () => api.RevealLocal(path).catch(fail) },
        { label: "In der Liste", action: () => showFiles({ select: path }) },
        ...(paths.length === 1 ? [{ label: "Vergleichen", action: () => openConfigDiff(path) }] : []),
      ]);
    } catch (e) { toast(errMsg(e), "err", 9000); }
    this.focus();
  }

  /** Types a snippet: one line goes out with Enter, several like a paste. */
  async sendSnippet(text) {
    if (this.state !== "connected") { toast("Tab ist nicht verbunden.", "err"); return; }
    if (this.pasting) { toast("In diesem Tab läuft gerade ein Einfügen.", "err"); return; }
    const clean = text.replace(/\r\n?/g, "\n").replace(/\n+$/, "");
    if (clean.includes("\n")) { await this.pasteText(clean + "\n"); return; }
    try { await api.Write(this.id, clean + "\r"); } catch (e) { toast(errMsg(e), "err"); }
    this.focus();
  }

  showPasteBar(p) {
    const pct = p.total ? Math.round((p.done / p.total) * 100) : 0;
    this.pasteMsg.textContent = `Einfügen: ${p.done} / ${p.total} Zeilen${p.timeouts ? ` · ${p.timeouts} ohne Echo` : ""}`;
    this.pasteFill.style.width = pct + "%";
    if (!this.pasteBarHidden) this.pasteBar.classList.add("open");
  }

  onPasteProgress(p) {
    if (p.state === "running") { this.showPasteBar(p); return; }
    attention(); // a long paste ended while easyTTY was in the background
    this.pasting = false;
    this.pasteBar.classList.remove("open");
    this.lastPaste = { ...p, at: new Date(), sent: this.pasteSent };
    const where = p.stopLine ? ` – ab Zeile ${p.stopLine} nicht mehr gesendet: „${p.stopText}“` : "";
    const more = " Details: Rechtsklick auf den Tab → Einfüge-Bericht (steht auch im Log).";
    const rejected = p.errors?.length ? p.errors[p.errors.length - 1] : null;
    if (p.state === "error" && rejected && p.done === rejected.line) {
      // The dialog's buttons act on this tab: show it, it may be a background one.
      if (this.mgr.active !== this.id) this.mgr.activate(this.id);
      this.showPasteError(this.lastPaste); // stopped at the line the device rejected
    } else if (p.state === "done" && p.errorCount) {
      toast(`${p.total} Zeilen eingefügt – das Gerät hat ${p.errorCount} davon abgelehnt.`, "err", 15000,
        [{ label: "Zeigen", action: () => this.showPasteReport() }]);
    } else if (p.state === "done") {
      toast(`${p.total} Zeilen eingefügt${p.timeouts ? ` – ${p.timeouts} davon ohne bestätigtes Echo, bitte prüfen.${more}` : ", alle bestätigt."}`, p.timeouts ? "info" : "ok", p.timeouts ? 9000 : 4000);
    } else if (p.state === "cancelled") {
      toast(`Einfügen abgebrochen nach ${p.done} von ${p.total} Zeilen${where}.${more}`, "info", 10000);
    } else {
      toast(`Einfügen fehlgeschlagen nach ${p.done} von ${p.total} Zeilen: ${p.error || "unbekannt"}${where}.${more}`, "err", 12000);
    }
    this.mgr.renderTools();
  }

  /**
   * The line the device rejected, among the lines around it, with a caret
   * under the column the device marked and its answer. From here the rest
   * can be fixed and sent again, or the line skipped.
   */
  showPasteError(p) {
    const e = p.errors[p.errors.length - 1];
    const { lines = [e.text], offset = 0 } = p.sent || {};
    const idx = e.line - 1;
    const num = (i) => String(offset + i + 1);
    const width = num(Math.min(lines.length, idx + 3)).length;
    const ctx = [];
    for (let i = Math.max(0, idx - 3); i <= Math.min(lines.length - 1, idx + 2); i++) {
      ctx.push(h("div", { class: "pe-line" + (i === idx ? " bad" : i > idx ? " unsent" : "") },
        h("span", { class: "pe-num" }, num(i).padStart(width)), h("span", {}, lines[i] || " ")));
      if (i === idx && e.column) {
        ctx.push(h("div", { class: "pe-line caret" }, h("span", { class: "pe-num" }, " ".repeat(width)), h("span", {}, " ".repeat(e.column - 1) + "^")));
      }
    }
    const rest = lines.slice(idx);
    const line = offset + e.line;
    modal((close) => ({
      head: `Einfügen angehalten: ${this.title} hat Zeile ${line} abgelehnt`,
      wide: true,
      body: h("div", { class: "paste-error" },
        h("div", { class: "pe-code" }, ctx),
        h("div", { class: "pe-label" }, "Antwort des Geräts"),
        h("div", { class: "pe-code pe-reply" }, (e.reply?.length ? e.reply : ["(keine Meldung)"]).map((l) => h("div", {}, l))),
        h("p", { class: "hint" }, (line > 1 ? `Bis Zeile ${line - 1} ist alles eingespielt. ` : "")
          + `Zeile ${line} hat das Gerät nicht übernommen${rest.length > 1 ? `, ab Zeile ${line + 1} wurde nichts mehr gesendet` : ""}.`
          + (e.column ? ` Die Markierung zeigt Spalte ${e.column}.` : ""))),
      foot: [
        h("button", { class: "btn", onclick: () => close() }, "Beenden"),
        rest.length > 1 ? h("button", { class: "btn", title: "Diese Zeile auslassen, den Rest ab der nächsten senden",
          onclick: () => { close(); this.pasteText(rest.slice(1).join("\n"), { offset: line, resume: true, edit: false }); } }, `Zeile ${line} überspringen`) : null,
        h("button", { class: "btn primary", title: "Den Rest ab dieser Zeile im Einfüge-Fenster öffnen, korrigieren und weiter senden",
          onclick: () => { close(); this.pasteText(rest.join("\n"), { offset: line - 1, resume: true, edit: true }); } }, "Korrigieren & weiter"),
      ],
    })).then(() => this.focus());
  }

  /** Report of the last paste: where it stopped and which lines had no echo. */
  showPasteReport() {
    const p = this.lastPaste;
    if (!p) { toast("In diesem Tab wurde noch nichts zeilenweise eingefügt."); return; }
    const states = { done: "fertig", cancelled: "abgebrochen (Esc)", error: "fehlgeschlagen" };
    const row = (k, v) => h("div", { class: "report-row" }, h("span", { class: "muted" }, k), h("span", {}, v));
    modal((close) => ({
      head: "Einfüge-Bericht",
      body: h("div", { class: "report" },
        row("Zeitpunkt", p.at.toLocaleString("de-DE")),
        row("Ergebnis", `${states[p.state] || p.state} – ${p.done} von ${p.total} Zeilen gesendet`),
        p.error ? row("Fehler", p.error) : null,
        p.stopLine ? row("Abgebrochen bei", `Zeile ${p.stopLine}: ${p.stopText}`) : null,
        row("Ohne Echo", p.timeouts ? `${p.timeouts} Zeile(n): ${p.misses?.join(", ") || "–"}${p.timeouts > (p.misses?.length || 0) ? " …" : ""}` : "keine – alle Zeilen bestätigt"),
        row("Abgelehnt", p.errorCount ? `${p.errorCount} Zeile(n)` : "keine – das Gerät hat keinen Fehler gemeldet"),
        p.errors?.length ? h("div", { class: "pe-code pe-list" }, p.errors.map((e) => h("div", {},
          h("b", {}, `Zeile ${(p.sent?.offset || 0) + e.line}: `), e.text.trim(), h("span", { class: "muted" }, `  → ${e.reply?.[0] || "Fehler"}`)))) : null,
        h("p", { class: "hint" }, "„Ohne Echo“ heißt: Das Gerät hat die Zeile nicht rechtzeitig zurückgeschickt (z. B. Banner, Zertifikat, sehr lange Zeile) – easyTTY wartet dann kurz und macht weiter. „Abgelehnt“ heißt: Das Gerät hat mit einer Fehlermeldung geantwortet."),
        this.logPath ? h("button", { class: "btn", onclick: () => this.revealLog() }, "📄 Log dieser Sitzung zeigen") : null),
      foot: [h("button", { class: "btn primary", onclick: () => close() }, "Schließen")],
    }));
  }

  openSearch() {
    this.searchBar.classList.add("open");
    const sel = this.term.getSelection();
    if (sel && !sel.includes("\n")) this.searchInput.value = sel;
    this.searchInput.focus();
    this.searchInput.select();
  }

  closeSearch() {
    this.searchBar.classList.remove("open");
    this.search.clearDecorations?.();
    this.term.clearSelection();
    this.focus();
  }

  find(dir, incremental = false) {
    const q = this.searchInput.value;
    if (!q) return;
    const opts = { caseSensitive: false, incremental };
    if (dir > 0) this.search.findNext(q, opts); else this.search.findPrevious(q, opts);
  }

  zoom(delta) {
    this.fontDelta = delta === 0 ? 0 : this.fontDelta + delta;
    this.term.options.fontSize = Math.max(8, Math.min(40, this.mgr.settings.fontSize + this.fontDelta));
    this.refit();
  }

  get sftpOpen() { return this.view.classList.contains("sftp-open"); }

  toggleSftp() {
    if (this.protocol !== "ssh") { toast("SFTP gibt es nur bei SSH-Verbindungen."); return; }
    if (!this.sftp) { this.sftp = new SftpPanel(this, this.sftpEl); this.sftp.bindPaneKeys(); }
    const open = this.view.classList.toggle("sftp-open");
    if (open) { if (this.state === "connected") this.sftp.load(this.sftp.cwd); this.sftp.focus(); } else this.focus();
    setTimeout(() => this.refit(), 0);
    this.mgr.renderTools();
  }

  /** Alt+B: open SFTP (and jump in) → jump in → close when already inside. */
  sftpShortcut() {
    if (!this.view.classList.contains("sftp-open")) return this.toggleSftp();
    if (this.sftpEl.contains(document.activeElement)) return this.toggleSftp();
    this.sftp.focus();
  }

  openSftp() {
    if (!this.sftpOpen) this.toggleSftp();
  }

  applySettings(s) {
    const o = this.term.options;
    o.fontFamily = s.fontFamily;
    o.fontSize = s.fontSize + this.fontDelta;
    o.scrollback = s.scrollback;
    o.cursorBlink = s.cursorBlink;
    o.theme = THEMES[s.theme] || THEMES.dark;
    this.hl.setRules(s.highlights);
    this.refit();
  }

  dispose() {
    this.disposed = true;
    api.CloseTab(this.id).catch(() => {});
    this.subs.forEach((off) => off && off());
    this.ro.disconnect();
    clearTimeout(this.ackTimer);
    clearTimeout(this.resizeTimer);
    clearTimeout(this.hlTimer); // a held word must not reach a disposed terminal
    clearTimeout(this.waitTimer); // nor a look at its last line
    this.sftp?.remote?.endSearch?.(false);
    this.term.dispose();
    this.view.remove();
    this.tabEl.remove();
  }
}


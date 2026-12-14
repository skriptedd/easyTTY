// One keymap for the whole app. Every app shortcut is Alt+key (one layer,
// with Alt instead of Super, which Windows reserves), so Strg combos stay
// with the terminal. Only Strg+Tab remains: Alt+Tab belongs to Windows.

const ARROWS = { ArrowLeft: "left", ArrowRight: "right", ArrowUp: "up", ArrowDown: "down" };

// Alt + key (no Ctrl, so AltGr characters like @ { [ still type normally).
// Optimised for German QWERTZ: frequent actions sit in the left-hand zone,
// secondary tools use Alt+Shift + mnemonic letter.
const ALT = {
  enter: "quick", t: "quick",
  w: "close",
  e: "tree",
  r: "break", // R wie ROMMON: dafür braucht man Break meistens
  pause: "break",
  a: "tasks",
  s: "sidebar",
  d: "duplicate",
  f: "search", // Finden
  g: "zoom", // Groß (Layout-Fenster maximieren)
  x: "broadcast",
  c: "copy",
  v: "paste",
  b: "sftp",
  n: "newsession",
  p: "ping",
  i: "status",
  l: "log",
  k: "help",
  0: "terminal",
};

// Alt + Shift + key: secondary actions & network tools.
const ALT_SHIFT = {
  n: "newfolder",
  t: "powershell",
  s: "snippets",
  m: "subnet",
  f: "firmware",
  c: "capture",
};

// Font size: Alt+Plus / Alt+Minus, Alt+= (Shift+0 on German keyboards) resets.
const FONT = { "+": "font:+", "-": "font:-", "=": "font:0" };

/**
 * Maps a keydown to an app action ("close", "tab:3", "dir:left", …) or null.
 * altKeys=false leaves every Alt combo to the terminal (bash uses Alt+b/f/d…).
 */
export function keyAction(e, { altKeys = true } = {}) {
  if (e.type !== "keydown") return null;
  const k = e.key.toLowerCase();
  // Strg+Pause, the key labelled "Break" (Windows reports it as "Cancel"):
  // the classic break key, also with Alt shortcuts switched off.
  if (e.ctrlKey && !e.altKey && !e.metaKey && (e.code === "Pause" || k === "cancel" || k === "pause")) return "break";
  if (altKeys && e.altKey && !e.ctrlKey && !e.metaKey) {
    if (FONT[e.key]) return FONT[e.key];
    if (ARROWS[e.key] && !e.shiftKey) return "dir:" + ARROWS[e.key];
    if (/^[1-9]$/.test(e.key) && !e.shiftKey) return "tab:" + e.key;
    if (e.shiftKey && ALT_SHIFT[k]) return ALT_SHIFT[k];
    if (!e.shiftKey && ALT[k]) return ALT[k];
  }
  if (e.ctrlKey && !e.altKey && k === "tab") return e.shiftKey ? "prev" : "next";
  // Alt shortcuts switched off (Alt belongs to bash, vim …): the same letters
  // work with Strg+Shift, so nothing is mouse-only.
  if (!altKeys && e.ctrlKey && e.shiftKey && !e.altKey && !e.metaKey && k.length === 1 && ALT[k]) return ALT[k];
  return null;
}

/** Actions that also work while typing in a form field (quick connect etc.). */
export const GLOBAL_IN_FIELDS = new Set(["quick", "sidebar", "help", "status", "firmware", "ping", "subnet", "capture", "tasks", "tree", "newsession", "newfolder", "powershell", "terminal", "close", "zoom", "next", "prev"]);

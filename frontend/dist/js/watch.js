// "Befehl beobachten": runs one command in a tab every few seconds (e.g.
// "show interfaces Gi1/0/1" while waiting for a link) and marks the lines
// that changed since the run before. The command scrolls by in the tab too.
import { api, errMsg } from "./api.js";
import { h, modal, store } from "./ui.js";

const KEY = "easytty.watch";
const INTERVALS = [2, 5, 10, 30, 60];

/** Opens the watch window for tab (stops when it closes or the tab drops). */
export async function openWatch(tab) {
  const last = store.get(KEY, { command: "", every: 5 });
  const cmd = h("input", { value: last.command, spellcheck: "false", placeholder: "z. B. show interfaces status" });
  const every = h("select", {}, INTERVALS.map((s) => h("option", { value: s, selected: s === last.every }, `alle ${s} s`)));
  const startBtn = h("button", { class: "btn primary", type: "button" }, "Starten");
  const status = h("div", { class: "hint watch-status" }, "Ein Befehl, der etwas anzeigt – geänderte Zeilen werden markiert.");
  const out = h("div", { class: "watch-out" });
  let timer = 0, prev = null, busy = false, runs = 0;

  const stop = () => {
    clearInterval(timer);
    timer = 0;
    startBtn.textContent = "Starten";
    startBtn.classList.remove("danger");
    cmd.disabled = every.disabled = false;
  };

  const render = (text) => {
    const lines = text.replace(/\r/g, "").split("\n").filter((l, i, a) => l.trim() || (i > 0 && i < a.length - 1));
    const before = prev ? new Set(prev) : null;
    let changed = 0;
    out.replaceChildren(...lines.map((l) => {
      const chg = before && !before.has(l);
      if (chg) changed++;
      return h("div", { class: chg ? "chg" : "" }, l || " ");
    }));
    prev = lines;
    runs++;
    const time = new Date().toLocaleTimeString("de-DE");
    status.textContent = runs === 1 ? `${time} · erster Lauf` : `${time} · Lauf ${runs} · ${changed ? `${changed} Zeile${changed === 1 ? "" : "n"} geändert` : "unverändert"}`;
  };

  const once = async () => {
    if (busy) return;
    if (tab.state !== "connected") { stop(); status.textContent = "Tab ist nicht verbunden – angehalten."; return; }
    busy = true;
    try {
      render(await api.RunInTab(tab.id, cmd.value));
    } catch (e) {
      stop();
      status.textContent = "Angehalten: " + errMsg(e);
    } finally {
      busy = false;
    }
  };

  const start = () => {
    if (timer) { stop(); return; }
    if (!cmd.value.trim()) { cmd.focus(); return; }
    store.set(KEY, { command: cmd.value.trim(), every: +every.value });
    prev = null;
    runs = 0;
    cmd.disabled = every.disabled = true;
    startBtn.textContent = "Stoppen";
    startBtn.classList.add("danger");
    once();
    timer = setInterval(once, +every.value * 1000);
  };
  startBtn.addEventListener("click", start);

  await modal((close) => ({
    head: `Befehl beobachten – ${tab.title}`,
    wide: true,
    onKey: (e) => { if (e.key === "Enter" && e.target === cmd) { e.preventDefault(); start(); } },
    body: h("div", { class: "grid" },
      h("label", { class: "field full" }, h("span", {}, "Befehl"), h("div", { class: "row" }, cmd, every, startBtn)),
      h("div", { class: "full" }, status),
      h("div", { class: "full" }, out)),
    foot: [h("button", { class: "btn", onclick: () => close() }, "Schließen")],
  }));
  stop();
}

// "Antworten vergleichen": the answers of all windows to the last input that
// went to all of them, side by side. Red: the error, yellow: a line that is
// missing in at least one other window.
import { h, modal } from "./ui.js";
import { norm, uniqueLines } from "./broadcastCheck.js";

const MAX_COLUMNS = 3; // more windows wrap into a second row

/** panes: [{title, command, lines, error}]; paused: broadcast stopped because of them. */
export function showBroadcastCompare(panes, { paused = false, resume, stop } = {}) {
  const uniq = uniqueLines(panes);
  const lineClass = (p, i, l) => (p.error && norm(l) === norm(p.error) ? "err" : uniq[i].has(norm(l)) ? "diff" : "");
  const column = (p, i) => h("div", { class: "bcc-col" + (p.error ? " odd" : "") },
    h("div", { class: "bcc-head" },
      h("b", {}, p.title),
      h("span", { class: p.error ? "bcc-err" : "bcc-ok", title: p.error || "" }, p.error ? `⚠ ${p.error}` : "✓ kein Fehler")),
    h("div", { class: "bcc-cmd", title: "Die Zeile mit dem Befehl, wie das Gerät sie zeigt" }, p.command || "–"),
    h("div", { class: "bcc-out" }, p.lines.length
      ? p.lines.map((l) => h("div", { class: lineClass(p, i, l) }, l))
      : h("div", { class: "hint" }, "(keine Ausgabe)")));

  return modal((close) => ({
    head: "Antworten vergleichen",
    wide: true,
    body: h("div", {},
      h("p", { class: "hint" }, "Die letzte Eingabe an alle Fenster. Rot: Fehler, gelb: diese Zeile fehlt in einem anderen Fenster. Prompts zählen nicht mit."),
      h("div", { class: "bcc", style: `grid-template-columns: repeat(${Math.min(panes.length, MAX_COLUMNS)}, minmax(0, 1fr))` }, panes.map(column))),
    foot: [
      paused ? h("button", { class: "btn", onclick: () => { stop?.(); close(); } }, "Eingabe an alle aus") : null,
      paused ? h("button", { class: "btn primary", onclick: () => { resume?.(); close(); } }, "Weiter an alle") : null,
      h("button", { class: paused ? "btn" : "btn primary", onclick: () => close() }, "Schließen"),
    ].filter(Boolean),
  }));
}

// Watches "input to all" (Alt+X): after each Enter it collects what every
// window answers and stops the broadcast when some of them report an error
// the others do not (see broadcastCheck.js). The odd windows get marked;
// typing then goes only to the active window until Alt+X resumes.
import { toast } from "./ui.js";
import { MAX_CHARS, MAX_MS, QUIET_MS, answerOf, verdict } from "./broadcastCheck.js";
import { showBroadcastCompare } from "./broadcastCompare.js";

const TICK_MS = 200;
const ALERT_MS = 20000;

export class BroadcastWatch {
  /** mgr: the TabManager (groupOf, tabs, arrange, toggleBroadcast). */
  constructor(mgr) {
    this.mgr = mgr;
  }

  /** Enter went from src to targets: start collecting their answers. */
  enter(src, targets) {
    const g = this.mgr.groupOf(src);
    if (!g) return;
    this.finish(g); // a quick second Enter: judge the first one with what came so far
    if (src.term?.buffer.active.type === "alternate") return; // vim, top, less: nothing to compare
    const panes = [src, ...targets].map((tab) => ({
      tab, title: tab.title, command: tab.cursorLine(), raw: "", last: 0, decoder: new TextDecoder("utf-8"),
    }));
    const check = { started: performance.now(), panes };
    check.timer = setInterval(() => {
      const now = performance.now();
      const quiet = panes.every((p) => p.last) && now - Math.max(...panes.map((p) => p.last)) > QUIET_MS;
      if (quiet || now - check.started > MAX_MS) this.finish(g);
    }, TICK_MS);
    g.check = check;
  }

  /** Output of a tab: part of the answers while its view is being checked. */
  output(tab, bytes) {
    const p = this.mgr.groupOf(tab)?.check?.panes.find((x) => x.tab === tab);
    if (!p || p.raw.length > MAX_CHARS) return;
    p.raw += p.decoder.decode(bytes, { stream: true });
    p.last = performance.now();
  }

  /** Judges the running check of view g, if any. */
  finish(g) {
    const check = g?.check;
    if (!check) return;
    clearInterval(check.timer);
    g.check = null;
    const panes = check.panes.filter((p) => this.mgr.tabs.includes(p.tab))
      .map((p) => ({ tab: p.tab, title: p.title, command: p.command, ...answerOf(p.raw) }));
    g.lastCheck = panes;
    const odd = g.broadcast && !g.bcPaused ? verdict(panes) : null;
    if (!odd) return;
    g.bcPaused = true;
    for (const p of odd) p.tab.bcOdd = p.error;
    this.mgr.arrange();
    const names = odd.map((p) => `„${p.title}“`).join(", ");
    const others = odd.length < panes.length ? ", die anderen Fenster nicht" : ", jedes Fenster anders";
    toast(`Eingabe an alle angehalten: ${names} meldet „${odd[0].error}“${others}. Getippt wird jetzt nur im aktiven Fenster.`, "err", ALERT_MS, [
      { label: "Vergleichen", action: () => this.compare(g) },
      { label: "Weiter an alle (Alt+X)", close: true, action: () => this.resume(g) },
    ]);
  }

  /** Input goes to all windows again; the marks go away. */
  resume(g) {
    this.clearMarks(g);
    this.mgr.arrange();
  }

  /** Broadcast switched off or the view changed: forget the check and the marks. */
  reset(g) {
    if (!g) return;
    if (g.check) clearInterval(g.check.timer);
    g.check = null;
    this.clearMarks(g);
  }

  clearMarks(g) {
    g.bcPaused = false;
    for (const t of this.mgr.tabs) if (t.groupId === g.id) t.bcOdd = "";
  }

  /** The answers of the last input to all, side by side. */
  compare(g) {
    if (!g?.lastCheck?.length) { toast("Noch keine Eingabe an alle zum Vergleichen."); return; }
    const anyTab = this.mgr.tabs.find((t) => t.groupId === g.id);
    showBroadcastCompare(g.lastCheck, {
      paused: !!g.bcPaused,
      resume: () => this.resume(g),
      stop: () => { if (g.broadcast) this.mgr.toggleBroadcast(anyTab); },
    });
  }
}

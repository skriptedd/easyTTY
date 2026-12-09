// Watches "input to all" (Alt+X): after each Enter it collects what every
// window answers and stops the broadcast when some of them report an error
// the others do not (see broadcastCheck.js). The odd windows get marked;
// typing then goes only to the active window until Alt+X resumes.
import { toast } from "./ui.js";
import { MAX_CHARS, MAX_MS, QUIET_MS, SLOW_MS, answerOf, atPrompt, verdict } from "./broadcastCheck.js";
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
    // A second Enter before the answers are complete: the late answers of the
    // first command would land in the check of the second. Judge neither.
    if (g.check) { this.drop(g); return; }
    // vim, top, less: a full-screen program redraws, nothing to compare.
    const plain = (t) => t.term?.buffer.active.type !== "alternate";
    if (!plain(src)) return;
    const panes = [src, ...targets.filter(plain)].map((tab) => ({
      tab, title: tab.title, command: tab.cursorLine(), raw: "", last: 0, decoder: new TextDecoder("utf-8"),
    }));
    const check = { started: performance.now(), panes };
    check.timer = setInterval(() => {
      const now = performance.now();
      // Done when every window is back at its prompt (or has been silent a long
      // time): a device still looking up a name must not count as "no error".
      const done = (p) => p.last && (now - p.last > SLOW_MS || (now - p.last > QUIET_MS && atPrompt(p.raw)));
      if (panes.every(done) || now - check.started > MAX_MS) this.finish(g);
    }, TICK_MS);
    g.check = check;
  }

  /** Forgets the running check of view g without judging it. */
  drop(g) {
    if (g?.check) clearInterval(g.check.timer);
    if (g) g.check = null;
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
    // Only windows still in this view: one closed or moved away meanwhile is not judged.
    const panes = check.panes.filter((p) => this.mgr.tabs.includes(p.tab) && p.tab.groupId === g.id)
      .map((p) => ({ tab: p.tab, title: p.title, command: p.command, ...answerOf(p.raw) }));
    g.lastCheck = panes.map(({ tab, ...answer }) => answer); // no tab kept alive for the compare view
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

  /** Input to all is off for view g (button in the compare view): not resumed. */
  stop(g) {
    if (!g) return;
    g.broadcast = false;
    this.reset(g);
    this.mgr.arrange();
    toast("Eingabe wieder nur ins aktive Fenster.", "ok");
  }

  clearMarks(g) {
    g.bcPaused = false;
    // Also windows that left the view: their "weicht ab" mark must not stay.
    for (const t of this.mgr.tabs) if (t.groupId === g.id || (t.bcOdd && !t.groupId)) t.bcOdd = "";
  }

  /** The answers of the last input to all, side by side. */
  compare(g) {
    if (!g?.lastCheck?.length) { toast("Noch keine Eingabe an alle zum Vergleichen."); return; }
    // "Eingabe an alle aus" really switches it off: toggleBroadcast would resume a paused one.
    showBroadcastCompare(g.lastCheck, {
      paused: !!g.bcPaused,
      resume: () => this.resume(g),
      stop: () => this.stop(g),
    });
  }
}

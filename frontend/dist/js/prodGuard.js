// Production guard: sessions tagged "prod" (or "produktion", "production")
// ask once before commands that change or restart a device go out to them –
// pasted, from a snippet, a task or typed while input goes to all windows.
// Typing into a single prod tab stays as it is.
import { guardedTagOf } from "./tags.js";
import { h, modal } from "./ui.js";

const PROD_TAGS = new Set(["prod", "produktion", "production"]);

// Commands that change a device, save, restart or erase something.
const RISKY = new RegExp("^\\s*(" + [
  "conf(?:ig(?:ure)?)?(?:\\s+t(?:erm(?:inal)?)?)?$", "conf(?:ig(?:ure)?)?\\s+t",
  "wr(?:ite)?(?:\\s+mem(?:ory)?|\\s+erase)?$", "copy\\s+\\S+\\s+(?:startup|running)-config",
  "reload", "reboot", "erase", "delete\\s", "format", "squeeze",
  "no\\s+\\S", "shut(?:down)?$", "clear\\s+", "boot\\s+", "install\\s+", "upgrade\\s+",
  "request\\s+system\\s+(?:reboot|halt|power-off|zeroize)", "commit", "rollback",
  "set\\s+", "system\\s+(?:reboot|reset|shutdown)", "execute\\s+(?:reboot|factoryreset|formatlogdisk)",
  "/system\\s+(?:reboot|reset-configuration|shutdown)",
].join("|") + ")", "i");

/** The session is marked with a guarded tag (default: prod, dmz). */
export function isProd(session) {
  return !!guardedTagOf(session);
}

/** The lines of text that would change, save, restart or erase something. */
export function riskyLines(text) {
  return (text || "").split(/\r?\n|\r/).map((l) => l.trim()).filter((l) => l && !/^[!#]/.test(l) && RISKY.test(l));
}

/**
 * Asks before risky lines go to prod sessions. sessions: the sessions the
 * text goes to; resolves true when there is nothing to ask or the user agreed.
 * Enter does not confirm: the Enter that triggered it must not send it too.
 */
export async function confirmProd({ sessions, text, what }) {
  const prod = (sessions || []).filter(isProd);
  const lines = riskyLines(text);
  if (!prod.length || !lines.length) return true;
  const shown = lines.slice(0, 6);
  const ok = await modal((close) => ({
    head: "Produktion – wirklich senden?",
    danger: true,
    body: h("div", { class: "prod-guard" },
      h("p", {}, `${what} geht an ${prod.length === 1 ? "eine Session" : `${prod.length} Sessions`} mit dem Tag „prod“: `,
        h("b", {}, prod.map((s) => s.name).join(", "))),
      h("p", {}, "Diese Zeilen ändern, speichern oder starten etwas neu:"),
      h("pre", { class: "prod-lines" }, shown.join("\n") + (lines.length > shown.length ? `\n… und ${lines.length - shown.length} weitere` : ""))),
    onKey: (e) => { if (e.key === "Enter") e.preventDefault(); },
    foot: [
      h("button", { class: "btn primary", onclick: () => close(false) }, "Abbrechen"),
      h("button", { class: "btn danger", onclick: () => close(true) }, "Trotzdem senden"),
    ],
  }));
  return ok === true;
}

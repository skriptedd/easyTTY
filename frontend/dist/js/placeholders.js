// Placeholders in snippets and tasks: {{vlan}} is asked once, {{session}},
// {{host}}, {{user}}, {{date}} and {{time}} are filled in per device. The
// same rules as internal/automation/placeholders.go.
import { h, modal, store } from "./ui.js";

const KEY = "easytty.placeholders"; // last values, offered again
const RE = /\{\{\s*([A-Za-z_][A-Za-z0-9_-]*)\s*\}\}/g;
export const BUILTIN = ["session", "host", "user", "date", "time"];

/** The placeholders of text that need a value from the user, in order. */
export function placeholderNames(text) {
  const out = [];
  const seen = new Set();
  for (const m of (text || "").matchAll(RE)) {
    const key = m[1].toLowerCase();
    if (BUILTIN.includes(key) || seen.has(key)) continue;
    seen.add(key);
    out.push(m[1]);
  }
  return out;
}

/** Values of the built-ins for one session (date and time: now). */
export function builtinVars(session) {
  const d = new Date();
  const p = (n) => String(n).padStart(2, "0");
  return {
    session: session?.name || "", host: session?.host || "", user: session?.user || "",
    date: `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`, time: `${p(d.getHours())}:${p(d.getMinutes())}`,
  };
}

/** Fills every placeholder; throws when one has no value (nothing half-filled goes out). */
export function expandPlaceholders(text, vars) {
  const lower = Object.fromEntries(Object.entries(vars).map(([k, v]) => [k.toLowerCase(), v]));
  const missing = [];
  const out = text.replace(RE, (m, name) => {
    const v = lower[name.toLowerCase()];
    if (v === undefined) { missing.push(name); return m; }
    return v;
  });
  if (missing.length) throw new Error(`Platzhalter ohne Wert: {{${[...new Set(missing)].join("}}, {{")}}}`);
  return out;
}

/** Asks for the values of names (last ones prefilled). Resolves to {name: value} or null. */
export function askPlaceholders(names, title = "Werte einsetzen") {
  const last = store.get(KEY, {});
  const inputs = names.map((n) => h("input", { value: last[n] ?? "", spellcheck: "false", "data-name": n }));
  return modal((close) => {
    const ok = () => {
      const vals = {};
      for (const el of inputs) {
        const v = el.value.trim();
        if (!v) { el.focus(); el.classList.add("bad"); return; }
        vals[el.dataset.name] = v;
      }
      store.set(KEY, { ...last, ...vals });
      close(vals);
    };
    return {
      head: title,
      body: h("div", { class: "grid" },
        ...names.map((n, i) => h("label", { class: "field full" }, h("span", {}, `{{${n}}}`), inputs[i])),
        h("p", { class: "full hint" }, `Wird überall im Text eingesetzt. Automatisch gefüllt: ${BUILTIN.map((b) => `{{${b}}}`).join(", ")}.`)),
      onKey: (e) => { if (e.key === "Enter") { e.preventDefault(); ok(); } },
      foot: [
        h("button", { class: "btn", onclick: () => close(null) }, "Abbrechen"),
        h("button", { class: "btn primary", onclick: ok }, "Einsetzen"),
      ],
    };
  });
}

/**
 * Text ready for one session: built-ins filled, the others asked for.
 * Resolves to the text, or null when the user cancelled.
 */
export async function fillForSession(text, session, title) {
  if (!/\{\{\s*[A-Za-z_][A-Za-z0-9_-]*\s*\}\}/.test(text)) return text;
  const names = placeholderNames(text);
  let vals = {};
  if (names.length) {
    vals = await askPlaceholders(names, title);
    if (!vals) return null;
  }
  return expandPlaceholders(text, { ...builtinVars(session), ...vals });
}

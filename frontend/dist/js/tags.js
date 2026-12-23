// Configurable standard tags: colors and command guard (replaces hardcoded prod-only list).

export const DEFAULT_TAGS = [
  { name: "prod", color: "#ef4444", guard: true },
  { name: "dmz", color: "#ec4899", guard: true },
  { name: "staging", color: "#f59e0b", guard: false },
  { name: "core", color: "#3b82f6", guard: false },
  { name: "mgmt", color: "#8b5cf6", guard: false },
  { name: "lab", color: "#22c55e", guard: false },
];

const FALLBACK_GUARD = new Set(["prod", "produktion", "production"]);

let defs = DEFAULT_TAGS.map((t) => ({ ...t }));
let byKey = new Map();

function rebuild() {
  byKey = new Map();
  for (const t of defs) {
    const key = String(t.name || "").trim().replace(/^#+/, "").toLowerCase();
    if (!key || byKey.has(key)) continue;
    byKey.set(key, { name: t.name.trim().replace(/^#+/, ""), color: t.color || "#64748b", guard: !!t.guard });
  }
}
rebuild();

export function setTagDefs(list) {
  defs = Array.isArray(list) ? list.map((t) => ({ name: t.name || "", color: t.color || "#64748b", guard: !!t.guard })) : DEFAULT_TAGS.map((t) => ({ ...t }));
  rebuild();
}

export function getTagDefs() {
  return [...byKey.values()];
}

export function tagDefOf(name) {
  return byKey.get(String(name || "").trim().replace(/^#+/, "").toLowerCase()) || null;
}

/** True if any tag on the session has the risky-command guard enabled. */
export function isGuardedTag(name) {
  const key = String(name || "").trim().replace(/^#+/, "").toLowerCase();
  const d = byKey.get(key);
  if (d) return d.guard;
  return FALLBACK_GUARD.has(key);
}

/** Returns the primary badge tag for a session (guarded tag first, else null). */
export function guardedTagOf(session) {
  for (const raw of session?.tags || []) {
    const key = String(raw || "").trim().replace(/^#+/, "").toLowerCase();
    const d = byKey.get(key);
    if (d?.guard) return d;
    if (!d && FALLBACK_GUARD.has(key)) return { name: raw, color: "#ef4444", guard: true };
  }
  return null;
}

// Device groups: every session gets the colour of its group (switch, router …).
// Same rules as store.GroupOf in Go: the group set on the session, else the
// first group whose name beginnings fit its name or host, else its protocol.
// An old per-session colour (before groups) still shows when no group fits
// by name.

export const PROTOCOL_GROUPS = ["ssh", "serial", "rdp", "local"];

let groups = [];

/** Takes the groups from the settings (call after every load or save). */
export function setGroups(list) {
  groups = Array.isArray(list) ? list.map((g) => ({ ...g })) : [];
}

export const allGroups = () => groups.map((g) => ({ ...g }));
export const deviceGroups = () => allGroups().filter((g) => !PROTOCOL_GROUPS.includes(g.id));
export const groupById = (id) => groups.find((g) => g.id === id) || null;

const words = (text) => {
  const t = (text || "").toLowerCase();
  return t ? [t, ...t.split(/[^\p{L}\p{N}]+/u).filter(Boolean)] : [];
};

/** Whether a name or host fits a group's comma list of name beginnings. */
export function matchesGroup(g, ...texts) {
  const parts = (g.match || "").split(",").map((m) => m.trim().toLowerCase()).filter(Boolean);
  if (!parts.length) return false;
  return texts.some((t) => words(t).some((w) => parts.some((m) => w.startsWith(m))));
}

/** The group that fits a session by name or host, without the one set on it. */
export function matchedGroup(s, list = groups) {
  return list.find((g) => !PROTOCOL_GROUPS.includes(g.id) && matchesGroup(g, s.name, s.host)) || null;
}

const protocolGroup = (s, list) => list.find((g) => g.id === (s.protocol || "ssh")) || null;

/**
 * Group and colour of a session: { group, color, why }, why = "set" | "name" |
 * "legacy" | "protocol". group is null only when even the protocol group is missing.
 */
export function resolve(s, list = groups) {
  const set = s.group ? list.find((g) => g.id === s.group) : null;
  if (set) return { group: set, color: set.color, why: "set" };
  const byName = matchedGroup(s, list);
  if (byName) return { group: byName, color: byName.color, why: "name" };
  const proto = protocolGroup(s, list);
  if (s.color) return { group: proto, color: s.color, why: "legacy" };
  return { group: proto, color: proto?.color || "", why: "protocol" };
}

export const sessionColor = (s) => (s ? resolve(s).color : "");

/** "Switch" or "Switch (automatisch nach Name)" – for tooltips. */
export function groupLabel(s) {
  const r = resolve(s);
  if (!r.group) return "";
  return r.why === "name" ? `${r.group.name} (automatisch nach Name)` : r.why === "legacy" ? `${r.group.name}, eigene Farbe` : r.group.name;
}

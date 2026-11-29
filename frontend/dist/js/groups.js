// Colour and device type of a session. The colour comes only from the
// protocol (SSH, serial, RDP, local). The device type (switch, router …) is
// an icon: the one set on the session, else the first type whose name
// beginnings fit its name or host (store.GroupOf in Go does the same).

export const PROTOCOL_GROUPS = ["ssh", "serial", "telnet", "rdp", "local"];

let groups = [];

/** Takes the groups from the settings (call after every load or save). */
export function setGroups(list) {
  groups = Array.isArray(list) ? list.map((g) => ({ ...g })) : [];
}

export const allGroups = () => groups.map((g) => ({ ...g }));
export const deviceGroups = () => allGroups().filter((g) => !PROTOCOL_GROUPS.includes(g.id));
export const protocolGroups = () => allGroups().filter((g) => PROTOCOL_GROUPS.includes(g.id));
export const groupById = (id) => groups.find((g) => g.id === id) || null;

const words = (text) => {
  const t = (text || "").toLowerCase();
  return t ? [t, ...t.split(/[^\p{L}\p{N}]+/u).filter(Boolean)] : [];
};

/** Whether a name or host fits a type's comma list of name beginnings. */
export function matchesGroup(g, ...texts) {
  const parts = (g.match || "").split(",").map((m) => m.trim().toLowerCase()).filter(Boolean);
  if (!parts.length) return false;
  return texts.some((t) => words(t).some((w) => parts.some((m) => w.startsWith(m))));
}

/** The device type that fits a session by name or host, without the one set on it. */
export function matchedGroup(s, list = groups) {
  return list.find((g) => !PROTOCOL_GROUPS.includes(g.id) && matchesGroup(g, s.name, s.host)) || null;
}

/**
 * { type, proto, color, why }: type = device type or null, proto = protocol
 * group, color = the protocol's colour, why = "set" | "name" | "" (no type).
 */
export function resolve(s, list = groups) {
  const proto = list.find((g) => g.id === (s.protocol || "ssh")) || null;
  const color = proto?.color || "";
  const set = s.group ? list.find((g) => g.id === s.group && !PROTOCOL_GROUPS.includes(g.id)) : null;
  if (set) return { type: set, proto, color, why: "set" };
  const byName = matchedGroup(s, list);
  if (byName) return { type: byName, proto, color, why: "name" };
  return { type: null, proto, color, why: "" };
}

export const sessionColor = (s) => (s ? resolve(s).color : "");

/** "Switch · Seriell" or "Switch (nach Name) · SSH" – for tooltips. */
export function groupLabel(s) {
  const r = resolve(s);
  const type = r.type ? r.type.name + (r.why === "name" ? " (nach Name)" : "") : "";
  return [type, r.proto?.name].filter(Boolean).join(" · ");
}

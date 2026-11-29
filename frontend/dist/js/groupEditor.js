// Device types and protocol colours in the UI: the picker in the session
// editor and the settings block. Colour = protocol, device type = icon.
import { api, errMsg } from "./api.js";
import { PROTOCOL_GROUPS, deviceGroups, matchedGroup, resolve } from "./groups.js";
import { h, icon, toast } from "./ui.js";

// Icons a device type can use (keys of "dev-…" in ui.js ICONS), with labels.
export const DEVICE_ICONS = [
  ["switch", "Switch"], ["router", "Router"], ["firewall", "Firewall"], ["console", "Konsole"],
  ["ap", "WLAN"], ["server", "Server"], ["pc", "PC"], ["printer", "Drucker"], ["device", "Gerät"],
];

const iconBox = (name, color = "") => h("span", { class: "type-ico", style: color ? { color } : {} }, icon("dev-" + name));

/**
 * Device type picker for one session. current() returns the session as typed
 * so far, so "Automatisch" can say which type the name would give.
 * Returns { el, value(), refresh() }.
 */
export function groupSelect(s, current) {
  const auto = h("option", { value: "" }, "Automatisch");
  const select = h("select", {}, auto, deviceGroups().map((g) => h("option", { value: g.id }, g.name)));
  select.value = deviceGroups().some((g) => g.id === s.group) ? s.group : "";
  const preview = h("span", { class: "type-preview" });
  const refresh = () => {
    const now = { ...current(), group: select.value };
    const r = resolve(now);
    const byName = matchedGroup(now);
    auto.textContent = byName ? `Automatisch – ${byName.name} (nach Name)` : "Automatisch – keiner erkannt";
    preview.replaceChildren(r.type ? iconBox(r.type.icon, r.color)
      : h("span", { class: "group-dot", style: { background: r.color || "transparent" } }));
    preview.title = r.proto ? `Farbe kommt vom Protokoll: ${r.proto.name}` : "";
  };
  select.addEventListener("change", refresh);
  refresh();
  return {
    el: h("div", { class: "group-pick" }, preview, select),
    value: () => select.value,
    refresh,
  };
}

const newId = () => "g" + Date.now().toString(36) + Math.random().toString(36).slice(2, 5);

/** Icon chooser: the icon itself plus a quiet select with its name. */
function iconPicker(row, onChange) {
  const shown = h("span", {});
  const select = h("select", { class: "icon-select", title: "Icon" }, DEVICE_ICONS.map(([v, l]) => h("option", { value: v }, l)));
  select.value = row.icon || "device";
  const paint = () => shown.replaceChildren(iconBox(select.value));
  select.addEventListener("change", () => { row.icon = select.value; paint(); onChange?.(); });
  paint();
  return [shown, select];
}

/**
 * Settings block: device types (icon, name, name beginnings) and the colours
 * of the protocols. sessions only feed the counters.
 * Returns { elements, collect() }.
 */
export function groupFields(s, sessions = []) {
  let rows = (s.deviceGroups || []).map((g) => ({ ...g }));
  const typeList = h("div", { class: "group-list" });
  const protoList = h("div", { class: "group-list" });

  const counts = () => {
    const n = new Map();
    for (const x of sessions) {
      const r = resolve(x, rows);
      for (const id of [r.type?.id, r.proto?.id]) if (id) n.set(id, (n.get(id) || 0) + 1);
    }
    return n;
  };
  const counter = (n, id, what) => h("span", { class: "group-count", title: what }, String(n.get(id) || 0));

  const render = () => {
    const n = counts();
    const dev = rows.filter((g) => !PROTOCOL_GROUPS.includes(g.id));
    typeList.replaceChildren(...dev.map((g, k) => {
      const name = h("input", { value: g.name, placeholder: "Name", spellcheck: "false", class: "group-name" });
      name.addEventListener("input", () => { g.name = name.value; });
      const match = h("input", { value: g.match || "", placeholder: "Namensanfänge, z. B. sw, is", spellcheck: "false", class: "group-match" });
      match.addEventListener("change", () => { g.match = match.value; render(); });
      const i = rows.indexOf(g);
      return h("div", { class: "group-type" },
        h("div", { class: "group-line" }, ...iconPicker(g), name, match,
          counter(n, g.id, "Sessions dieses Typs"),
          h("button", {
            class: "btn", type: "button", title: "Nach oben (passen mehrere Typen, gewinnt der obere)", disabled: k === 0,
            onclick: () => { const j = rows.indexOf(dev[k - 1]); [rows[j], rows[i]] = [rows[i], rows[j]]; rows = [...rows]; render(); },
          }, "↑"),
          h("button", {
            class: "btn danger", type: "button", title: "Typ löschen (seine Sessions zeigen wieder das Protokoll-Icon)",
            onclick: () => { rows = rows.filter((x) => x !== g); render(); },
          }, "✕")));
    }));
    protoList.replaceChildren(...rows.filter((g) => PROTOCOL_GROUPS.includes(g.id)).map((g) => {
      const color = h("input", { type: "color", value: g.color, title: "Farbe" });
      color.addEventListener("input", () => { g.color = color.value.toLowerCase(); });
      return h("div", { class: "group-line" }, color, h("span", { class: "group-proto" }, g.name), counter(n, g.id, "Sessions mit diesem Protokoll"));
    }));
  };
  render();

  return {
    elements: [
      h("div", { class: "full hint" }, "Farbe = Protokoll. Der Gerätetyp ist das Icon im Baum: fest gewählt im Session-Editor, sonst der erste Typ, dessen Namensanfang zum Namen oder Host passt („sw“ trifft „sw01“ und „core-sw1“), sonst das Protokoll-Icon."),
      h("div", { class: "full" }, protoList),
      h("div", { class: "field full" }, h("span", {}, "Gerätetypen")),
      h("div", { class: "full" }, typeList),
      h("div", { class: "full share-row" },
        h("button", { class: "btn", type: "button", onclick: () => {
          const dev = rows.filter((g) => !PROTOCOL_GROUPS.includes(g.id));
          rows = [...dev, { id: newId(), name: "", icon: "device", match: "" }, ...rows.filter((g) => PROTOCOL_GROUPS.includes(g.id))];
          render();
          typeList.querySelectorAll(".group-name")[dev.length]?.focus();
        } }, "+ Gerätetyp"),
        h("button", { class: "btn", type: "button", onclick: async () => {
          try { rows = (await api.DefaultDeviceGroups()).map((g) => ({ ...g })); render(); } catch (e) { toast(errMsg(e), "err"); }
        } }, "Standard wiederherstellen")),
    ],
    collect: () => {
      const unnamed = rows.find((g) => !g.name.trim());
      if (unnamed) throw new Error("Gerätetyp ohne Namen – bitte benennen oder löschen.");
      return {
        deviceGroups: rows.map((g) => (PROTOCOL_GROUPS.includes(g.id)
          ? { id: g.id, name: g.name, color: g.color }
          : { id: g.id, name: g.name.trim(), icon: g.icon || "device", match: (g.match || "").trim() })),
      };
    },
  };
}

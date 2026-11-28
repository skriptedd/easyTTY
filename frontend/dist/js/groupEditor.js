// Device groups in the UI: the picker in the session editor and the settings
// block where groups, their colours and name beginnings are kept.
import { api, errMsg } from "./api.js";
import { PROTOCOL_GROUPS, deviceGroups, matchedGroup, resolve } from "./groups.js";
import { h, toast } from "./ui.js";

const dot = (color) => h("span", { class: "group-dot", style: { background: color || "transparent" } });

/**
 * Picker for one session. current() returns the session as typed so far, so
 * "Automatisch" can say which group the name would give.
 * Returns { el, value(), refresh() }.
 */
export function groupSelect(s, current) {
  const auto = h("option", { value: "" }, "Automatisch");
  const select = h("select", {}, auto, deviceGroups().map((g) => h("option", { value: g.id }, g.name)));
  select.value = deviceGroups().some((g) => g.id === s.group) ? s.group : "";
  const swatch = dot("");
  const note = h("span", { class: "hint group-note" });
  const refresh = () => {
    const now = { ...current(), group: select.value, color: "" };
    const r = resolve(now);
    const byName = matchedGroup(now);
    auto.textContent = `Automatisch – ${byName ? `${byName.name} (nach Name)` : r.group?.name || "nach Protokoll"}`;
    swatch.style.background = r.color || "transparent";
    note.textContent = s.color && !s.group ? "Die alte Einzelfarbe dieser Session wird beim Speichern durch die Gruppenfarbe ersetzt." : "";
  };
  select.addEventListener("change", refresh);
  refresh();
  return {
    el: h("div", { class: "group-pick" }, swatch, select, note),
    value: () => select.value,
    refresh,
  };
}

const newId = () => "g" + Date.now().toString(36) + Math.random().toString(36).slice(2, 5);

/**
 * Settings block: one row per group (colour, name, name beginnings), protocol
 * groups last and fixed. sessions only feed the counters.
 * Returns { elements, collect() }.
 */
export function groupFields(s, sessions = []) {
  let rows = (s.deviceGroups || []).map((g) => ({ ...g }));
  const list = h("div", { class: "group-list" });
  const legacy = sessions.filter((x) => x.color && !x.group).length;

  const counts = () => {
    const n = new Map();
    for (const x of sessions) {
      const id = resolve(x, rows).group?.id;
      if (id) n.set(id, (n.get(id) || 0) + 1);
    }
    return n;
  };

  const render = () => {
    const n = counts();
    const dev = rows.filter((g) => !PROTOCOL_GROUPS.includes(g.id));
    const proto = rows.filter((g) => PROTOCOL_GROUPS.includes(g.id));
    const line = (g, fixed) => {
      const color = h("input", { type: "color", value: g.color, title: "Farbe" });
      color.addEventListener("input", () => { g.color = color.value.toLowerCase(); });
      const name = h("input", { value: g.name, placeholder: "Name", spellcheck: "false", class: "group-name", disabled: fixed });
      name.addEventListener("input", () => { g.name = name.value; });
      const match = fixed
        ? h("span", { class: "hint group-match" }, "alle übrigen Sessions mit diesem Protokoll")
        : h("input", { value: g.match || "", placeholder: "Namensanfänge, z. B. sw, is", spellcheck: "false", class: "group-match" });
      if (!fixed) match.addEventListener("change", () => { g.match = match.value; render(); });
      const i = rows.indexOf(g);
      const k = dev.indexOf(g);
      return h("div", { class: "group-line" }, color, name, match,
        h("span", { class: "group-count", title: "Sessions in dieser Gruppe" }, String(n.get(g.id) || 0)),
        fixed ? h("span", { class: "group-gap" }) : h("button", {
          class: "btn", type: "button", title: "Nach oben (bei Treffern mehrerer Gruppen gewinnt die obere)", disabled: k === 0,
          onclick: () => { const j = rows.indexOf(dev[k - 1]); [rows[j], rows[i]] = [rows[i], rows[j]]; rows = [...rows]; render(); },
        }, "↑"),
        fixed ? h("span", { class: "group-gap" }) : h("button", {
          class: "btn danger", type: "button", title: "Gruppe löschen (ihre Sessions fallen auf Automatisch zurück)",
          onclick: () => { rows = rows.filter((x) => x !== g); render(); },
        }, "✕"));
    };
    list.replaceChildren(
      ...dev.map((g) => line(g, false)),
      h("div", { class: "hint group-sep" }, "Ohne passende Gruppe nach Protokoll:"),
      ...proto.map((g) => line(g, true)));
  };
  render();

  const cleanup = legacy ? h("button", { class: "btn", type: "button", onclick: async (e) => {
    try {
      const done = await api.PatchSessions("", true, { color: "" });
      toast(`Alte Einzelfarben bei ${done} Session(s) entfernt.`, "ok");
      e.currentTarget.remove();
    } catch (err) { toast(errMsg(err), "err"); }
  } }, `Alte Einzelfarben entfernen (${legacy})`) : null;

  return {
    elements: [
      h("div", { class: "full" }, list),
      h("div", { class: "full share-row" },
        h("button", { class: "btn", type: "button", onclick: () => {
          const dev = rows.filter((g) => !PROTOCOL_GROUPS.includes(g.id));
          rows = [...dev, { id: newId(), name: "", color: "#4fb3ff", match: "" }, ...rows.filter((g) => PROTOCOL_GROUPS.includes(g.id))];
          render();
          list.querySelectorAll(".group-name")[dev.length]?.focus();
        } }, "+ Gruppe"),
        h("button", { class: "btn", type: "button", onclick: async () => {
          try { rows = (await api.DefaultDeviceGroups()).map((g) => ({ ...g })); render(); } catch (e) { toast(errMsg(e), "err"); }
        } }, "Standard wiederherstellen"),
        cleanup),
      h("div", { class: "full hint" }, "Jede Session bekommt die Farbe ihrer Gruppe: fest gewählt im Session-Editor (oder per „Für alle Sessions ändern“), sonst die erste Gruppe, deren Namensanfang zum Namen oder Host passt (z. B. „sw“ trifft „sw01“ und „core-sw1“), sonst ihr Protokoll."),
    ],
    collect: () => {
      const unnamed = rows.find((g) => !g.name.trim());
      if (unnamed) throw new Error("Gerätegruppe ohne Namen – bitte benennen oder löschen.");
      return { deviceGroups: rows.map((g) => ({ id: g.id, name: g.name.trim(), color: g.color, match: (g.match || "").trim() })) };
    },
  };
}

// "Für alle Sessions ändern": one change for every session of a folder (or of
// the whole tree) – user, password, SSH login, key, keepalive, device type, tags.
import { api, errMsg } from "./api.js";
import { parseTags } from "./dialogs.js";
import { deviceGroups } from "./groups.js";
import { h, modal, toast } from "./ui.js";

/** Sessions of a folder ("" = top level), with subfolders if recursive. */
function inScope(tree, folderId, recursive) {
  const ids = new Set([folderId]);
  if (recursive) {
    for (let grew = true; grew;) {
      grew = false;
      for (const f of tree.folders) if ((ids.has(f.parentId) || (folderId === "" && f.parentId === "")) && !ids.has(f.id)) { ids.add(f.id); grew = true; }
    }
  }
  return tree.sessions.filter((s) => ids.has(s.folderId));
}

/**
 * Opens the dialog for a folder (null = "Alle Sessions", the global level).
 * Resolves with the number of changed sessions, or 0 when cancelled.
 */
export function editManySessions(folder, tree) {
  const folderId = folder ? folder.id : "";
  const scopeName = folder ? `Ordner „${folder.name}“` : "Alle Sessions";
  const rows = [];
  // A row: checkbox "change this" + the input; typing ticks the box.
  const row = (label, input, note = "", watch = true) => {
    const on = h("input", { type: "checkbox" });
    const tick = () => { on.checked = true; update(); };
    if (watch) {
      input.addEventListener("input", tick);
      input.addEventListener("change", tick);
    }
    on.addEventListener("change", update);
    rows.push(on);
    return { on, el: h("div", { class: "bulk-row" }, h("label", { class: "check" }, on, h("span", {}, label, note ? h("span", { class: "muted" }, " · " + note) : null)), input) };
  };

  const user = h("input", { placeholder: "z. B. admin", spellcheck: "false" });
  const password = h("input", { type: "password", placeholder: "leer lassen = gespeicherte Passwörter entfernen" });
  const auth = h("select", {},
    h("option", { value: "auto" }, "Automatisch (Agent, Schlüssel, Passwort)"),
    h("option", { value: "password" }, "Passwort"),
    h("option", { value: "key" }, "Schlüsseldatei"),
    h("option", { value: "agent" }, "SSH-Agent"));
  const keyPath = h("input", { placeholder: "~/.ssh/id_ed25519", spellcheck: "false" });
  const keepAlive = h("input", { type: "number", min: 0, value: 30 });
  const group = h("select", {},
    h("option", { value: "" }, "Automatisch (nach Name)"),
    deviceGroups().map((g) => h("option", { value: g.id }, g.name)));
  const userRow = row("Benutzer", user, "SSH, Seriell, RDP · Lines wie :6 bleiben");
  const pwRow = row("Passwort", password, "verschlüsselt gespeichert");
  const authRow = row("Anmeldung", auth, "nur SSH");
  const keyRow = row("Schlüsseldatei", keyPath, "nur SSH");
  const kaRow = row("Keepalive (Sekunden)", keepAlive, "nur SSH");
  const groupRow = row("Gerätetyp", group, "Icon im Baum");
  const identity = h("select", {}, h("option", { value: "" }, "Keine (eigene Felder, Ordner-Vorgaben)"),
    (tree.identities || []).map((n) => h("option", { value: n.id }, `${n.name}${n.user ? ` (${n.user})` : ""}`)));
  const identityRow = row("Anmeldedaten", identity, "SSH, Seriell, Telnet, RDP");
  const addTags = h("input", { placeholder: "z. B. prod, halle3", spellcheck: "false" });
  const removeTags = h("input", { placeholder: "z. B. alt", spellcheck: "false" });
  const addTagsRow = row("Tags hinzufügen", addTags, "mit Komma getrennt");
  const removeTagsRow = row("Tags entfernen", removeTags, "mit Komma getrennt");
  const recursive = h("input", { type: "checkbox", checked: true });
  const count = h("p", { class: "hint" });

  function update() {
    const list = inScope(tree, folderId, recursive.checked);
    const by = (p) => list.filter((s) => (s.protocol || "ssh") === p).length;
    const parts = [["SSH", by("ssh")], ["Seriell", by("serial")], ["Telnet", by("telnet")], ["RDP", by("rdp")], ["Lokal", by("local")]].filter(([, n]) => n).map(([l, n]) => `${n} ${l}`);
    count.textContent = `Betrifft ${list.length} Session${list.length === 1 ? "" : "s"}${parts.length ? ` (${parts.join(", ")})` : ""}. Nur angehakte Felder werden geändert.`;
    okBtn.disabled = !list.length || !rows.some((r) => r.checked);
  }
  recursive.addEventListener("change", update);
  const okBtn = h("button", { class: "btn primary" }, "Übernehmen");

  return modal((close) => {
    okBtn.onclick = async () => {
      const p = {};
      if (userRow.on.checked) p.user = user.value.trim();
      if (pwRow.on.checked) p.password = password.value;
      if (authRow.on.checked) p.auth = auth.value;
      if (keyRow.on.checked) p.keyPath = keyPath.value.trim();
      if (kaRow.on.checked) p.keepAlive = Math.max(0, parseInt(keepAlive.value, 10) || 0);
      if (groupRow.on.checked) p.group = group.value;
      if (identityRow.on.checked) p.identityId = identity.value;
      if (addTagsRow.on.checked) p.addTags = parseTags(addTags.value);
      if (removeTagsRow.on.checked) p.removeTags = parseTags(removeTags.value);
      try {
        const n = await api.PatchSessions(folderId, recursive.checked, p);
        toast(`${n} Session${n === 1 ? "" : "s"} geändert.`, "ok");
        close(n);
      } catch (e) {
        toast(errMsg(e), "err");
      }
    };
    setTimeout(update, 0);
    return {
      head: `Für alle Sessions ändern – ${scopeName}`,
      wide: true,
      body: h("div", { class: "bulk" },
        identityRow.el, userRow.el, pwRow.el, authRow.el, keyRow.el, kaRow.el, groupRow.el, addTagsRow.el, removeTagsRow.el,
        h("label", { class: "check" }, recursive, folder ? "Unterordner einbeziehen" : "Auch Sessions in Ordnern (sonst nur oberste Ebene)"),
        count),
      foot: [h("button", { class: "btn", onclick: () => close(0) }, "Abbrechen"), okBtn],
    };
  }).then((n) => n || 0);
}

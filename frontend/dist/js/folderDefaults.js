// Folder defaults (login, key, jump host) handed down to the SSH and serial
// sessions inside, like groups in Termius. store.FolderDefaults in Go does the
// real work when connecting; this shows and edits them.
import { api, errMsg } from "./api.js";
import { h, modal, toast } from "./ui.js";
import { identityPicker } from "./identities.js";

/**
 * What a session would take from its identity and folders (same order as
 * store sources in Go): { user, startCommand, keyPath, jumpId: {value, from} | null,
 * password: {from} | null }, from = "Ordner Halle 3" or "Anmeldedaten Admin".
 */
export function inheritedFor(folderId, folders, selfId = "", identities = [], identityId = "", ownUser = "") {
  const byId = new Map(folders.map((f) => [f.id, f]));
  const ids = new Map(identities.map((i) => [i.id, i]));
  const sources = [];
  const identity = (id) => {
    const n = id && ids.get(id);
    if (n) sources.push({ from: "Anmeldedaten " + n.name, user: n.user, keyPath: n.keyPath, password: n.hasPassword });
  };
  identity(identityId);
  if (sources[0]) sources[0].own = true; // picked for this session (telnet takes only such a password)
  for (let f = byId.get(folderId), n = 0; f && n < 100; f = byId.get(f.parentId), n++) {
    const d = f.defaults || {};
    sources.push({ from: "Ordner " + f.name, user: d.user, startCommand: d.startCommand, keyPath: d.keyPath, jumpId: d.jumpId, password: f.hasPassword });
    identity(d.identityId);
  }
  const out = { user: null, startCommand: null, keyPath: null, jumpId: null, password: null };
  for (const src of sources) {
    for (const k of ["user", "startCommand", "keyPath"]) if (!out[k] && src[k]) out[k] = { value: src[k], from: src.from };
    if (!out.jumpId && src.jumpId && src.jumpId !== selfId) out.jumpId = { value: src.jumpId, from: src.from };
  }
  // A password only goes with its own user (or a source naming no user), as in Go.
  const user = ownUser || out.user?.value || "";
  const pw = sources.find((src) => src.password && (!src.user || src.user === user));
  if (pw) out.password = { from: pw.from, own: !!pw.own };
  return out;
}

/** Tooltip line for a folder with defaults ("" without). */
export function defaultsSummary(f, sessions) {
  const d = f.defaults || {};
  const jump = d.jumpId ? sessions.find((s) => s.id === d.jumpId)?.name || "?" : "";
  const parts = [d.identityId && "Anmeldedaten", d.user && `Benutzer ${d.user}`, f.hasPassword && "Passwort", d.startCommand && "Startbefehl", d.keyPath && "Schlüssel", jump && `Sprung-Host ${jump}`].filter(Boolean);
  return parts.length ? "Vorgaben für Sessions darin: " + parts.join(", ") : "";
}

/** Sessions below a folder (subfolders included) that defaults can reach. */
function reached(folder, tree) {
  const ids = new Set([folder.id]);
  for (let grew = true; grew;) {
    grew = false;
    for (const f of tree.folders) if (ids.has(f.parentId) && !ids.has(f.id)) { ids.add(f.id); grew = true; }
  }
  return tree.sessions.filter((s) => ids.has(s.folderId) && !s.noInherit && ["ssh", "serial", "telnet", ""].includes(s.protocol || ""));
}

/** The dialog behind "Ordner-Vorgaben…". Resolves with true when saved. */
export function editFolderDefaults(folder, tree) {
  const d = folder.defaults || {};
  const above = inheritedFor(folder.parentId, tree.folders, "", tree.identities || []);
  const hintOf = (x, fallback) => (x ? `geerbt: ${x.value || "ja"} (${x.from})` : fallback);
  const user = h("input", { value: d.user || "", placeholder: hintOf(above.user, "z. B. admin"), spellcheck: "false" });
  const password = h("input", { type: "password", placeholder: folder.hasPassword ? "gespeichert – leer lassen zum Behalten" : above.password ? `geerbt (${above.password.from})` : "optional" });
  const clearPw = h("input", { type: "checkbox" });
  const keyPath = h("input", { value: d.keyPath || "", placeholder: hintOf(above.keyPath, "optional, z. B. ~/.ssh/id_ed25519"), spellcheck: "false" });
  const keyBtn = h("button", { class: "btn", type: "button", onclick: async () => {
    const p = await api.PickKeyFile().catch(() => "");
    if (p) keyPath.value = p;
  } }, "…");
  const jumps = tree.sessions.filter((x) => (x.protocol || "ssh") === "ssh").sort((a, b) => a.name.localeCompare(b.name, "de"));
  const aboveJump = above.jumpId ? tree.sessions.find((s) => s.id === above.jumpId.value)?.name : "";
  const jump = h("select", {}, h("option", { value: "" }, aboveJump ? `Geerbt (${above.jumpId.from}): ${aboveJump}` : "Keiner"),
    jumps.map((x) => h("option", { value: x.id }, `${x.name} (${x.host})`)));
  jump.value = d.jumpId || "";
  const startCommand = h("textarea", { rows: 2, spellcheck: "false", placeholder: above.startCommand ? `geerbt (${above.startCommand.from}): ${above.startCommand.value.replace(/\n/g, " · ")}` : "z. B. terminal length 0  (eine Zeile pro Befehl)" }, d.startCommand || "");
  const identity = identityPicker(tree.identities || [], d.identityId);
  const n = reached(folder, tree).length;

  return modal((close) => ({
    head: `Ordner-Vorgaben – ${folder.name}`,
    wide: true,
    body: h("div", { class: "grid" },
      h("div", { class: "full hint" }, `Gilt für die SSH-, Telnet- und seriellen Sessions in diesem Ordner und seinen Unterordnern (jetzt ${n}), wo das Feld in der Session leer ist. Ein eigener Wert der Session gewinnt, ebenso Vorgaben eines tieferen Ordners. Schlüssel und Sprung-Host gelten nur für SSH. Gespeicherte Sessions bleiben unverändert.`),
      h("div", { class: "field full" }, h("span", {}, "Anmeldedaten (für Felder, die hier leer bleiben)"), identity.el),
      h("label", { class: "field" }, h("span", {}, "Benutzer"), user),
      h("label", { class: "field" }, h("span", {}, "Passwort (verschlüsselt)"), password),
      folder.hasPassword ? h("label", { class: "check full" }, clearPw, "Gespeichertes Ordner-Passwort entfernen") : null,
      h("label", { class: "field full" }, h("span", {}, "Startbefehl – nach dem Login, sobald der Prompt da ist"), startCommand),
      h("label", { class: "field full" }, h("span", {}, "Schlüsseldatei (nur SSH)"), h("div", { class: "row" }, keyPath, keyBtn)),
      h("label", { class: "field full" }, h("span", {}, "Sprung-Host (nur SSH)"), jump)),
    foot: [
      h("button", { class: "btn", onclick: () => close(false) }, "Abbrechen"),
      h("button", { class: "btn primary", onclick: async () => {
        const pw = folder.hasPassword && clearPw.checked ? "" : password.value ? password.value : null;
        try {
          await api.SaveFolderDefaults(folder.id, { user: user.value.trim(), startCommand: startCommand.value, keyPath: keyPath.value.trim(), jumpId: jump.value, identityId: identity.value() }, pw);
          toast(`Vorgaben für „${folder.name}“ gespeichert.`, "ok");
          close(true);
        } catch (e) { toast(errMsg(e), "err"); }
      } }, "Speichern"),
    ],
  })).then((v) => !!v);
}

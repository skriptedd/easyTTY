// Saved credentials ("Anmeldedaten", Termius: identities): a user with
// password and/or key, kept once and used by many sessions and folders.
import { api, errMsg } from "./api.js";
import { confirmDialog, h, modal, toast } from "./ui.js";

/** Who uses an identity: sessions directly and folders as their default. */
function usage(id, tree) {
  const sessions = tree.sessions.filter((s) => s.identityId === id).length;
  const folders = tree.folders.filter((f) => f.defaults?.identityId === id).length;
  return { sessions, folders, text: [sessions && `${sessions} Session${sessions === 1 ? "" : "s"}`, folders && `${folders} Ordner`].filter(Boolean).join(", ") || "nicht verwendet" };
}

/** Edit one identity (null = new). Resolves with the saved identity or null. */
export function editIdentity(identity) {
  const n = identity || { id: "", name: "", user: "", keyPath: "" };
  const name = h("input", { value: n.name, placeholder: "z. B. Netzwerk-Admin", autofocus: true });
  const user = h("input", { value: n.user, placeholder: "z. B. admin", spellcheck: "false" });
  const password = h("input", { type: "password", placeholder: n.hasPassword ? "gespeichert – leer lassen zum Behalten" : "optional" });
  const clearPw = h("input", { type: "checkbox" });
  const keyPath = h("input", { value: n.keyPath || "", placeholder: "optional, nur SSH, z. B. ~/.ssh/id_ed25519", spellcheck: "false" });
  const keyBtn = h("button", { class: "btn", type: "button", onclick: async () => {
    const p = await api.PickKeyFile().catch(() => "");
    if (p) keyPath.value = p;
  } }, "…");
  return modal((close) => {
    const save = async () => {
      const pw = n.hasPassword && clearPw.checked ? "" : password.value ? password.value : null;
      try {
        close(await api.SaveIdentity({ id: n.id, name: name.value, user: user.value, keyPath: keyPath.value }, pw));
      } catch (e) { toast(errMsg(e), "err"); }
    };
    return {
      head: n.id ? `Anmeldedaten – ${n.name}` : "Neue Anmeldedaten",
      body: h("div", { class: "grid" },
        h("label", { class: "field full" }, h("span", {}, "Name"), name),
        h("label", { class: "field" }, h("span", {}, "Benutzer"), user),
        h("label", { class: "field" }, h("span", {}, "Passwort (verschlüsselt)"), password),
        n.hasPassword ? h("label", { class: "check full" }, clearPw, "Gespeichertes Passwort entfernen") : null,
        h("label", { class: "field full" }, h("span", {}, "Schlüsseldatei"), h("div", { class: "row" }, keyPath, keyBtn)),
        h("div", { class: "full hint" }, "Gilt für alle Sessions und Ordner, die diese Anmeldedaten verwenden, für jedes Feld, das die Session selbst leer lässt. Ändert sich das Passwort, hier einmal ändern.")),
      foot: [
        h("button", { class: "btn", onclick: () => close(null) }, "Abbrechen"),
        h("button", { class: "btn primary", onclick: save }, "Speichern"),
      ],
      onKey: (e) => { if (e.key === "Enter" && e.ctrlKey) { e.preventDefault(); save(); } },
    };
  }).then((v) => v || null);
}

/** The list behind "Anmeldedaten verwalten…". Resolves when closed (true = changed). */
export async function manageIdentities() {
  let changed = false;
  const list = h("div", { class: "identity-list" });
  const render = async () => {
    let tree;
    try { tree = await api.GetTree(); } catch (e) { toast(errMsg(e), "err"); return; }
    const all = (tree.identities || []).slice().sort((a, b) => a.name.localeCompare(b.name, "de"));
    list.replaceChildren(...all.map((n) => {
      const u = usage(n.id, tree);
      return h("div", { class: "identity-row" },
        h("div", { class: "identity-main" },
          h("div", { class: "identity-name" }, n.name),
          h("div", { class: "hint" }, [n.user || "ohne Benutzer", n.hasPassword && "Passwort", n.keyPath && "Schlüssel", u.text].filter(Boolean).join(" · "))),
        h("button", { class: "btn", type: "button", onclick: async () => { if (await editIdentity(n)) { changed = true; render(); } } }, "Bearbeiten"),
        h("button", { class: "btn danger", type: "button", title: "Löschen", onclick: async () => {
          const msg = u.sessions || u.folders ? `„${n.name}“ wird von ${u.text} verwendet. Die nehmen dann wieder ihre eigenen Felder bzw. die Ordner-Vorgaben.` : `„${n.name}“ löschen?`;
          if (!(await confirmDialog({ title: "Anmeldedaten löschen", message: msg, ok: "Löschen", danger: true }))) return;
          try { await api.DeleteIdentity(n.id); changed = true; render(); } catch (e) { toast(errMsg(e), "err"); }
        } }, "✕"));
    }));
    if (!all.length) list.append(h("p", { class: "hint" }, "Noch keine Anmeldedaten. Lege z. B. „Netzwerk-Admin“ mit Benutzer und Passwort an und wähle sie in Sessions oder als Ordner-Vorgabe."));
  };
  await render();
  await modal((close) => ({
    head: "Anmeldedaten",
    wide: true,
    body: h("div", {}, list),
    foot: [
      h("button", { class: "btn left", type: "button", onclick: async () => { if (await editIdentity(null)) { changed = true; render(); } } }, "+ Neue Anmeldedaten"),
      h("button", { class: "btn primary", onclick: () => close(true) }, "Fertig"),
    ],
  }));
  return changed;
}

/**
 * Picker for a session or folder: select plus "Verwalten…", which refreshes it.
 * Returns { el, select, value() }.
 */
export function identityPicker(identities, current, onChange) {
  const select = h("select", {});
  const fill = (list, value) => {
    select.replaceChildren(h("option", { value: "" }, "Keine"),
      ...list.slice().sort((a, b) => a.name.localeCompare(b.name, "de")).map((n) => h("option", { value: n.id }, `${n.name}${n.user ? ` (${n.user})` : ""}`)));
    select.value = list.some((n) => n.id === value) ? value : "";
  };
  let list = identities || [];
  fill(list, current || "");
  select.addEventListener("change", () => onChange?.(list));
  const manage = h("button", { class: "btn", type: "button", title: "Anmeldedaten anlegen und ändern", onclick: async () => {
    if (!(await manageIdentities())) return;
    list = (await api.GetTree().catch(() => ({ identities: list }))).identities || [];
    fill(list, select.value);
    onChange?.(list);
  } }, "Verwalten…");
  return { el: h("div", { class: "row" }, select, manage), select, value: () => select.value, list: () => list };
}

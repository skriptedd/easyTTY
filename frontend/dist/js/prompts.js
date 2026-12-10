// Backend prompts: host key confirmation, password, passphrase, username.
import { api, errMsg } from "./api.js";
import { h, modal, toast } from "./ui.js";

const openPrompts = new Map(); // id -> { close, ev }

const sameHostKey = (a, b) => a.kind === "hostkey" && b.kind === "hostkey" &&
  a.hostKey.host === b.hostKey.host && a.hostKey.fingerprint === b.hostKey.fingerprint;

function field(label, input, cls = "") {
  return h("label", { class: "field " + cls }, h("span", {}, label), input);
}

export function handlePrompt(ev, tabTitle) {
  const inputs = (ev.fields || []).map((f, i) => h("input", {
    type: f.secret ? "password" : "text",
    value: f.value || "",
    autofocus: i === 0,
    spellcheck: "false",
  }));
  const isHostKey = ev.kind === "hostkey";
  const openedAt = Date.now();
  const p = modal((close) => {
    openPrompts.set(ev.id, { close, ev });
    const answer = (ok) => close({ ok, values: inputs.map((i) => i.value) });
    const body = [];
    if (tabTitle) body.push(h("p", { class: "hint" }, "Tab: " + tabTitle));
    if (ev.message) body.push(h("p", { style: { whiteSpace: "pre-line" } }, ev.message));
    if (isHostKey) {
      // Focus sits on the fingerprint (not on "Vertrauen"): Enter then goes through onKey and its delay.
      body.push(h("div", { class: "fp", tabindex: "-1", autofocus: true },
        h("div", {}, h("b", {}, "Host: "), ev.hostKey.host),
        h("div", {}, h("b", {}, "Typ: "), ev.hostKey.keyType),
        h("div", {}, h("b", {}, "Fingerprint: "), ev.hostKey.fingerprint)));
      const k = ev.hostKey;
      if (k.changed && k.oldFingerprint) {
        body.push(h("div", { class: "fp old" },
          h("div", {}, h("b", {}, "Bisher gespeichert: "), `${k.oldKeyType} ${k.oldFingerprint}`),
          h("div", {}, h("b", {}, "Aus: "), k.oldSource)));
        body.push(h("p", { class: "hint" }, "Neu aufgesetzt, Server ersetzt oder hat die IP gewechselt (DHCP)? Dann ist das normal: „Neuen Schlüssel speichern“ ersetzt den alten, danach fragt easyTTY nicht mehr."));
      }
    }
    ev.fields?.forEach((f, i) => body.push(field(f.label || "Eingabe", inputs[i])));
    return {
      head: ev.title || "Eingabe",
      danger: isHostKey && ev.hostKey.changed,
      sticky: true,
      body: h("div", { class: "grid" }, h("div", { class: "full" }, body)),
      foot: [
        h("button", { class: "btn", onclick: () => answer(false) }, "Abbrechen"),
        h("button", { class: "btn primary" + (isHostKey && ev.hostKey.changed ? " danger" : ""), onclick: () => answer(true) },
          isHostKey ? (ev.hostKey.changed ? "Neuen Schlüssel speichern" : "Vertrauen & verbinden") : "OK"),
      ],
      onKey: (e) => {
        // An Enter still meant for the terminal must not trust a host key unread.
        if (e.key !== "Enter" || (isHostKey && ev.hostKey.changed)) return;
        if (Date.now() - openedAt < 800 || !e.target.closest?.(".modal")) { e.preventDefault(); return; }
        if (e.target.tagName === "BUTTON") return; // the focused button handles its own Enter
        e.preventDefault();
        answer(true);
      },
    };
  });
  p.then((res) => {
    openPrompts.delete(ev.id);
    api.AnswerPrompt(ev.id, !!res?.ok, res?.values || []).catch((e) => toast(errMsg(e), "err"));
    // Several tiles to the same host ask in parallel: one "trust" answers all
    // prompts for exactly this host and fingerprint.
    if (res?.ok && isHostKey) {
      for (const other of [...openPrompts.values()]) {
        if (sameHostKey(other.ev, ev)) other.close({ ok: true, values: [] });
      }
    }
  });
}

export function cancelPrompt(id) {
  openPrompts.get(id)?.close(undefined);
}

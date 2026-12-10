// The TLS tab of the capture dialog: the TLS connections of the capture, a
// key file to open them (key log or the server's RSA key) and what went
// through a decrypted connection.
import { api, errMsg } from "./api.js";
import { fmtSize, h, toast } from "./ui.js";
import { fmtTime, tlsServer, tlsSummary } from "./captureView.js";

/** Builds the tab. show(summary) fills it for a newly opened capture;
 * onKeys(summary) runs after a key file opened more. */
export function tlsView(onKeys = () => {}) {
  let seq = 0;
  const info = h("div", { class: "hint cap-file" });
  const keyBtn = h("button", { class: "btn", type: "button", onclick: () => loadKeys() }, "Schlüssel laden…");
  const help = h("div", { class: "hint" },
    "Entschlüsseln geht mit einer Keylog-Datei (Browser oder Programm mit SSLKEYLOGFILE, alle TLS-Versionen) ",
    "oder mit dem privaten RSA-Schlüssel des Servers (PEM, nur ohne Forward Secrecy). Die Schlüssel bleiben nur im Speicher.");
  const list = h("div", { class: "cap-list" });
  const detail = h("div", { class: "cap-detail cap-msgs", hidden: true });
  const el = h("div", { class: "cap-packets", hidden: true }, h("div", { class: "cap-top" }, info, keyBtn), help, list, detail);

  async function refresh(summary) {
    const my = ++seq;
    info.textContent = tlsSummary(summary);
    try {
      const sessions = await api.CaptureTLS();
      if (my !== seq) return;
      list.replaceChildren(head(), ...sessions.map(row));
      detail.hidden = true;
    } catch (e) {
      toast("TLS: " + errMsg(e), "error");
    }
  }

  async function loadKeys() {
    keyBtn.disabled = true;
    try {
      const sum = await api.CaptureKeys("");
      if (!sum) return;
      await refresh(sum);
      onKeys(sum);
      const n = sum.decrypted;
      toast(n ? `${n} TLS-Verbindung${n === 1 ? "" : "en"} entschlüsselt.` : "Der Schlüssel passt zu keiner Verbindung.", n ? "info" : "error");
    } catch (e) {
      toast("Schlüssel: " + errMsg(e), "error");
    } finally {
      keyBtn.disabled = false;
    }
  }

  const head = () => h("div", { class: "cap-row tls-row head" },
    ["Zeit", "Client", "Server", "TLS", "Zustand"].map((t) => h("span", {}, t)));

  const row = (s) => h("div", {
    class: "cap-row tls-row", tabindex: 0,
    title: s.decrypted ? "Klicken: Inhalt anzeigen" : s.status,
    onclick: (e) => openSession(s, e.currentTarget),
    onkeydown: (e) => { if (e.key === "Enter") openSession(s, e.currentTarget); },
  },
  h("span", { class: "t" }, fmtTime(s.t)),
  h("span", { class: "a" }, s.client),
  h("span", { class: "a", title: tlsServer(s) }, tlsServer(s)),
  h("span", { title: s.cipher }, [s.version, s.alpn].filter(Boolean).join(" · ")),
  h("span", { class: s.decrypted ? "i ok" : "i", title: s.status }, s.decrypted ? `entschlüsselt · ${fmtSize(s.bytes)}` : s.status));

  async function openSession(s, rowEl) {
    list.querySelectorAll(".cap-row.on").forEach((r) => r.classList.remove("on"));
    rowEl.classList.add("on");
    const top = h("div", { class: "cap-section" }, [s.client, "→", tlsServer(s), "·", s.version, s.cipher].filter(Boolean).join(" "));
    if (!s.decrypted) {
      detail.replaceChildren(top, h("div", { class: "hint" }, s.status));
      detail.hidden = false;
      return;
    }
    try {
      const msgs = await api.CaptureTLSMessages(s.id);
      detail.replaceChildren(top, ...(msgs.length ? msgs.map(message) : [h("div", { class: "hint" }, "Keine Nutzdaten.")]));
      detail.hidden = false;
      detail.scrollTop = 0;
    } catch (e) {
      toast("TLS: " + errMsg(e), "error");
    }
  }

  return { el, show: refresh };
}

function message(m) {
  const meta = [`${fmtTime(m.t)} s`, m.stream ? `Stream ${m.stream}` : "", m.note].filter(Boolean).join(" · ");
  return h("div", { class: "cap-msg" },
    h("div", { class: "cap-msg-head" },
      h("span", { class: "dir", title: m.c2s ? "vom Client" : "vom Server" }, m.c2s ? "→" : "←"),
      h("span", { class: "title" }, m.title),
      h("span", { class: "muted" }, meta)),
    m.headers && m.headers.length
      ? h("details", {}, h("summary", {}, `Kopfzeilen (${m.headers.length})`), h("pre", { class: "cap-hex" }, m.headers.join("\n")))
      : null,
    m.body ? h("pre", { class: m.hex ? "cap-hex" : "cap-body" }, m.body) : null);
}

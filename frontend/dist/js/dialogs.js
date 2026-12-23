// Session editor; re-exports prompts and settings dialogs for existing callers.
import { api, errMsg } from "./api.js";
import { h, icon, modal, toast } from "./ui.js";
import { inheritedFor } from "./folderDefaults.js";
import { identityPicker } from "./identities.js";
import { groupSelect } from "./groupEditor.js";
import { getTagDefs, tagDefOf } from "./tags.js";
import { SHELLS } from "./sessionInfo.js";

export { cancelPrompt, handlePrompt } from "./prompts.js";
export { editSettings, firstRunSetup } from "./settingsDialog.js";

const BAUDS = [1200, 2400, 4800, 9600, 19200, 38400, 57600, 115200, 230400];

/** "COM6 – USB Serial Port · FTDI ★" (★ = typical console cable). */
export function portLabel(p) {
  const parts = [p.description, p.vendor].filter(Boolean).join(" · ");
  return `${p.name}${parts ? " – " + parts : ""}${p.console ? "  ★ Konsolenkabel" : ""}`;
}

/** Prefer a console cable (FTDI, Prolific, CH340, Cisco …) over other serial devices. */
function defaultPort(ports) {
  return (ports.find((p) => p.console) || ports[0] || { name: "" }).name;
}

function field(label, input, cls = "") {
  return h("label", { class: "field " + cls }, h("span", {}, label), input);
}

/** Flattened folder list with indentation for <select>. */
export function folderOptions(folders, selected) {
  const byParent = new Map();
  for (const f of folders) {
    if (!byParent.has(f.parentId)) byParent.set(f.parentId, []);
    byParent.get(f.parentId).push(f);
  }
  const out = [h("option", { value: "", selected: selected === "" }, "(Oberste Ebene)")];
  const walk = (parent, depth) => {
    const kids = (byParent.get(parent) || []).sort((a, b) => a.name.localeCompare(b.name));
    for (const f of kids) {
      out.push(h("option", { value: f.id, selected: f.id === selected }, "\u00A0\u00A0".repeat(depth + 1) + f.name));
      walk(f.id, depth + 1);
    }
  };
  walk("", 0);
  return out;
}

/**
 * Opens the session editor. Resolves with {session, connect} or null.
 * sessions: all saved sessions (to pick a jump host from).
 */
export async function editSession(initial, folders, sessions = [], identities = []) {
  const s = {
    protocol: "ssh", port: 22, auth: "auto", baud: 9600, dataBits: 8, parity: "none", stopBits: "1",
    keepAlive: 30, color: "", folderId: "", ...initial,
  };
  const ports = await api.ListSerialPorts().catch(() => []);

  const name = h("input", { value: s.name || "", placeholder: "z. B. core-sw1", autofocus: true });
  const nameHint = h("div", { class: "hint" });
  let nameTimer = 0;
  const showNameHint = () => {
    clearTimeout(nameTimer);
    nameTimer = setTimeout(async () => {
      const typed = name.value.trim();
      const formatted = typed ? await api.FormatSessionName(typed).catch(() => typed) : "";
      nameHint.textContent = formatted && formatted !== typed ? `Wird nach Namensschema gespeichert als: ${formatted}` : "";
    }, 150);
  };
  name.addEventListener("input", showNameHint);
  showNameHint();
  const folder = h("select", {}, folderOptions(folders, s.folderId || ""));
  const host = h("input", { value: s.host || "", placeholder: "10.0.0.1 oder host.example", spellcheck: "false" });
  // Only an SSH session's own port: switching a telnet or RDP session to SSH must not keep 23 or 3389.
  const port = h("input", { value: s.protocol === "ssh" || !s.protocol ? s.port || 22 : 22, type: "number", min: 1, max: 65535 });
  const user = h("input", { value: s.protocol === "ssh" || !s.protocol ? s.user || "" : "", placeholder: "admin · Konsolenserver: admin:6", spellcheck: "false",
    title: "Konsolenserver: Benutzer:Port, z. B. admin:6 für das Gerät an Port 6" });
  const auth = h("select", {},
    h("option", { value: "auto" }, "Automatisch (Agent, Schlüssel, Passwort)"),
    h("option", { value: "password" }, "Passwort"),
    h("option", { value: "key" }, "Schlüsseldatei"),
    h("option", { value: "agent" }, "SSH-Agent"),
  );
  auth.value = s.auth;
  const keyPath = h("input", { value: s.keyPath || "", placeholder: "~/.ssh/id_ed25519", spellcheck: "false" });
  const keyBtn = h("button", { class: "btn", type: "button", onclick: async () => {
    const p = await api.PickKeyFile().catch(() => "");
    if (p) keyPath.value = p;
  } }, "…");
  const password = h("input", { type: "password", placeholder: s.hasPassword ? "gespeichert – leer lassen zum Behalten" : "optional" });
  const savePw = h("input", { type: "checkbox", checked: true });
  password.addEventListener("input", () => { if (password.value) savePw.checked = true; });
  const clearPw = h("input", { type: "checkbox" });
  const keepAlive = h("input", { value: s.keepAlive, type: "number", min: 0 });
  const jumps = sessions.filter((x) => (x.protocol || "ssh") === "ssh" && x.id !== s.id)
    .sort((a, b) => a.name.localeCompare(b.name, "de"));
  const jump = h("select", {}, h("option", { value: "" }, "Direkt verbinden"),
    jumps.map((x) => h("option", { value: x.id }, `${x.name} (${x.host})`)));
  jump.value = s.jumpId || "";
  const forwards = h("textarea", { rows: 2, spellcheck: "false", placeholder: "8443 10.0.0.1:443   (ein Eintrag pro Zeile: lokaler Port, Ziel)" },
    (s.forwards || []).map((f) => `${f.listen} ${f.host.includes(":") ? `[${f.host}]` : f.host}:${f.port}`).join("\n"));

  // RDP (opens Windows' Remote Desktop): own inputs, the SSH ones stay untouched.
  const isRdp = s.protocol === "rdp";
  const rdpHost = h("input", { value: isRdp ? s.host || "" : "", placeholder: "Servername oder IP", spellcheck: "false" });
  const rdpPort = h("input", { value: isRdp ? s.port || 3389 : 3389, type: "number", min: 1, max: 65535 });
  const rdpUser = h("input", { value: isRdp ? s.user || "" : "", placeholder: "DOMÄNE\\benutzer oder benutzer@domäne", spellcheck: "false" });
  const rdpPw = h("input", { type: "password", placeholder: isRdp && s.hasPassword ? "gespeichert – leer lassen zum Behalten" : "optional – sonst fragt Windows" });
  const rdpClearPw = h("input", { type: "checkbox" });
  const rdpDrives = h("input", { type: "checkbox", checked: !!s.rdpDrives });
  const rdpClip = h("input", { type: "checkbox", checked: !s.rdpNoClipboard });

  const serialPort = h("select", {});
  const portHint = h("div", { class: "hint" });
  let portInfos = ports;
  const fillPorts = (selected) => {
    const opts = portInfos.map((p) => h("option", { value: p.name }, portLabel(p)));
    if (selected && !portInfos.some((p) => p.name === selected)) {
      opts.push(h("option", { value: selected }, `${selected} – nicht angeschlossen`));
    }
    if (!opts.length) opts.push(h("option", { value: "" }, "Kein COM-Port gefunden – Kabel einstecken und neu einlesen"));
    serialPort.replaceChildren(...opts);
    serialPort.value = selected || defaultPort(portInfos);
    showPortHint();
  };
  const showPortHint = () => {
    const p = portInfos.find((x) => x.name === serialPort.value);
    portHint.textContent = !p ? "" : p.console
      ? "Konsolenkabel erkannt."
      : "Achtung: sieht nicht nach einem Konsolenkabel aus" + (p.vendor ? ` (${p.vendor})` : "") + ".";
    portHint.style.color = p && !p.console ? "var(--warn)" : "";
  };
  serialPort.addEventListener("change", showPortHint);
  const refreshPorts = h("button", { class: "btn", type: "button", title: "Ports neu einlesen", onclick: async () => {
    portInfos = await api.ListSerialPorts().catch(() => portInfos);
    fillPorts(serialPort.value);
  } }, icon("refresh"));
  fillPorts(s.serialPort || "");
  const baud = h("input", { value: s.baud, list: "bauds", type: "number" });
  const baudList = h("datalist", { id: "bauds" }, BAUDS.map((b) => h("option", { value: b })));
  const dataBits = h("select", {}, [8, 7, 6, 5].map((b) => h("option", { value: b }, b)));
  dataBits.value = String(s.dataBits);
  const parity = h("select", {}, [["none", "Keine"], ["even", "Gerade"], ["odd", "Ungerade"], ["mark", "Mark"], ["space", "Space"]]
    .map(([v, l]) => h("option", { value: v }, l)));
  parity.value = s.parity;
  const stopBits = h("select", {}, ["1", "1.5", "2"].map((v) => h("option", { value: v }, v)));
  stopBits.value = s.stopBits;

  const logPath = h("input", { value: s.logPath || "", placeholder: "optional, z. B. C:\\Logs\\{session}_{date}.log", spellcheck: "false" });
  const logBtn = h("button", { class: "btn", type: "button", onclick: async () => {
    const p = await api.PickLogFile().catch(() => "");
    if (p) logPath.value = p;
  } }, "…");
  const notes = h("textarea", { spellcheck: "false" }, s.notes || "");
  const tags = tagField(s.tags || [], sessions);
  const logRow = field("Eigener Log-Pfad (optional – sonst automatisches Logging aus den Einstellungen)", h("div", { class: "row" }, logPath, logBtn), "full");

  let protocol = s.protocol;
  let protoHost = () => host.value; // the protocol's own host field, once all exist (below)
  const group = groupSelect(s, () => ({ ...s, name: name.value, host: protoHost(), protocol }));
  [name, host].forEach((el) => el.addEventListener("input", group.refresh));

  const sshBox = h("div", { class: "grid full" },
    field("Host", host), field("Port", port),
    field("Benutzer", user), field("Anmeldung", auth),
    field("Schlüsseldatei", h("div", { class: "row" }, keyPath, keyBtn), "full key-row"),
    field("Passwort", password),
    h("div", { class: "field" }, h("span", {}, "\u00A0"),
      s.hasPassword
        ? h("label", { class: "check" }, clearPw, "Gespeichertes Passwort entfernen")
        : h("label", { class: "check" }, savePw, "Passwort verschlüsselt speichern")),
    field("Keepalive (Sekunden, 0 = aus)", keepAlive),
    field("Sprung-Host (wie ssh -J)", jump),
    field("Port-Weiterleitungen (wie ssh -L)", forwards, "full"),
    h("div", { class: "full hint" }, "Über den Sprung-Host geht die Verbindung durch eine andere gespeicherte SSH-Session, mit deren Anmeldung. Weiterleitungen öffnen 127.0.0.1:Port auf diesem PC, solange die Session verbunden ist."),
  );
  // Console login (optional): answered automatically right after connecting.
  const serialUser = h("input", { value: s.protocol === "serial" ? s.user || "" : "", placeholder: "z. B. admin", spellcheck: "false" });
  const serialPw = h("input", { type: "password", placeholder: s.protocol === "serial" && s.hasPassword ? "gespeichert – leer lassen zum Behalten" : "optional" });
  const serialClearPw = h("input", { type: "checkbox" });
  const serialBox = h("div", { class: "grid full" },
    h("div", { class: "field full" }, h("span", {}, "COM-Port"), h("div", { class: "row" }, serialPort, refreshPorts), portHint),
    field("Baudrate", baud),
    field("Datenbits", dataBits), field("Parität", parity),
    field("Stoppbits", stopBits), baudList,
    h("div", { class: "field full section" }, h("span", {}, "Anmeldung an der Konsole (optional)")),
    field("Benutzer", serialUser), field("Passwort", serialPw),
    s.protocol === "serial" && s.hasPassword ? h("label", { class: "check full" }, serialClearPw, "Gespeichertes Passwort entfernen") : null,
    h("div", { class: "full hint" }, "Nach dem Verbinden tippt easyTTY bei „Username:“/„login:“ den Benutzer und beim folgenden „Password:“ das Passwort (verschlüsselt gespeichert). Nur in den ersten 30 Sekunden – ein späteres „Password:“ (z. B. nach enable) bekommt es nie. Nach einem Timeout: Tab-Rechtsklick → „Anmelden“."),
  );
  // Telnet: host, port and the login at the device's prompt (like a console).
  const isTelnet = s.protocol === "telnet";
  const telnetHost = h("input", { value: isTelnet ? s.host || "" : "", placeholder: "10.0.0.1 oder host.example", spellcheck: "false" });
  const telnetPort = h("input", { value: isTelnet ? s.port || 23 : 23, type: "number", min: 1, max: 65535 });
  // The device type preview reads the host of the chosen protocol (sw01 typed for telnet counts too).
  protoHost = () => (protocol === "telnet" ? telnetHost : protocol === "rdp" ? rdpHost : host).value;
  [telnetHost, rdpHost].forEach((el) => el.addEventListener("input", group.refresh));
  group.refresh();
  const telnetUser = h("input", { value: isTelnet ? s.user || "" : "", placeholder: "z. B. admin", spellcheck: "false" });
  const telnetPw = h("input", { type: "password", placeholder: isTelnet && s.hasPassword ? "gespeichert – leer lassen zum Behalten" : "optional" });
  const telnetClearPw = h("input", { type: "checkbox" });
  const telnetBox = h("div", { class: "grid full" },
    field("Host", telnetHost), field("Port", telnetPort),
    field("Benutzer", telnetUser), field("Passwort", telnetPw),
    isTelnet && s.hasPassword ? h("label", { class: "check full" }, telnetClearPw, "Gespeichertes Passwort entfernen") : null,
    h("div", { class: "full hint warn-hint" }, "Telnet überträgt alles unverschlüsselt, auch das Passwort. Nur für alte Geräte und Konsolenserver im eigenen Netz. Benutzer und Passwort tippt easyTTY wie bei der seriellen Konsole bei „Username:“ und „Password:“ in den ersten 30 Sekunden."),
  );
  // Start command: typed once the device shows its prompt (SSH, serial, telnet).
  const startCommand = h("textarea", { rows: 2, spellcheck: "false", placeholder: "z. B. terminal length 0  (eine Zeile pro Befehl)" }, s.startCommand || "");
  const startRow = field("Startbefehl – nach dem Login, sobald der Prompt da ist (Zeile für Zeile, hält bei abgelehnter Zeile an)", startCommand, "full");
  // Privileged mode: a device that logs in at "sw1>" gets "enable" and this password.
  const enablePw = h("input", { type: "password", autocomplete: "new-password",
    placeholder: s.hasEnable ? "gespeichert – leer lassen zum Behalten" : "optional – für Geräte, die nach dem Login „>“ zeigen" });
  const clearEnable = h("input", { type: "checkbox" });
  const enableRow = h("div", { class: "grid full" },
    field("Enable-Passwort (erhöhte Rechte)", enablePw),
    s.hasEnable ? h("label", { class: "check" }, clearEnable, "Gespeichertes Enable-Passwort entfernen") : h("span"),
    h("div", { class: "full hint" }, "Zeigt das Gerät nach dem Login „>“, sendet easyTTY „enable“ und dieses Passwort – im Tab, in Aufgaben und bei KI-Läufen. Verschlüsselt gespeichert, wird nie geteilt."));
  const rdpBox = h("div", { class: "grid full" },
    field("Host", rdpHost), field("Port", rdpPort),
    field("Benutzer", rdpUser), field("Passwort", rdpPw),
    isRdp && s.hasPassword ? h("label", { class: "check full" }, rdpClearPw, "Gespeichertes Passwort entfernen") : null,
    h("label", { class: "check full" }, rdpClip, "Zwischenablage mit dem Remotedesktop teilen (Kopieren und Einfügen in beide Richtungen)"),
    h("label", { class: "check full" }, rdpDrives, "Lokale Laufwerke im Remotedesktop zeigen"),
    h("div", { class: "full hint" }, "Öffnet als Tab in easyTTY, die Auflösung folgt der Tab-Größe. Das Passwort liegt verschlüsselt in easyTTY und geht direkt an das Remotedesktop-Steuerelement von Windows. Rechtsklick auf die Session → „In eigenem Remotedesktop-Fenster öffnen“ für Vollbild."),
  );
  // A shell on this PC: which one, and where it starts.
  const shell = h("select", {}, SHELLS.map(([v, l]) => h("option", { value: v }, l)));
  shell.value = s.shell || "powershell";
  const startDir = h("input", { value: s.startDir || "", placeholder: "leer = Benutzerordner, z. B. C:\\Skripte", spellcheck: "false" });
  const localBox = h("div", { class: "grid full" },
    field("Shell", shell), field("Startordner", startDir),
    h("div", { class: "full hint" }, "Öffnet die Shell auf diesem PC als Tab. Lokale Tabs bleiben für KI-Zugriff und geplante Aufgaben gesperrt. Ohne gespeicherte Session: Alt+Shift+T."),
  );
  // Folder defaults: what an empty field would take, shown as its placeholder.
  const noInherit = h("input", { type: "checkbox", checked: !!s.noInherit });
  let idents = identities;
  const identity = identityPicker(identities, s.identityId, (list) => { idents = list; paintInherited(); });
  const identityRow = field("Anmeldedaten – gespeicherter Login für mehrere Sessions (eigene Felder gehen vor)", identity.el, "full");
  const inheritRow = h("label", { class: "check full" }, noInherit, "Ordner-Vorgaben nicht verwenden (Benutzer, Passwort, Startbefehl, Schlüssel, Sprung-Host) – gewählte Anmeldedaten gelten weiter");
  const base = { user: user.placeholder, password: password.placeholder, keyPath: keyPath.placeholder, serialUser: serialUser.placeholder, serialPw: serialPw.placeholder,
    telnetUser: telnetUser.placeholder, telnetPw: telnetPw.placeholder, rdpUser: rdpUser.placeholder, rdpPw: rdpPw.placeholder,
    startCommand: startCommand.placeholder, jump: "Direkt verbinden" };
  const paintInherited = () => {
    const own = (protocol === "serial" ? serialUser : protocol === "telnet" ? telnetUser : protocol === "rdp" ? rdpUser : user).value.trim();
    // RDP takes only its own identity: folder defaults are device logins, not the Windows account.
    const inh = inheritedFor(noInherit.checked || protocol === "rdp" ? "" : folder.value, folders, s.id || "", idents, identity.value(), own);
    const from = (x) => ` (${x.from})`;
    user.placeholder = inh.user ? `geerbt: ${inh.user.value}${from(inh.user)}` : base.user;
    serialUser.placeholder = inh.user ? `geerbt: ${inh.user.value}${from(inh.user)}` : base.serialUser;
    telnetUser.placeholder = inh.user ? `geerbt: ${inh.user.value}${from(inh.user)}` : base.telnetUser;
    rdpUser.placeholder = inh.user ? `geerbt: ${inh.user.value}${from(inh.user)}` : base.rdpUser;
    startCommand.placeholder = inh.startCommand ? `geerbt${from(inh.startCommand)}: ${inh.startCommand.value.replace(/\n/g, " · ")}` : base.startCommand;
    if (!s.hasPassword) {
      password.placeholder = inh.password ? `geerbt (${inh.password.from})` : base.password;
      serialPw.placeholder = inh.password ? `geerbt (${inh.password.from})` : base.serialPw;
      // Telnet sends it in clear: a folder's password is not used there, only the session's own login.
      telnetPw.placeholder = inh.password?.own ? `geerbt (${inh.password.from})` : base.telnetPw;
      rdpPw.placeholder = inh.password ? `geerbt (${inh.password.from})` : base.rdpPw;
    }
    keyPath.placeholder = inh.keyPath ? `geerbt: ${inh.keyPath.value}${from(inh.keyPath)}` : base.keyPath;
    const j = inh.jumpId && sessions.find((x) => x.id === inh.jumpId.value);
    jump.options[0].textContent = j ? `Geerbt (${inh.jumpId.from}): ${j.name}` : base.jump;
    const any = Object.values(inheritedFor(folder.value, folders, s.id || "")).some(Boolean);
    identityRow.style.display = ["ssh", "serial", "telnet", "rdp"].includes(protocol) ? "" : "none";
    inheritRow.style.display = any && ["ssh", "serial", "telnet"].includes(protocol) ? "" : "none";
  };
  folder.addEventListener("change", paintInherited);
  [user, serialUser, telnetUser, rdpUser].forEach((el) => el.addEventListener("input", paintInherited));
  noInherit.addEventListener("change", paintInherited);

  const seg = h("div", { class: "seg" },
    h("button", { type: "button", "data-p": "ssh" }, "SSH"),
    h("button", { type: "button", "data-p": "serial" }, "Serial"),
    h("button", { type: "button", "data-p": "telnet" }, "Telnet"),
    h("button", { type: "button", "data-p": "rdp" }, "RDP"),
    h("button", { type: "button", "data-p": "local" }, "Lokal"),
  );
  const sync = () => {
    seg.querySelectorAll("button").forEach((b) => b.classList.toggle("on", b.dataset.p === protocol));
    sshBox.style.display = protocol === "ssh" ? "" : "none";
    serialBox.style.display = protocol === "serial" ? "" : "none";
    rdpBox.style.display = protocol === "rdp" ? "" : "none";
    localBox.style.display = protocol === "local" ? "" : "none";
    telnetBox.style.display = protocol === "telnet" ? "" : "none";
    startRow.style.display = ["ssh", "serial", "telnet"].includes(protocol) ? "" : "none";
    enableRow.style.display = ["ssh", "serial", "telnet"].includes(protocol) ? "" : "none";
    logRow.style.display = protocol === "rdp" ? "none" : "";
    sshBox.querySelector(".key-row").style.display = auth.value === "key" ? "" : "none";
    group.refresh();
    paintInherited();
  };
  // Host, port and user typed for one protocol come along when switching to another.
  const hostFields = { ssh: [host, port, user], telnet: [telnetHost, telnetPort, telnetUser], rdp: [rdpHost, rdpPort, rdpUser], serial: [null, null, serialUser] };
  const carryOver = (from, to) => {
    const a = hostFields[from], b = hostFields[to];
    if (!a || !b) return;
    if (a[0] && b[0] && !b[0].value.trim()) b[0].value = a[0].value;
    if (a[2] && b[2] && !b[2].value.trim()) b[2].value = a[2].value;
  };
  seg.addEventListener("click", (e) => {
    const to = e.target.dataset.p;
    if (!to || to === protocol) return;
    carryOver(protocol, to);
    protocol = to;
    sync();
  });
  auth.addEventListener("change", sync);
  sync();

  const collect = () => ({
    ...initial,
    id: s.id || "",
    name: name.value.trim(),
    folderId: folder.value,
    protocol,
    host: (protocol === "rdp" ? rdpHost : protocol === "telnet" ? telnetHost : host).value.trim(),
    port: protocol === "rdp" ? parseInt(rdpPort.value, 10) || 3389 : protocol === "telnet" ? parseInt(telnetPort.value, 10) || 23 : parseInt(port.value, 10) || 22,
    user: (protocol === "serial" ? serialUser : protocol === "rdp" ? rdpUser : protocol === "telnet" ? telnetUser : user).value.trim(),
    startCommand: ["ssh", "serial", "telnet"].includes(protocol) ? startCommand.value : "",
    rdpDrives: rdpDrives.checked,
    rdpNoClipboard: !rdpClip.checked,
    auth: auth.value,
    keyPath: keyPath.value.trim(),
    keepAlive: Math.max(0, parseInt(keepAlive.value, 10) || 0),
    jumpId: protocol === "ssh" ? jump.value : "",
    forwards: protocol === "ssh" ? parseForwards(forwards.value) : [],
    serialPort: serialPort.value.trim(),
    baud: parseInt(baud.value, 10) || 9600,
    dataBits: parseInt(dataBits.value, 10),
    parity: parity.value,
    stopBits: stopBits.value,
    shell: shell.value,
    startDir: startDir.value.trim(),
    logPath: logPath.value.trim(),
    notes: notes.value,
    tags: tags.value(),
    noInherit: noInherit.checked,
    identityId: ["ssh", "serial", "telnet", "rdp"].includes(protocol) ? identity.value() : "",
    group: group.value(),
    color: "", // the protocol decides the colour
  });

  const pwArg = () => {
    if (protocol === "serial") {
      if (s.hasPassword && serialClearPw.checked) return "";
      return serialPw.value ? serialPw.value : null;
    }
    if (protocol === "telnet") {
      if (isTelnet && s.hasPassword && telnetClearPw.checked) return "";
      return telnetPw.value ? telnetPw.value : null;
    }
    if (protocol === "rdp") {
      if (isRdp && s.hasPassword && rdpClearPw.checked) return "";
      return rdpPw.value ? rdpPw.value : null;
    }
    if (protocol !== "ssh") return null;
    if (s.hasPassword && clearPw.checked) return "";
    if (password.value && (s.hasPassword || savePw.checked)) return password.value;
    return null;
  };

  return modal((close) => {
    const save = async (connect) => {
      try {
        const saved = await api.SaveSession(collect(), pwArg());
        const device = ["ssh", "serial", "telnet"].includes(protocol);
        if (device && enablePw.value) await api.SetEnablePassword(saved.id, enablePw.value);
        else if ((s.hasEnable && clearEnable.checked) || (s.hasEnable && !device)) await api.SetEnablePassword(saved.id, "");
        close({ session: saved, connect });
      } catch (e) {
        toast(errMsg(e), "err");
      }
    };
    return {
      head: s.id ? "Session bearbeiten" : "Neue Session",
      wide: true,
      sticky: true,
      body: h("div", { class: "grid" },
        h("label", { class: "field" }, h("span", {}, "Name"), name, nameHint), field("Ordner", folder),
        h("div", { class: "field full" }, h("span", {}, "Protokoll"), seg),
        identityRow, sshBox, serialBox, telnetBox, rdpBox, localBox, startRow, enableRow, inheritRow,
        logRow,
        field("Gerätetyp (Icon im Baum – die Farbe kommt vom Protokoll)", group.el, "full"),
        field("Tags (mit Komma getrennt – filtern den Baum über alle Ordner)", tags.el, "full"),
        field("Notizen", notes, "full"),
      ),
      foot: [
        h("button", { class: "btn", onclick: () => close(null) }, "Abbrechen"),
        h("button", { class: "btn", onclick: () => save(false) }, "Speichern"),
        h("button", { class: "btn primary", title: "Strg+Enter", onclick: () => save(true) }, "Speichern & verbinden"),
      ],
      onKey: (e) => { if (e.key === "Enter" && e.ctrlKey) { e.preventDefault(); save(true); } },
    };
  }).then((v) => v || null);
}

/** "prod, halle3" into ["prod", "halle3"] (the backend cleans the rest). */
export const parseTags = (text) => text.split(",").map((t) => t.trim().replace(/^#+/, "")).filter(Boolean);

/**
 * Tags input plus the tags other sessions already use, one click adds one.
 * Returns { el, value() }.
 */
function tagField(own, sessions) {
  const input = h("input", { value: own.join(", "), placeholder: "z. B. prod, lab, core", spellcheck: "false" });
  const used = new Map();
  for (const d of getTagDefs()) used.set(d.name.toLowerCase(), d.name);
  for (const x of sessions) for (const t of x.tags || []) if (!used.has(t.toLowerCase())) used.set(t.toLowerCase(), t);
  const chips = h("div", { class: "tag-suggest" });
  const paint = () => {
    const have = new Set(parseTags(input.value).map((t) => t.toLowerCase()));
    chips.replaceChildren(...[...used].filter(([k]) => !have.has(k)).slice(0, 30).map(([, t]) => {
      const def = tagDefOf(t);
      const dot = def ? h("span", { class: "tag-dot", style: { background: def.color } }) : null;
      return h("button", {
        type: "button", class: "tag-chip", title: "Hinzufügen",
        onclick: () => { input.value = [...parseTags(input.value), t].join(", "); paint(); },
      }, dot, "#" + t);
    }));
  };
  input.addEventListener("input", paint);
  paint();
  return { el: h("div", {}, input, chips), value: () => parseTags(input.value) };
}

/**
 * Reads "8443 10.0.0.1:443" lines (also "8443:host:443", IPv6 in brackets)
 * into forwards; throws with the line that cannot be read.
 */
function parseForwards(text) {
  const out = [];
  for (const raw of text.split("\n")) {
    const line = raw.trim();
    if (!line) continue;
    const m = line.match(/^(\d{1,5})[\s:]+(\[[^\]]+\]|[^\s:\[\]]+):(\d{1,5})$/);
    if (!m) throw new Error(`Weiterleitung „${line}“ nicht lesbar. Beispiel: 8443 10.0.0.1:443`);
    out.push({ listen: +m[1], host: m[2].replace(/^\[|\]$/g, ""), port: +m[3] });
  }
  return out;
}

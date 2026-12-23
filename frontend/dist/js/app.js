// App bootstrap: wires sidebar, tabs, dialogs and keyboard shortcuts.
import { api, errMsg, events } from "./api.js";
import { applyDomI18n, isEn, setLang } from "./i18n.js";
import { exampleFolderId, removeExampleTree } from "./tutorial.js";
import { cancelPrompt, editSession, editSettings, firstRunSetup, handlePrompt } from "./dialogs.js";
import { editLayout } from "./layoutEditor.js";
import { editManySessions } from "./bulkEdit.js";
import { editFolderDefaults } from "./folderDefaults.js";
import { initFirmware, openFirmware } from "./firmware.js";
import { initPing, openPing } from "./ping.js";
import { openSubnet } from "./subnet.js";
import { openCapture } from "./capture.js";
import { fillForSession } from "./placeholders.js";
import { confirmProd } from "./prodGuard.js";
import { setTagDefs } from "./tags.js";
import { editTask, initTasks, openTasks } from "./tasks.js";
import { initMcp } from "./mcp.js";
import { exportShare, importShare } from "./share.js";
import { StatusPanel } from "./statusPanel.js";
import { showShortcuts } from "./shortcuts.js";
import { showFiles } from "./files.js";
import { DRAG_TYPE, SessionTree } from "./tree.js";
import { checkNow, initUpdates, showVersion } from "./update.js";
import { manageSnippets, snippetMenu } from "./snippets.js";
import { askAddSessions, askNewFolder, askTargetFolder, putSessions } from "./folderSessions.js";
import { TAB_DRAG, TabManager } from "./tabs.js";
import { confirmDialog, contextMenu, h, icon, inputDialog, makeSplitter, modal, setDragActive, store, toast } from "./ui.js";
import { GLOBAL_IN_FIELDS, keyAction } from "./keys.js";
import { SHELLS, sessionHow } from "./sessionInfo.js";
import { sessionColor, setGroups } from "./groups.js";

const $ = (id) => document.getElementById(id);

let settings = null;
let tree = null;
let tabs = null;
let treeData = { folders: [], sessions: [] };
let statusPanel = null;

async function reloadTree() {
  try {
    treeData = await api.GetTree();
    tree.set(treeData);
    tabs?.setFolders(treeData.folders, treeData.sessions);
    renderRecent();
    renderDemoBar();
  } catch (e) {
    toast("Sessions laden: " + errMsg(e), "err");
  }
}

function connect(session, sftp = false, { join = false } = {}) {
  const tab = tabs.openSession(session, { sftp, join });
  setTimeout(reloadTree, 300); // lastUsed changed
  return tab;
}

/** Opens sessions as tiles next to anchor and leaves the keyboard in the tree for the next one. */
function openBeside(anchor, sessions) {
  let first = anchor;
  for (const s of sessions) {
    const tab = connect(s, false, { join: false });
    if (first && tab && tabs.addToView(tab, first)) tabs.activate(tab.id);
    first ||= tab;
  }
  requestAnimationFrame(() => tree.el.focus());
}

const joinLayout = (sessions) => openBeside(tabs.layoutAnchor(), sessions);
const newBlock = (sessions) => openBeside(null, sessions);

/** RDP sessions open in Windows' Remote Desktop, not in a tab. */
async function connectRDP(s) {
  try {
    await api.ConnectRDP(s.id);
    toast(`Remotedesktop zu ${s.host} wird geöffnet …`, "ok");
    setTimeout(reloadTree, 300);
  } catch (e) { toast("Remotedesktop: " + errMsg(e), "err"); }
}

function quickConnect(target) {
  const t = target.trim();
  if (t) tabs.open({ target: t });
}

/** An unsaved shell on this PC in a new tab (Alt+P, button in the top bar). */
function openLocal(shell) {
  tabs.open({ local: shell });
}

async function newSession(folderId = "", preset = {}) {
  const res = await editSession({ folderId, ...preset }, treeData.folders, treeData.sessions, treeData.identities);
  if (!res) return;
  await reloadTree();
  tree.select("session", res.session.id);
  if (res.connect) connect(res.session);
}

/** Quick-connect tab → saved session; the open tab keeps running and adopts it. */
async function saveTabAsSession(tab) {
  const t = tab.quickTarget || {};
  const host = t.host || tab.target;
  const res = await editSession({ name: host, host, user: t.user || "", port: t.port || 22 }, treeData.folders, treeData.sessions, treeData.identities);
  if (!res) return;
  tab.adoptSession(res.session);
  await reloadTree();
  tree.select("session", res.session.id);
  toast(`Session „${res.session.name}“ gespeichert.`, "ok");
  if (res.connect && tab.state !== "connected") tab.connect();
}

async function editExisting(s) {
  const res = await editSession(s, treeData.folders, treeData.sessions, treeData.identities);
  if (!res) return;
  await reloadTree();
  if (res.connect) connect(res.session);
}

/** Alt+N: a folder where the keyboard is, in the SFTP browser or in the session tree. */
function newFolderHere() {
  const tab = tabs.current();
  if (tab?.sftp && tab.sftp.el.contains(document.activeElement)) { tab.sftp.mkdirHere(); return; }
  newFolder(tree.folderForNew());
}

/** New folder; asks right away which sessions go in (preselect: ids already ticked). */
async function newFolder(parentId = "", preselect = []) {
  const res = await askNewFolder(treeData, parentId, preselect);
  if (!res) return;
  let f;
  try { f = await api.SaveFolder({ id: "", name: res.name, parentId }); } catch (e) { toast(errMsg(e), "err"); return; }
  if (parentId) tree.toggle(parentId, true);
  if (res.ids.length) {
    tree.toggle(f.id, true);
    await putSessions(res.ids, f.id, res.mode);
  }
  await reloadTree();
  tree.select("folder", f.id);
}

/** Copies or moves sessions into a folder and opens it in the tree. */
async function intoFolder(ids, folderId, mode) {
  if (folderId) tree.toggle(folderId, true);
  if (await putSessions(ids, folderId, mode)) await reloadTree();
}

async function addSessionsTo(folder) {
  const res = await askAddSessions(treeData, folder);
  if (res) await intoFolder(res.ids, folder.id, res.mode);
}

async function sessionsToFolder(list) {
  const res = await askTargetFolder(treeData, list);
  if (res) await intoFolder(list.map((s) => s.id), res.folderId, res.mode);
}

async function renameFolder(f) {
  const name = await inputDialog({ title: "Ordner umbenennen", label: "Name", value: f.name, ok: "Umbenennen" });
  if (!name || name === f.name) return;
  try { await api.SaveFolder({ ...f, name }); await reloadTree(); } catch (e) { toast(errMsg(e), "err"); }
}

/** All sessions inside a folder and its subfolders. */
function sessionsInFolder(folderId) {
  const ids = new Set([folderId]);
  for (let grew = true; grew;) {
    grew = false;
    for (const f of treeData.folders) if (ids.has(f.parentId) && !ids.has(f.id)) { ids.add(f.id); grew = true; }
  }
  return treeData.sessions.filter((s) => ids.has(s.folderId));
}

/** Subnet calculator; a network from it opens in the ping tool without auto-starting. */
function openSubnetCalc() {
  openSubnet({ ping: (preset) => openPing(typeof preset === "string" ? { spec: preset, autoStart: false } : preset) });
}

/** Pings every host of a folder (with subfolders); serial and local sessions have none. */
function pingFolder(f) {
  const hosts = [...new Set(sessionsInFolder(f.id).map((s) => (s.host || "").trim()).filter(Boolean))];
  if (!hosts.length) { toast(`In „${f.name}“ gibt es keine Session mit Adresse.`); return; }
  openPing({ spec: hosts.join("\n"), title: f.name });
}

async function removeItem(type, item) {
  if (type === "folder") return removeFolder(item);
  const ok = await confirmDialog({
    title: "Session löschen",
    message: `Session „${item.name}“ löschen? Ein gespeichertes Passwort wird mit gelöscht.`,
    ok: "Löschen",
    danger: true,
  });
  if (!ok) return;
  act(api.DeleteSession, item.id);
}

/** Folder with sessions: ask whether they go too or move one level up. */
async function removeFolder(f) {
  const inside = sessionsInFolder(f.id);
  if (!inside.length) {
    if (await confirmDialog({ title: "Ordner löschen", message: `Leeren Ordner „${f.name}“ löschen?`, ok: "Löschen", danger: true })) act(api.DeleteFolder, f.id, false);
    return;
  }
  const n = inside.length;
  const choice = await modal((close) => ({
    head: "Ordner löschen",
    danger: true,
    body: h("div", {},
      h("p", {}, `„${f.name}“ enthält ${n} Session${n === 1 ? "" : "s"} (mit Unterordnern):`),
      h("div", { class: "del-list" }, inside.slice(0, 12).map((s) => h("div", {}, s.name)), n > 12 ? h("div", { class: "muted" }, `… und ${n - 12} weitere`) : null),
      h("p", { class: "hint" }, "„Nur Ordner“: die Sessions wandern eine Ebene nach oben. Beim Mitlöschen gehen auch ihre gespeicherten Passwörter verloren."),
      f.defaults || f.hasPassword ? h("p", { class: "hint warn-hint" }, "Die Ordner-Vorgaben (Login, Passwort, Startbefehl, Sprung-Host) gehen mit dem Ordner verloren – Sessions, die sie geerbt haben, melden sich danach nicht mehr damit an.") : null),
    foot: [
      h("button", { class: "btn left", onclick: () => close(null) }, "Abbrechen"),
      h("button", { class: "btn", onclick: () => close("keep") }, "Nur Ordner"),
      h("button", { class: "btn primary danger", onclick: () => close("all") }, `Mit ${n} Session${n === 1 ? "" : "s"} löschen`),
    ],
  }));
  if (choice) act(api.DeleteFolder, f.id, choice === "all");
}

/** Several marked sessions (Ctrl/Shift+click). */
async function removeSessions(list) {
  const n = list.length;
  const ok = await confirmDialog({
    title: `${n} Sessions löschen`,
    message: `${list.slice(0, 10).map((s) => s.name).join(", ")}${n > 10 ? ` … und ${n - 10} weitere` : ""} löschen? Gespeicherte Passwörter werden mit gelöscht.`,
    ok: `${n} löschen`,
    danger: true,
  });
  if (ok) act(api.DeleteSessions, list.map((s) => s.id));
}

function sessionsMenu(list, x, y) {
  const n = list.length;
  contextMenu(x, y, [
    { label: `${n} Sessions verbinden`, action: () => list.forEach((s) => connect(s)) },
    { label: `${n} Sessions in eine geteilte Ansicht`, disabled: n > 6, action: () => {
      const first = connect(list[0], false, { join: false });
      list.slice(1).forEach((s) => { const t = connect(s, false, { join: false }); if (first && t) tabs.addToView(t, first); });
      if (first) tabs.activate(first.id);
    } },
    { label: "In Ordner kopieren / verschieben…", action: () => sessionsToFolder(list) },
    { label: "Neuer Ordner mit diesen Sessions…", action: () => newFolder("", list.map((s) => s.id)) },
    { label: "In Oberste Ebene verschieben", action: () => intoFolder(list.map((s) => s.id), "", "move") },
    "-",
    { label: `${n} Sessions löschen`, hint: "Entf", danger: true, action: () => removeSessions(list) },
  ]);
}

async function act(fn, ...args) {
  try { await fn(...args); await reloadTree(); } catch (e) { toast(errMsg(e), "err"); }
}

function sessionMenu(s, x, y) {
  contextMenu(x, y, [
    { label: "Verbinden", hint: "Enter", action: () => connect(s) },
    s.protocol === "rdp"
      ? { label: "In eigenem Remotedesktop-Fenster öffnen", action: () => connectRDP(s) }
      : { label: "Mit SFTP-Browser verbinden", disabled: s.protocol !== "ssh", action: () => connect(s, true) },
    { label: "Befehle ausführen / planen…", disabled: s.protocol === "rdp" || s.protocol === "local", action: () => editTask({ name: `Befehle auf ${s.name}`, sessionIds: [s.id] }) },
    ...(s.host ? [{ label: "Dauerping starten", action: () => openPing({ mode: "watch", targets: [s.host], title: s.name }) }] : []),
    "-",
    { label: "Bearbeiten…", hint: "F2", action: () => editExisting(s) },
    { label: "Duplizieren", action: () => act(api.DuplicateSession, s.id) },
    { label: "In Ordner kopieren / verschieben…", action: () => sessionsToFolder([s]) },
    { label: "In Oberste Ebene verschieben", disabled: !s.folderId, action: () => act(api.MoveSession, s.id, "") },
    { label: "Exportieren zum Teilen…", action: () => exportShare({ sessionIds: [s.id], label: `Session „${s.name}“` }) },
    "-",
    { label: "Löschen", hint: "Entf", danger: true, action: () => removeItem("session", s) },
  ]);
}

/** After an import: sessions and maybe settings changed. */
async function afterImport() {
  await reloadTree();
  settings = await api.GetSettings();
  applyTheme();
  tabs.applySettings(settings);
  applyGroups();
}

async function runImport() {
  if (await importShare()) await afterImport();
}

function openLayout(folder) {
  tabs.openLayout(folder, new Map(treeData.sessions.map((s) => [s.id, s])));
  setTimeout(reloadTree, 300);
}

async function setupLayout(folder) {
  const res = await editLayout(folder, treeData.sessions);
  if (!res) return;
  await reloadTree();
  if (res.folder.layout) {
    toast(`Layout für „${folder.name}“ gespeichert – ▶ am Ordner öffnet es.`, "ok");
    if (res.open) openLayout(res.folder);
  } else toast("Layout entfernt.");
}

function folderMenu(f, x, y) {
  contextMenu(x, y, [
    { label: "Hineinzoomen", hint: "Enter", action: () => tree.setFocus(f.id) },
    { label: "Fenster-Layout öffnen", disabled: !f.layout, action: () => openLayout(f) },
    { label: f.layout ? "Fenster-Layout bearbeiten…" : "Fenster-Layout einrichten…", action: () => setupLayout(f) },
    "-",
    { label: "Neue Session hier…", action: () => newSession(f.id) },
    { label: "Sessions hinzufügen…", action: () => addSessionsTo(f) },
    { label: "Neuer Unterordner…", action: () => newFolder(f.id) },
    { label: "Alle verbinden", action: () => treeData.sessions.filter((s) => s.folderId === f.id).forEach((s) => connect(s)) },
    { label: "Ordner anpingen", action: () => pingFolder(f) },
    { label: f.defaults || f.hasPassword ? "Ordner-Vorgaben… ✓" : "Ordner-Vorgaben…", action: () => folderDefaults(f) },
    { label: "Für alle Sessions ändern…", action: () => bulkEdit(f) },
    { label: "Umbenennen…", hint: "F2", action: () => renameFolder(f) },
    { label: "In Oberste Ebene verschieben", disabled: !f.parentId, action: () => act(api.MoveFolder, f.id, "") },
    { label: "Ordner exportieren zum Teilen…", action: () => exportShare({ folderIds: [f.id], label: `Ordner „${f.name}“ mit Unterordnern und Layout` }) },
    "-",
    { label: "Ordner löschen", hint: "Entf", danger: true, action: () => removeItem("folder", f) },
  ]);
}

/** Login and jump host a folder hands down to its sessions. */
async function folderDefaults(folder) {
  if (await editFolderDefaults(folder, treeData)) await reloadTree();
}

/** Folder (or null = all sessions): one change for all its sessions. */
async function bulkEdit(folder) {
  if (await editManySessions(folder, treeData)) await reloadTree();
}

function rootMenu(x, y) {
  contextMenu(x, y, [
    { label: "Neue Session…", action: () => newSession(tree.here()) },
    { label: "Neuer Ordner…", action: () => newFolder(tree.here()) },
    { label: "Für alle Sessions ändern…", action: () => bulkEdit(null) },
    "-",
    { label: "Alles exportieren zum Teilen…", action: () => exportShare({ all: true, label: "alle Sessions und Ordner" }) },
    { label: "easyTTY-Export importieren…", action: runImport },
    { label: "PuTTY-Sessions importieren", action: importPutty },
    { label: "SecureCRT-Sessions importieren", action: () => importSecureCRT() },
    { label: "SSH-Config importieren (~/.ssh/config)", action: importSSHConfig },
  ]);
}

/** ~/.ssh/config: hosts become sessions, ProxyJump a jump host. */
async function importSSHConfig() {
  try {
    const r = await api.ImportSSHConfig("");
    if (r.notFound) { toast("Keine SSH-Config gefunden (erwartet unter %USERPROFILE%\\.ssh\\config)."); return; }
    const parts = [`${r.imported} Session(s) importiert`];
    if (r.linked) parts.push(`${r.linked} mit Sprung-Host`);
    if (r.skipped) parts.push(`${r.skipped} schon da`);
    if (r.notes?.length) parts.push(`nicht übernommen: ${r.notes.slice(0, 3).join("; ")}${r.notes.length > 3 ? " …" : ""}`);
    toast(parts.join(", ") + ".", r.imported ? "ok" : "info", 9000);
    await reloadTree();
  } catch (e) { toast("Import: " + errMsg(e), "err"); }
}

async function importPutty() {
  try {
    const r = await api.ImportPutty();
    if (!r.imported && !r.skipped) toast("Keine PuTTY-Sessions gefunden.");
    else toast(`${r.imported} Session(s) importiert${r.skipped ? `, ${r.skipped} übersprungen (Telnet/Raw/leer)` : ""}.`, "ok", 6000);
    await reloadTree();
  } catch (e) { toast("Import: " + errMsg(e), "err"); }
}

/** SecureCRT: finds its Sessions folder itself, otherwise asks for folder or XML export. */
async function importSecureCRT(from = "") {
  try {
    const r = await api.ImportSecureCRT(from);
    if (r.notFound) {
      const pick = await modal((close) => ({
        head: "SecureCRT importieren",
        body: h("div", {},
          h("p", {}, "Auf diesem PC ist kein SecureCRT-Sessions-Ordner zu finden."),
          h("p", { class: "hint" }, "Entweder den Ordner Config\\Sessions wählen (z. B. vom alten PC kopiert) oder in SecureCRT unter Tools → Export Settings eine XML-Datei mit den Sessions erzeugen.")),
        foot: [
          h("button", { class: "btn left", onclick: () => close(null) }, "Abbrechen"),
          h("button", { class: "btn", onclick: () => close("dir") }, "Sessions-Ordner wählen…"),
          h("button", { class: "btn primary", onclick: () => close("xml") }, "XML-Export wählen…"),
        ],
      }));
      if (pick) await importSecureCRT(pick);
      return;
    }
    if (!r.source) return; // dialog cancelled
    const skipped = r.skipped || [];
    const parts = [`${r.imported} Session(s) aus SecureCRT importiert`];
    if (r.existing) parts.push(`${r.existing} schon vorhanden`);
    if (skipped.length) parts.push(`${skipped.length} übersprungen (nur SSH, Seriell und RDP): ${skipped.slice(0, 5).join(", ")}${skipped.length > 5 ? " …" : ""}`);
    toast(parts.join(", ") + ". Passwörter bitte neu eingeben.", r.imported ? "ok" : "", 9000);
    await reloadTree();
  } catch (e) { toast("SecureCRT-Import: " + errMsg(e), "err"); }
}

async function openSettings() {
  const s = await editSettings(settings, importPutty, reloadTree, {
    exportAll: () => exportShare({ all: true, label: "alle Sessions, Ordner und Einstellungen" }),
    exportSettings: () => exportShare({ label: "nur Einstellungen", all: false, settingsOnly: true }),
    importShare: runImport,
    importSecureCRT: () => importSecureCRT(),
    checkUpdate: () => checkNow(() => tabs.tabs.length),
    sessions: treeData.sessions,
  });
  if (!s) {
    // Cancelled, but "Schema jetzt anwenden" may have saved on its own meanwhile.
    settings = await api.GetSettings().catch(() => settings);
    applyGroups(); // "Alte Einzelfarben entfernen" may have changed sessions
    return;
  }
  settings = s;
  applyTheme();
  tabs.applySettings(s);
  applyGroups();
}

/** Sessions dragged onto a device type in the grouped view get that type. */
async function setGroupOf(ids, groupId) {
  const proto = ["ssh", "serial", "telnet", "rdp", "local"].includes(groupId);
  let n = 0;
  try {
    for (const id of ids) {
      const s = treeData.sessions.find((x) => x.id === id);
      if (!s) continue;
      // A protocol group means "no fixed group": the name or protocol decides again.
      await api.SaveSession({ ...s, group: proto ? "" : groupId, color: "" }, null);
      n++;
    }
    toast(`${n} Session${n === 1 ? "" : "s"}: ${proto ? "Gerätetyp wieder automatisch" : "Gerätetyp gesetzt"}.`, "ok");
  } catch (e) { toast("Gruppe setzen: " + errMsg(e), "err"); }
  await reloadTree();
}

/** The two small buttons beside the filter: view (folders/groups) and collapse all. */
function bindTreeTools() {
  const view = $("tree-view");
  const all = $("tree-collapse");
  view.append(icon("tag"));
  all.append(icon("collapse"));
  const paint = () => {
    const groups = tree.view === "groups";
    view.classList.toggle("on", groups);
    view.title = groups ? "Ansicht: nach Gerätetyp – zurück zu Ordnern" : "Nach Gerätetyp anzeigen (Switch, Router …)";
    all.title = tree.anyExpanded() ? "Alle einklappen" : "Alle ausklappen";
  };
  tree.onRender = paint;
  view.addEventListener("click", () => tree.setView(tree.view === "groups" ? "folders" : "groups"));
  all.addEventListener("click", () => tree.toggleAll());
  paint();
}

/** Protocol colours or device types changed: tree, tabs and cards repaint. */
function applyGroups() {
  setGroups(settings.deviceGroups);
  setTagDefs(settings.tags);
  reloadTree();
}

function applyTheme() {
  document.documentElement.dataset.theme = settings.theme;
  setLang(settings.language);
  applyDomI18n();
  renderDemoBar();
}

function renderDemoBar() {
  let bar = document.getElementById("tree-demo-bar");
  const hasDemo = !!exampleFolderId(treeData?.folders || []);
  if (!hasDemo) { bar?.remove(); return; }
  if (!bar) {
    bar = h("div", { id: "tree-demo-bar", class: "tree-demo-bar" });
    $("tree")?.before(bar);
  }
  bar.replaceChildren(
    h("span", {}, isEn() ? "Example folder active" : "Beispiel-Ordner aktiv"),
    h("button", { class: "btn small", type: "button", onclick: async () => {
      if (await removeExampleTree(treeData.folders)) await reloadTree();
    } }, isEn() ? "Remove all ×" : "Mit 1 Klick löschen ×"));
}

function renderRecent() {
  const box = $("recent");
  const recent = tree.recent();
  box.replaceChildren(...recent.map((s) => h("div", { class: "recent-card", onclick: () => connect(s) },
    h("div", { class: "t" }, h("span", { style: { color: sessionColor(s) } }, "● "), s.name),
    h("div", { class: "h" }, sessionHow(s)))));
}

let shownTab = ""; // "tabId|sessionId" the tree selection was last synced to

function onTabsChanged(mgr) {
  $("welcome").style.display = mgr.tabs.length ? "none" : "";
  tree.setLive(mgr.liveSessionColors());
  // The tree highlights the session of the active tab – nothing for a quick
  // connect, so it never looks as if a saved session were open. Only on a tab
  // switch, so a selection made in the tree in between is left alone.
  const cur = mgr.current();
  const key = cur ? `${cur.id}|${cur.session?.id || ""}` : "";
  if (key !== shownTab) {
    shownTab = key;
    if (cur?.session?.id) tree.select("session", cur.session.id);
    else tree.clearSelection();
  }
  statusPanel?.refresh();
}

/** RDP windows lie over the page: without this a drag could never land on one. */
function bindDragOverRdp() {
  addEventListener("dragstart", (e) => {
    const { types } = e.dataTransfer;
    if (types.includes(DRAG_TYPE) || types.includes(TAB_DRAG)) setDragActive(true);
  });
  addEventListener("drop", () => setDragActive(false), true);
  addEventListener("dragend", () => {
    setDragActive(false);
    const tab = tabs.current();
    if (tab?.protocol === "rdp") tab.focus(); // a cancelled drag: the keyboard goes back
  });
  // Should a drag end without an event, the next click brings the window back.
  addEventListener("mousedown", () => setDragActive(false), true);
}

/**
 * Drag a session from the tree onto the workspace (or tab bar) to open it;
 * onto a free layout tile to open it right there. A folder opens its layout,
 * or all its sessions when it has none.
 */
function bindWorkspaceDrop() {
  const views = $("tabviews");
  const hint = h("div", { class: "drop-hint", hidden: true }, h("span", {}));
  views.append(hint);
  let marked = null; // the tile a dragged tab would land on
  const markTile = (tile) => {
    if (tile === marked) return;
    marked?.view.classList.remove("drop-tile");
    tile?.view.classList.add("drop-tile");
    marked = tile;
  };
  const clear = () => { markTile(null); hint.hidden = true; };
  addEventListener("dragend", clear);
  addEventListener("drop", clear, true);
  for (const el of [views, $("tabbar")]) {
    el.addEventListener("dragover", (e) => {
      const tabDrag = el === views && e.dataTransfer.types.includes(TAB_DRAG);
      if (!e.dataTransfer.types.includes(DRAG_TYPE) && !tabDrag) return;
      e.preventDefault();
      if (!tabDrag) e.dataTransfer.dropEffect = "move"; // a session opens here, nothing is copied
      el.classList.add("drop-open");
      const slot = e.target.closest?.(".slot-empty");
      slot?.classList.add("drop");
      if (el !== views) return;
      const over = tabs.tileAt(e.target);
      markTile(tabDrag ? over : null);
      // A folder from the tree (effectAllowed "move") opens its layout, no preview.
      showDropHint(hint, slot || (!tabDrag && e.dataTransfer.effectAllowed === "move") ? null : dropTarget(e, views, tabDrag, over));
    });
    el.addEventListener("dragleave", (e) => {
      e.target.closest?.(".slot-empty")?.classList.remove("drop");
      if (!el.contains(e.relatedTarget)) { el.classList.remove("drop-open"); clear(); }
    });
    el.addEventListener("drop", (e) => {
      el.classList.remove("drop-open");
      clear();
      const slot = e.target.closest?.(".slot-empty");
      const tabId = el === views && e.dataTransfer.getData(TAB_DRAG);
      if (tabId) { // a tab from the tab bar: into this view
        e.preventDefault();
        const tab = tabs.byId(tabId);
        if (!tab) return;
        const over = tabs.tileAt(e.target);
        const where = dropTarget(e, views, true, over);
        if (slot) tabs.moveToSlot(tab, slot.dataset.group, +slot.dataset.slot);
        else if (where?.kind === "swap") tabs.swapTiles(tab, over);
        else if (where?.kind === "split" && tabs.splitWith(tab, tabs.current(), where.side)) tabs.activate(tab.id);
        else if (tabs.addToView(tab)) tabs.activate(tab.id);
        return;
      }
      const raw = e.dataTransfer.getData(DRAG_TYPE);
      if (!raw) return;
      e.preventDefault();
      let item;
      try { item = JSON.parse(raw); } catch { return; }
      if (item.type === "folder") {
        const f = treeData.folders.find((x) => x.id === item.id);
        if (f?.layout) openLayout(f);
        else treeData.sessions.filter((s) => s.folderId === item.id).forEach((s) => connect(s));
        return;
      }
      const s = treeData.sessions.find((x) => x.id === item.id);
      if (!s) return;
      if (slot) { tabs.fillSlot(slot.dataset.group, +slot.dataset.slot, s); setTimeout(reloadTree, 300); return; }
      if (el !== views) { connect(s, false, { join: false }); return; } // tab bar: own tab
      // Workspace: beside a single tab on the side it was dropped, or one more tile in a view.
      const where = dropTarget(e, views, false, null);
      const anchor = tabs.current();
      const tab = connect(s, false, { join: false });
      if (!anchor || !tab) return;
      if (where?.kind === "split" ? tabs.splitWith(tab, anchor, where.side) : tabs.addToView(tab, anchor)) tabs.activate(tab.id);
    });
  }
}

const SIDE_LABEL = { left: "Links daneben", right: "Rechts daneben", top: "Oben drüber", bottom: "Darunter" };

/**
 * What a drop at e would do: split a single tab on the nearest edge, swap
 * two tiles of a view, add a tile, or open alone (empty workspace).
 */
function dropTarget(e, views, tabDrag, over) {
  const cur = tabs.current();
  const dragged = tabDrag ? tabs.draggedTab : null;
  if (!cur) return { kind: "alone" };
  const view = tabs.groupOf(cur);
  if (view) {
    if (tabDrag && over && over !== dragged && over.groupId && dragged?.groupId === over.groupId) return { kind: "swap", tile: over };
    if (tabDrag && dragged?.groupId === view.id) return null; // already in this view
    return { kind: "grow" };
  }
  if (tabDrag && (!dragged || dragged === cur)) return null; // the tab already shown: nothing to do
  const r = views.getBoundingClientRect();
  const dist = { left: e.clientX - r.left, right: r.right - e.clientX, top: e.clientY - r.top, bottom: r.bottom - e.clientY };
  const side = Object.keys(dist).reduce((a, b) => (dist[b] < dist[a] ? b : a));
  return { kind: "split", side };
}

/** Shades the part of the workspace a drop would fill and says what happens. */
function showDropHint(hint, where) {
  // A swap needs no shade: the tile itself lights up (drop-tile).
  if (!where || where.kind === "swap") { hint.hidden = true; return; }
  const box = { left: "0", top: "0", right: "0", bottom: "0" };
  let text = "Hier öffnen";
  if (where.kind === "split") {
    const opposite = { left: "right", right: "left", top: "bottom", bottom: "top" }[where.side];
    box[opposite] = "50%";
    text = SIDE_LABEL[where.side];
  } else if (where.kind === "grow") {
    text = "Als weiteres Fenster in die Ansicht";
  }
  Object.assign(hint.style, box);
  hint.firstChild.textContent = text;
  hint.hidden = false;
}

const SIDEBAR_KEY = "easytty.sidebarHidden";

function setSidebar(hidden) {
  $("sidebar").classList.toggle("hidden", hidden);
  $("sidebar-splitter").classList.toggle("hidden", hidden);
  $("btn-sidebar").classList.toggle("on", !hidden);
  store.set(SIDEBAR_KEY, hidden);
  requestAnimationFrame(() => tabs?.current()?.refit());
}

/** Alt+E: into the session tree (showing the sidebar), again: back to the terminal. */
function focusTree() {
  if ($("sidebar").contains(document.activeElement) && !$("sidebar").classList.contains("hidden")) {
    tabs.current()?.focus();
    return;
  }
  if ($("sidebar").classList.contains("hidden")) setSidebar(false);
  tree.el.focus();
  if (!tree.selected) tree.moveSelection(1);
}

function toggleSidebar() { setSidebar(!$("sidebar").classList.contains("hidden")); }

/** Runs a keymap action (see keys.js). Returns false if it did not apply. */
/** Snippet menu below anchor (the tab bar button), or in the middle of the active tab. */
function openSnippets(anchor = document.querySelector("#tabtools button[data-tool='snippets']")) {
  const tab = tabs.current();
  const r = anchor?.getBoundingClientRect() || tab?.view?.getBoundingClientRect() || { left: 200, bottom: 120 };
  snippetMenu(r.left, r.bottom + 4, settings.snippets, {
    canSend: !!tab && tab.protocol !== "rdp" && tab.state === "connected",
    // {{vlan}} is asked first, {{session}}, {{host}} … come from the tab.
    send: async (sn) => {
      const t = tabs.current();
      if (!t) return;
      let text;
      try {
        text = await fillForSession(sn.text, t.session || { name: t.title, host: t.target || "" }, `Schnipsel „${sn.name}“`);
      } catch (e) { toast(errMsg(e), "err"); return; }
      if (text === null) { t.focus(); return; }
      if (!(await confirmProd({ sessions: [t.session], text, what: `Der Schnipsel „${sn.name}“` }))) { t.focus(); return; }
      if (sn.saveOutput) t.runSnippetToFile({ ...sn, text }); else t.sendSnippet(text);
    },
    onCancel: () => tabs.current()?.focus(),
    manage: async () => {
      const saved = await manageSnippets(settings.snippets);
      if (!saved) return;
      settings = saved;
      tabs.applySettings(saved);
      toast("Schnipsel gespeichert.", "ok");
    },
  });
}

function runAction(action) {
  const tab = tabs.current();
  const [name, arg] = action.split(":");
  switch (name) {
    case "quick": $("quick-input").focus(); $("quick-input").select(); return true;
    case "sidebar": toggleSidebar(); return true;
    case "help": showShortcuts(); return true;
    case "status": statusPanel.toggle(); return true;
    case "tree": focusTree(); return true;
    case "terminal": tabs.current()?.focus(); return true;
    case "firmware": openFirmware(tabs); return true;
    case "ping": openPing(); return true;
    case "subnet": openSubnetCalc(); return true;
    case "capture": openCapture(); return true;
    case "tasks": openTasks(); return true;
    case "log": showFiles({ select: tab?.logPath || "" }); return true;
    case "newfolder": newFolderHere(); return true;
    case "newsession": newSession(tree.folderForNew()); return true; // in the marked folder
    case "powershell": openLocal("powershell"); return true;
    case "next": tabs.cycle(1); return true;
    case "prev": tabs.cycle(-1); return true;
    case "tab": tabs.showNth(+arg - 1); return true;
    case "dir":
      // In a window layout: neighbour tile; otherwise previous/next tab.
      if (tabs.groupOf(tab)) return tabs.focusDirection(arg);
      if (arg === "left") tabs.cycle(-1); else if (arg === "right") tabs.cycle(1);
      return true;
  }
  if (!tab) return false;
  switch (name) {
    case "close": tabs.close(tab.id); return true;
    case "broadcast": tabs.toggleBroadcast(); return true;
    case "zoom": if (!tabs.toggleZoom()) toast("Vollbild-Fenster gibt es nur in einem Fenster-Layout (▶ ▦ am Ordner)."); return true;
    case "duplicate": tabs.duplicate(tab.id); return true;
    case "sftp": tab.sftpShortcut(); return true;
    case "search": tab.openSearch(); return true;
    case "copy": tab.copy(); return true;
    case "paste": tab.paste(); return true;
    case "font": tab.zoom(arg === "+" ? 1 : arg === "-" ? -1 : 0); return true;
    case "snippets": openSnippets(); return true;
    case "break": tab.sendBreak(); return true;
  }
  return false;
}

function onKeyDown(e) {
  const action = keyAction(e, { altKeys: settings.altShortcuts !== false });
  if (!action) return;
  // A held Alt+R or Strg+Pause sends one break, not one per key repeat (ROMMON, console servers).
  if (e.repeat && action === "break") { e.preventDefault(); return; }
  // Never act on tabs behind a dialog; form fields keep most of their keys.
  if ($("layer").childElementCount) return;
  const inField = /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement?.tagName) && !document.activeElement.closest(".xterm");
  if (inField && !GLOBAL_IN_FIELDS.has(action.split(":")[0])) return;
  if (runAction(action)) e.preventDefault();
}

async function main() {
  settings = await api.GetSettings();
  setGroups(settings.deviceGroups);
  setTagDefs(settings.tags);
  applyTheme();
  if (!settings.firstRunDone) settings = await firstRunSetup(settings, () => reloadTree());
  applyTheme();

  tree = new SessionTree($("tree"), $("tree-filter"), {
    connect,
    joinLayout,
    newBlock,
    menuSession: sessionMenu,
    menuFolder: folderMenu,
    menuRoot: rootMenu,
    dropSessions: (ids, folderId, copy) => intoFolder(ids, folderId, copy ? "copy" : "move"),
    moveFolder: (id, parentId) => act(api.MoveFolder, id, parentId),
    openLayout,
    edit: (type, item) => (type === "session" ? editExisting(item) : renameFolder(item)),
    remove: removeItem,
    removeSessions,
    menuSessions: sessionsMenu,
    leave: () => tabs.current()?.focus(),
    newFolder: (parentId) => newFolder(parentId),
    dropOnGroup: setGroupOf,
  });
  bindTreeTools();
  tabs = new TabManager($("tabbar"), $("tabviews"), $("tabtools"), settings, onTabsChanged, showShortcuts, saveTabAsSession);
  $("btn-shortcuts").addEventListener("click", showShortcuts);
  statusPanel = new StatusPanel($("infopanel"), tabs);
  tabs.statusPanel = statusPanel;
  tabs.onSnippets = (anchor) => openSnippets(anchor);
  bindWorkspaceDrop();
  bindDragOverRdp();
  makeSplitter($("sidebar-splitter"), $("sidebar"), { min: 180, max: 520, storageKey: "easytty.sidebarWidth", onEnd: () => tabs.current()?.refit() });

  events.on("prompt", (ev) => handlePrompt(ev, tabs.byId(ev.tabId)?.title));
  events.on("prompt:cancel", cancelPrompt);
  events.on("notify", (n) => toast(n.message, n.kind || "info", 7000));
  events.on("sessions:changed", () => reloadTree());
  initUpdates($("status-update"), () => tabs.tabs.length);
  showVersion($("status-version"), $("welcome-version"), () => tabs.tabs.length);
  events.on("rdp:state", (e) => tabs.byId(e.id)?.onState?.(e));
  // An easyTTY shortcut typed while a remote desktop had the keyboard (Alt+W …):
  // it belongs to that session's tab, which may not be the active tile.
  events.on("rdp:key", (e) => {
    if (!tabs.byId(e.id)) return;
    tabs.activate(e.id);
    document.dispatchEvent(new KeyboardEvent("keydown", { key: e.message, altKey: true, bubbles: true, cancelable: true }));
  });

  $("quick").addEventListener("submit", (e) => {
    e.preventDefault();
    quickConnect($("quick-input").value);
    $("quick-input").value = "";
  });
  $("quick-input").addEventListener("keydown", (e) => {
    if (e.key === "Escape") { e.target.value = ""; tabs.current()?.focus(); }
    if (e.key === "Enter" && e.ctrlKey) {
      e.preventDefault();
      // Ctrl+Enter: save as session instead of connecting once.
      const v = e.target.value.trim();
      const m = v.match(/^(?:([^@]+)@)?([^:\s]+)(?::(\d+))?$/);
      e.target.value = "";
      newSession("", m ? { host: m[2], user: m[1] || "", port: m[3] ? +m[3] : 22, name: m[2] } : {});
    }
  });
  $("btn-local").append(icon("terminal"), " PowerShell");
  $("btn-local").addEventListener("click", () => openLocal("powershell"));
  $("btn-local").addEventListener("contextmenu", (e) => {
    e.preventDefault();
    contextMenu(e.clientX, e.clientY, SHELLS.map(([v, l]) => ({ label: l, action: () => openLocal(v) })));
  });
  $("btn-new-session").addEventListener("click", () => newSession(tree.folderForNew()));
  $("btn-new-folder").addEventListener("click", () => newFolder(tree.here()));
  $("btn-settings").append(icon("settings"));
  $("btn-settings").addEventListener("click", openSettings);
  $("btn-tasks").append(icon("tasks"));
  $("btn-tasks").addEventListener("click", openTasks);
  initTasks(() => tabs.current()?.session || null);
  initMcp();
  // AI runs type into visible tabs: open one with the backend's id, or bring it to front.
  events.on("tab:open", ({ tabId, sessionId }) => {
    const s = treeData?.sessions.find((x) => x.id === sessionId);
    if (s && !tabs.byId(tabId)) tabs.open({ session: s, id: tabId }, { join: false });
  });
  events.on("tab:focus", (tabId) => tabs.activate(tabId));
  events.on("tab:close", (tabId) => { const t = tabs.byId(tabId); if (t && t.state !== "connected") tabs.close(tabId); });
  events.on("tab:ai", ({ tabId, client, active }) => tabs.byId(tabId)?.setAI(active ? client : null));
  $("btn-firmware").append(icon("firmware"));
  $("btn-firmware").addEventListener("click", () => openFirmware(tabs));
  initFirmware((on) => $("btn-firmware").classList.toggle("running", on), () => tabs.current());
  $("btn-subnet").append(icon("subnet"));
  $("btn-subnet").addEventListener("click", () => openSubnetCalc());
  $("btn-capture").append(icon("capture"));
  $("btn-capture").addEventListener("click", () => openCapture());
  $("btn-ping").append(icon("ping"));
  $("btn-ping").addEventListener("click", () => openPing());
  initPing((on) => $("btn-ping").classList.toggle("running", on), {
    sessions: () => treeData.sessions,
    connect: (s) => connect(s),
    quick: (target) => quickConnect(target),
    newSession: (preset) => newSession(tree.folderForNew(), preset),
  });
  $("btn-sidebar").append(icon("sidebar"));
  $("btn-sidebar").addEventListener("click", toggleSidebar);
  setSidebar(!!store.get(SIDEBAR_KEY, false));
  document.addEventListener("keydown", onKeyDown);
  // Keep the terminal from losing every Ctrl+Wheel to page zoom.
  addEventListener("wheel", (e) => { if (e.ctrlKey) { e.preventDefault(); tabs.current()?.zoom(e.deltaY < 0 ? 1 : -1); } }, { passive: false });

  await reloadTree();
  onTabsChanged(tabs);
  $("tree").focus();
}

main().catch((e) => {
  document.body.prepend(h("div", { style: { padding: "20px", color: "#ff5d6c" } }, "Startfehler: " + errMsg(e)));
});

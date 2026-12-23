// First-run logging setup and global settings dialog (with category sidebar).
import { api, errMsg } from "./api.js";
import { applyDomI18n, isEn, setLang, tr } from "./i18n.js";
import { createExampleTree } from "./tutorial.js";
import { h, modal, toast } from "./ui.js";
import { fontPicker } from "./fonts.js";
import { manageIdentities } from "./identities.js";
import { groupFields } from "./groupEditor.js";
import { highlightFields } from "./highlightEditor.js";
import { mcpFields } from "./mcp.js";
import { tagFields } from "./tagEditor.js";

function field(label, input, cls = "") {
  return h("label", { class: "field " + cls }, h("span", {}, label), input);
}

/** Logging controls shared by the first-run and settings dialogs. */
function logFields(s) {
  const enabled = h("input", { type: "checkbox", checked: s.logEnabled });
  const dir = h("input", { value: s.logDir || "", spellcheck: "false" });
  const pick = h("button", { class: "btn", type: "button", onclick: async () => {
    const p = await api.PickLogDir(dir.value).catch(() => "");
    if (p) dir.value = p;
  } }, "…");
  const plain = h("input", { type: "checkbox", checked: !s.logRaw });
  const open = h("button", { class: "btn", type: "button", onclick: () => api.OpenLogDir().catch((e) => toast(errMsg(e), "err")) }, "Öffnen");
  const sync = () => { [dir, pick, plain].forEach((el) => { el.disabled = !enabled.checked; }); };
  enabled.addEventListener("change", sync);
  sync();
  return {
    elements: [
      h("label", { class: "check full" }, enabled, "Alle Sitzungen automatisch protokollieren"),
      field("Log-Ordner (pro Tag ein Unterordner, pro Sitzung eine Datei)", h("div", { class: "row" }, dir, pick, open), "full"),
      h("label", { class: "check full" }, plain, "Klartext mit Zeitstempel pro Zeile (Farbcodes entfernt) – empfohlen"),
    ],
    collect: () => ({ logEnabled: enabled.checked, logDir: dir.value.trim(), logRaw: !plain.checked }),
  };
}

const LANGS = [["", "Automatisch (System)"], ["de", "Deutsch"], ["en", "English"]];

/** First start (or re-opened from Settings): 3-step tutorial (Language/Log, Keyboard, Structure+Demo). */
export async function firstRunSetup(current, onDemoCreated) {
  let langPref = current.language || "";
  const log = logFields(current);
  let makeDemo = !current.firstRunDone;
  let step = 0;
  const tried = new Set();
  let lastHit = "";

  const DRILLS = [
    { id: "e", keys: ["Alt", "E"], match: (e) => e.altKey && !e.ctrlKey && e.key.toLowerCase() === "e",
      de: "In den Session-Baum springen (↑/↓ wählen, Enter verbindet, Esc zurück)",
      en: "Focus session tree (↑/↓ to pick, Enter connects, Esc returns)" },
    { id: "t", keys: ["Alt", "T"], match: (e) => e.altKey && !e.ctrlKey && e.key.toLowerCase() === "t",
      de: "Quick Connect öffnen (user@host:port)",
      en: "Open Quick Connect (user@host:port)" },
    { id: "nav", keys: ["Alt", "← / →"], match: (e) => e.altKey && !e.ctrlKey && (e.key === "ArrowLeft" || e.key === "ArrowRight"),
      de: "Zwischen Tabs oder Split-Fenstern wechseln",
      en: "Switch between tabs or split panes" },
    { id: "g", keys: ["Alt", "G"], match: (e) => e.altKey && !e.ctrlKey && e.key.toLowerCase() === "g",
      de: "Aktives Split-Fenster groß zoomen / wieder teilen",
      en: "Maximize / restore active split pane" },
    { id: "p", keys: ["Alt", "P"], match: (e) => e.altKey && !e.ctrlKey && e.key.toLowerCase() === "p",
      de: "Ping & Scan öffnen (Netz-/Port-Scan & Dauerping)",
      en: "Open Ping & Scan (Net & Port Scan / Continuous Ping)" },
    { id: "k", keys: ["Alt", "K"], match: (e) => e.altKey && !e.ctrlKey && e.key.toLowerCase() === "k",
      de: "Alle Tastenkürzel jederzeit anzeigen",
      en: "Show all keyboard shortcuts anytime" },
  ];

  const choice = await modal((close) => {
    const content = h("div", { class: "tut-body" });
    const dots = h("div", { class: "tut-steps" });
    const backBtn = h("button", { class: "btn", type: "button", onclick: () => { if (step > 0) { step--; draw(); } } });
    const nextBtn = h("button", { class: "btn primary", type: "button", onclick: () => {
      if (step < 2) { step++; draw(); }
      else close({ ...log.collect(), language: langPref, makeDemo });
    } });

    const draw = () => {
      const en = isEn();
      const labels = en
        ? ["1. Language & Logging", "2. Keyboard-First", "3. Structure & Naming"]
        : ["1. Sprache & Logging", "2. Nur mit Tastatur", "3. Struktur & Benamung"];
      dots.replaceChildren(...labels.map((l, i) => h("button", {
        type: "button", class: "chip" + (i === step ? " on" : ""), onclick: () => { step = i; draw(); },
      }, l)));
      backBtn.hidden = step === 0;
      backBtn.textContent = en ? "Back" : "Zurück";
      nextBtn.textContent = step < 2 ? (en ? "Next" : "Weiter") : (en ? "Get started" : "Los geht's");

      if (step === 0) {
        const langSel = h("select", {}, LANGS.map(([v, l]) => h("option", { value: v, selected: v === langPref }, l)));
        langSel.addEventListener("change", () => {
          langPref = langSel.value;
          setLang(langPref);
          applyDomI18n();
          draw();
        });
        content.replaceChildren(
          h("p", {}, en
            ? "easyTTY logs every session automatically to a text file with timestamps — so you can always look up what you ran on which device."
            : "easyTTY protokolliert jede Sitzung automatisch in eine Textdatei – mit Datum und Uhrzeit vor jeder Zeile. So kannst du später nachschlagen, was du wann auf welchem Gerät gemacht hast."),
          h("div", { class: "grid" },
            field(en ? "Language / Sprache" : "Sprache / Language", langSel, "full"),
            ...log.elements),
          h("p", { class: "hint" }, en
            ? "Passwords are never written to logs because devices do not echo them. You can change all settings anytime."
            : "Passwörter landen nicht im Log, da sie das Gerät nicht zurückschickt. Ändern kannst du das jederzeit in den Einstellungen."));
      } else if (step === 1) {
        const allDone = tried.size === DRILLS.length;
        const hitDrill = (d) => {
          tried.add(d.id);
          lastHit = `✓ ${d.keys.join("+")} → ${en ? d.en : d.de}`;
          draw();
        };
        content.replaceChildren(
          h("div", { class: "tut-drill-head" },
            h("span", {}, en
              ? "Try pressing these shortcuts right now on your keyboard (optional):"
              : "Drück die Tastenkürzel direkt jetzt auf deiner Tastatur zum Ausprobieren (optional):"),
            h("span", { class: "tut-prog" + (allDone ? " done" : "") },
              allDone
                ? (en ? `✓ ${DRILLS.length} / ${DRILLS.length} — Ready!` : `✓ ${DRILLS.length} / ${DRILLS.length} – sitzt!`)
                : (en ? `${tried.size} / ${DRILLS.length} tried` : `${tried.size} / ${DRILLS.length} ausprobiert`))),
          h("div", { class: "tut-drills" }, DRILLS.map((d) => {
            const done = tried.has(d.id);
            return h("button", {
              type: "button",
              class: "tut-drill" + (done ? " done" : ""),
              title: en ? "Press shortcut or click to test" : "Tastenkürzel drücken oder klicken",
              onclick: () => hitDrill(d),
            },
            h("span", { class: "tut-chk" }, done ? "✓" : "○"),
            h("span", { class: "tut-keys" }, d.keys.flatMap((k, i) => (i ? ["+", h("kbd", {}, k)] : [h("kbd", {}, k)]))),
            h("span", { class: "tut-desc" }, en ? d.en : d.de));
          })),
          h("div", { class: "tut-feedback" + (lastHit ? " on" : "") },
            lastHit || (en ? "Waiting for your first Alt+key shortcut…" : "Warte auf dein erstes Alt+Taste-Kürzel…")),
          h("p", { class: "hint" }, en
            ? "Also handy: Alt+B (SFTP browser), Alt+F (find in terminal), Alt+W (close tab), Alt+1…9 (jump to tab), Ctrl+C / Ctrl+V (copy selection / safe paste)."
            : "Ebenfalls praktisch: Alt+B (SFTP-Browser), Alt+F (im Terminal suchen), Alt+W (Tab schließen), Alt+1…9 (Tab direkt), Strg+C / Strg+V (Kopieren / sicheres Einfügen)."));
      } else {
        const demoChk = h("input", { type: "checkbox", checked: makeDemo });
        demoChk.addEventListener("change", () => { makeDemo = demoChk.checked; });
        content.replaceChildren(
          h("p", {}, en
            ? "Keep hundreds of devices tidy with folders, tags, device icons, and automatic naming:"
            : "So bleiben auch viele Geräte übersichtlich – mit Ordnern, Tags, Geräte-Icons und automatischer Benamung:"),
          h("div", { class: "tut-grid" },
            h("div", { class: "tut-card" },
              h("b", {}, en ? "Folders & Defaults" : "Ordner & Vorgaben"),
              h("p", {}, en
                ? "Group devices by site or role (e.g. Data Center, Lab). Right-click a folder to set shared credentials/defaults or a saved split layout."
                : "Gruppiere Geräte nach Standort oder Rolle (z. B. Rechenzentrum, Labor). Per Rechtsklick auf einen Ordner hinterlegst du gemeinsame Zugangsdaten oder ein Split-Layout.")),
            h("div", { class: "tut-card" },
              h("b", {}, en ? "Tags, Colors & Naming" : "Tags, Farben & Benamung"),
              h("p", {}, en
                ? "Tagging a session #prod marks its tab and pane red automatically. Tags like #core, #mgmt, or #lab let you filter in one click. Enforce consistent naming (e.g. Core-SW01) under Settings → Sessions."
                : "Das Tag #prod markiert Tab und Kachel automatisch rot (Produktions-Warnung). Tags wie #core, #mgmt oder #lab filtern den Baum sofort. Einheitliche Schreibweisen (z. B. Core-SW01) stellst du unter Einstellungen → Sessions ein."))),
          h("label", { class: "check tut-demo-chk" }, demoChk, en
            ? "Create example folder with 5 test devices (removable anytime in 1 click)"
            : "Beispiel-Ordner mit 5 Test-Geräten anlegen (jederzeit mit 1 Klick löschbar)"));
      }
    };
    draw();

    return {
      head: "Willkommen bei easyTTY",
      wide: true,
      sticky: !current.firstRunDone,
      body: h("div", { class: "tut" }, dots, content),
      foot: [backBtn, nextBtn],
      onKey: (e) => {
        if (step === 1 && e.altKey && !e.ctrlKey) {
          const hit = DRILLS.find((d) => d.match(e));
          if (hit) {
            e.preventDefault();
            e.stopPropagation();
            tried.add(hit.id);
            const en = isEn();
            lastHit = `✓ ${hit.keys.join("+")} → ${en ? hit.en : hit.de}`;
            draw();
            return;
          }
        }
        if (e.key === "Enter" && !/INPUT|SELECT|TEXTAREA/.test(e.target?.tagName)) {
          e.preventDefault();
          nextBtn.click();
        }
      },
    };
  });

  if (!choice) return current;
  let saved = current;
  try {
    const { makeDemo: wantDemo, ...prefs } = choice;
    saved = await api.SaveSettings({ ...current, ...prefs, firstRunDone: true });
    if (wantDemo) {
      await createExampleTree();
      onDemoCreated?.();
    }
  } catch (e) {
    toast("Einstellungen speichern: " + errMsg(e), "err");
  }
  return saved;
}

const NAME_CASES = [["", "Wie eingegeben"], ["lower", "alles klein (test switch)"], ["capitalize", "Erster Buchstabe groß (Test switch)"], ["title", "Jedes Wort groß (Test Switch)"], ["upper", "ALLES GROSS (TEST SWITCH)"]];
const NAME_SPACES = [["", "Leerzeichen behalten"], ["_", "Leerzeichen → _"], ["-", "Leerzeichen → -"]];
const NAME_PRESETS = [["Test_Switch", "title", "_"], ["test_switch", "lower", "_"], ["Test-Switch", "title", "-"], ["test-switch", "lower", "-"], ["TEST_SWITCH", "upper", "_"], ["Test Switch", "title", ""]];

/** Mirror of store.Settings.FormatName for the live preview (backend is authoritative). */
function formatName(name, nameCase, spaces) {
  const words = name.trim().split(/\s+/).filter(Boolean);
  const up1 = (w) => w.charAt(0).toUpperCase() + w.slice(1);
  let out = words.join(" ");
  if (nameCase === "lower") out = out.toLowerCase();
  else if (nameCase === "upper") out = out.toUpperCase();
  else if (nameCase === "capitalize") out = up1(out.toLowerCase());
  else if (nameCase === "title") out = out.toLowerCase().replace(/(^|[ _-])(\S)/gu, (_, sep, c) => sep + c.toUpperCase());
  return spaces ? out.replace(/ /g, spaces) : out;
}

export async function editSettings(current, onImport, onRenamed, share = {}) {
  const s = { ...current };
  const nameCase = h("select", {}, NAME_CASES.map(([v, l]) => h("option", { value: v }, l)));
  nameCase.value = s.nameCase || "";
  const nameSpaces = h("select", {}, NAME_SPACES.map(([v, l]) => h("option", { value: v }, l)));
  nameSpaces.value = s.nameSpaces || "";
  const namePreview = h("div", { class: "hint" });
  const namePresets = h("div", { class: "name-presets" }, NAME_PRESETS.map(([label, c, sp]) => h("button", {
    class: "btn", type: "button", title: `Schreibweise ${label} übernehmen`,
    onclick: () => { nameCase.value = c; nameSpaces.value = sp; showPreview(); },
  }, label)));
  const showPreview = () => {
    namePreview.textContent = tr(`Beispiel: „test switch“ → „${formatName("test switch", nameCase.value, nameSpaces.value)}“ · „core sw rz nord“ → „${formatName("core sw rz nord", nameCase.value, nameSpaces.value)}“`);
    for (const b of namePresets.children) {
      const [, c, sp] = NAME_PRESETS.find(([l]) => l === b.textContent);
      b.classList.toggle("on", c === nameCase.value && sp === nameSpaces.value);
    }
  };
  [nameCase, nameSpaces].forEach((el) => el.addEventListener("change", showPreview));
  showPreview();
  const font = fontPicker(s.fontFamily);
  const size = h("input", { value: s.fontSize, type: "number", min: 8, max: 32 });
  const theme = h("select", {}, h("option", { value: "dark" }, "Dunkel"), h("option", { value: "light" }, "Hell"));
  theme.value = s.theme;
  const language = h("select", {}, LANGS.map(([v, l]) => h("option", { value: v }, l)));
  language.value = s.language || "";
  const scroll = h("input", { value: s.scrollback, type: "number", min: 0, max: 1000000 });
  const pasteDelay = h("input", { value: s.pasteLineDelay || 0, type: "number", min: 0, max: 2000 });
  const chk = (key, label) => {
    const c = h("input", { type: "checkbox", checked: s[key] });
    c.addEventListener("change", () => { s[key] = c.checked; });
    return h("label", { class: "check full" }, c, label);
  };
  const info = await api.AppInfo().catch(() => ({}));
  const log = logFields(s);
  const ai = mcpFields(s);
  const hl = highlightFields(s);
  const groups = groupFields(s, share.sessions || []);
  const tagEd = tagFields(s);
  return modal((close) => ({
    head: "Einstellungen",
    wide: true,
    body: settingsTabs([
      ["Allgemein", h("div", { class: "grid" },
        field("Schriftart", font.el, "full"),
        field("Schriftgröße", size), field("Design", theme),
        field("Sprache", language, "full"),
        field("Scrollback (Zeilen)", scroll, "full"),
        chk("copyOnSelect", "Markieren kopiert automatisch"),
        chk("rightClickPaste", "Rechtsklick fügt ein"),
        chk("cursorBlink", "Blinkender Cursor"),
        chk("confirmClose", "Beim Beenden mit offenen Verbindungen nachfragen"),
        chk("altShortcuts", "Kürzel mit Alt (Alt+W, Alt+B …). Aus: Alt geht ans Terminal, z. B. für Wortsprünge in bash, die Kürzel liegen dann auf Strg+Shift+Buchstabe"),
        h("div", { class: "full share-row", style: { marginTop: "6px" } },
          h("button", { class: "btn", type: "button", onclick: () => { close(null); firstRunSetup(s, onRenamed); } }, "Einführung / Tutorial öffnen")),
      )],
      ["Terminal & Einfügen", h("div", { class: "grid" },
        h("div", { class: "field full section" }, h("span", {}, "Einfügen (z. B. Running-Config)")),
        chk("pasteConfirm", "Vor dem Einfügen mehrerer Zeilen den Text zum Prüfen und Bearbeiten zeigen"),
        field("Zusätzliche Pause pro Zeile (ms) – nur nötig bei sehr langsamen Geräten", pasteDelay, "full"),
        h("div", { class: "field full section" }, h("span", {}, "Nach dem Verbinden")),
        chk("serialWake", "Nach dem Öffnen eines COM-Ports automatisch Enter senden (Prompt erscheint sofort)"),
        chk("sshWake", "Nach dem Anmelden per SSH automatisch Enter senden (für Geräte, die ihren Prompt erst nach einer Taste zeigen)"),
      )],
      ["Sessions & Import", h("div", { class: "grid" },
        h("div", { class: "field full section" }, h("span", {}, "Session-Namen")),
        field("Schnellwahl", namePresets, "full"),
        field("Groß-/Kleinschreibung", nameCase), field("Leerzeichen", nameSpaces),
        h("div", { class: "full" }, namePreview,
          h("div", { class: "hint" }, "Gilt automatisch bei jedem Speichern einer Session (auch Quick Connect, Duplizieren, Import)."),
          h("button", { class: "btn", style: { marginTop: "6px" }, onclick: async () => {
            try {
              await api.SaveSettings({ ...(await api.GetSettings()), mcpToken: "", nameCase: nameCase.value, nameSpaces: nameSpaces.value });
              const n = await api.ApplyNamingToAll();
              toast(n ? `${n} Session(s) umbenannt.` : "Alle Namen passen schon zum Schema.", "ok");
              onRenamed?.();
            } catch (e) { toast(errMsg(e), "err"); }
          } }, "Schema jetzt auf alle bestehenden Sessions anwenden")),
        h("div", { class: "field full section" }, h("span", {}, "Anmeldedaten")),
        h("div", { class: "full share-row" },
          h("button", { class: "btn", type: "button", onclick: () => manageIdentities().then((c) => c && onRenamed?.()) }, "Anmeldedaten verwalten…")),
        h("div", { class: "full hint" }, "Benutzer mit Passwort und/oder Schlüssel einmal speichern und in vielen Sessions oder als Ordner-Vorgabe wählen. Ändert sich das Passwort, nur hier ändern."),
        h("div", { class: "field full section" }, h("span", {}, "Teilen")),
        h("div", { class: "full share-row" },
          h("button", { class: "btn", type: "button", onclick: () => share.exportAll?.() }, "Alles exportieren…"),
          h("button", { class: "btn", type: "button", onclick: () => share.exportSettings?.() }, "Nur Einstellungen…"),
          h("button", { class: "btn", type: "button", onclick: () => { close(null); share.importShare?.(); } }, "Importieren…")),
        h("div", { class: "full hint" }, "Export ohne Benutzer, Passwörter und persönliche Pfade. Einzelne Ordner und Sessions: Rechtsklick im Baum."),
        h("div", { class: "field full section" }, h("span", {}, "Aus anderen Programmen übernehmen")),
        h("div", { class: "full share-row" },
          h("button", { class: "btn", type: "button", onclick: () => { close(null); onImport(); } }, "PuTTY importieren"),
          share.importSecureCRT ? h("button", { class: "btn", type: "button", onclick: () => { close(null); share.importSecureCRT(); } }, "SecureCRT importieren…") : null),
        h("div", { class: "full hint" }, "Ordner, Hosts, Ports und Benutzer kommen mit, Passwörter nicht. Doppelte werden übersprungen."),
      )],
      ["Logs & Dateien", h("div", { class: "grid" },
        h("div", { class: "field full section" }, h("span", {}, "Session-Logging")),
        log.elements,
        h("div", { class: "field full section" }, h("span", {}, "Configs und Ausgaben")),
        configDirRow(s),
        h("div", { class: "full hint" }, "Hier landen gesicherte Running-Configs (Rechtsklick auf einen Tab → „Running-Config sichern“, TFTP-Upload im Firmware-Server) und die Ausgaben von „Ausgabe in Datei“."),
        chk("outputSplit", "Ausgabe in Datei: eine Datei pro Befehl statt einer für alle"),
        chk("outputOpen", "Gespeicherte Dateien gleich öffnen (mehr als 8 Dateien: den Ordner)"),
      )],
      ["Farben & Regeln", h("div", { class: "grid" },
        h("div", { class: "field full section" }, h("span", {}, "Tags & Schutz")),
        tagEd.elements,
        h("div", { class: "field full section" }, h("span", {}, "Farben und Gerätetypen")),
        groups.elements,
        h("div", { class: "field full section" }, h("span", {}, "Hervorhebungen")),
        hl.elements,
      )],
      ["KI & Updates", h("div", { class: "grid" },
        h("div", { class: "field full section" }, h("span", {}, "KI-Zugriff (MCP)")),
        ai.elements,
        h("div", { class: "field full section" }, h("span", {}, "Updates")),
        chk("updateCheck", "Beim Start nach einer neuen Version suchen (fragt nur die Release-Seite, sendet keine Daten)"),
        h("div", { class: "full share-row" },
          h("button", { class: "btn", type: "button", onclick: () => share.checkUpdate?.() }, "Jetzt nach Updates suchen")),
        h("div", { class: "full hint" }, `${info.name || "easyTTY"} ${info.version || ""} · Daten: ${info.dataDir || ""}`),
      )],
    ]),
    foot: [
      h("button", { class: "btn left", onclick: () => api.OpenDataDir().catch((e) => toast(errMsg(e), "err")) }, "Datenordner"),
      h("button", { class: "btn", onclick: () => close(null) }, "Abbrechen"),
      h("button", { class: "btn primary", onclick: async () => {
        try {
          close(await api.SaveSettings({
            ...s, ...log.collect(), ...ai.collect(), ...hl.collect(), ...groups.collect(), ...tagEd.collect(), mcpToken: "", fontFamily: font.value() || s.fontFamily, fontSize: parseInt(size.value, 10) || s.fontSize, theme: theme.value, language: language.value,
            scrollback: Number.isFinite(parseInt(scroll.value, 10)) ? parseInt(scroll.value, 10) : s.scrollback, pasteLineDelay: parseInt(pasteDelay.value, 10) || 0,
            nameCase: nameCase.value, nameSpaces: nameSpaces.value,
          }));
        } catch (e) { toast(errMsg(e), "err"); }
      } }, "Speichern"),
    ],
  })).then((v) => v || null);
}

/** Folder for saved running-configs: shown, chosen (saved at once) and opened. */
function configDirRow(s) {
  const path = h("span", { class: "fw-updir" }, s.configDir || "…");
  api.ConfigDir().then((d) => { path.textContent = d; path.title = d; s.configDir = d; }).catch((e) => { path.textContent = errMsg(e); });
  return h("div", { class: "full row" }, path,
    h("button", { class: "btn", type: "button", title: "Ordner wählen", onclick: async () => {
      try {
        const d = await api.PickConfigDir();
        path.textContent = d;
        path.title = d;
        s.configDir = d; // "Speichern" below must not put the old folder back
      } catch (e) { toast(errMsg(e), "err"); }
    } }, "…"),
    h("button", { class: "btn", type: "button", title: "Im Explorer öffnen", onclick: () => api.OpenConfigDir().catch((e) => toast(errMsg(e), "err")) }, "Öffnen"));
}

/**
 * Category sidebar for the settings modal: keeps all panes mounted so Save
 * collects every field, while showing one calm category at a time.
 */
function settingsTabs(pages) {
  let active = 0;
  const nav = h("nav", { class: "settings-nav" });
  const content = h("div", { class: "settings-content" });
  const buttons = [];
  const panes = [];
  const select = (idx) => {
    active = idx;
    buttons.forEach((b, i) => b.classList.toggle("on", i === active));
    panes.forEach((p, i) => { p.hidden = i !== active; });
    content.scrollTop = 0;
  };
  pages.forEach(([label, el], i) => {
    const b = h("button", { type: "button", class: "settings-tab" + (i === 0 ? " on" : ""), onclick: () => select(i) }, label);
    const p = h("div", { class: "settings-pane", hidden: i !== 0 }, el);
    buttons.push(b);
    panes.push(p);
    nav.append(b);
    content.append(p);
  });
  return h("div", { class: "settings-layout" }, nav, content);
}

// Example folder structure for first-run onboarding (deletable in one click).
import { api, errMsg } from "./api.js";
import { isEn } from "./i18n.js";
import { store, toast } from "./ui.js";

const EXAMPLE_KEY = "easytty.exampleFolderId";

export function exampleFolderId(folders = []) {
  const id = store.get(EXAMPLE_KEY, "");
  if (!id) return "";
  return folders.some((f) => f.id === id) ? id : "";
}

/** Creates a small, clearly labeled example folder structure using RFC-5737 test IPs. */
export async function createExampleTree() {
  const en = isEn();
  const root = await api.SaveFolder({ name: en ? "Example Structure (Demo)" : "Beispiel-Struktur (Demo)" });
  const dc = await api.SaveFolder({ name: en ? "Data Center" : "Rechenzentrum", parentId: root.id });
  const lab = await api.SaveFolder({ name: en ? "Lab & Console" : "Labor & Konsole", parentId: root.id });
  const demoSessions = [
    { name: "Core-SW01", folderId: dc.id, protocol: "ssh", host: "192.0.2.10", port: 22, user: "admin", group: "switch", tags: ["prod", "core"] },
    { name: "Edge-FW01", folderId: dc.id, protocol: "ssh", host: "192.0.2.1", port: 22, user: "admin", group: "firewall", tags: ["prod"] },
    { name: "Mgmt-Router01", folderId: dc.id, protocol: "ssh", host: "192.0.2.2", port: 22, user: "netops", group: "router", tags: ["mgmt"] },
    { name: "Lab-Switch01", folderId: lab.id, protocol: "ssh", host: "198.51.100.11", port: 22, user: "lab", group: "switch", tags: ["lab"] },
    { name: "Console-COM1", folderId: lab.id, protocol: "serial", serialPort: "COM1", baud: 9600, group: "console", tags: ["lab"] },
  ];
  for (const s of demoSessions) {
    await api.SaveSession(s, null);
  }
  store.set(EXAMPLE_KEY, root.id);
  return root.id;
}

/** Deletes the example folder and all its demo sessions in one click. */
export async function removeExampleTree(folders = []) {
  const id = exampleFolderId(folders);
  if (!id) return false;
  try {
    await api.DeleteFolder(id, true);
    store.set(EXAMPLE_KEY, "");
    toast(isEn() ? "Example folder removed." : "Beispiel-Ordner gelöscht.", "ok");
    return true;
  } catch (e) {
    toast(errMsg(e), "err");
    return false;
  }
}

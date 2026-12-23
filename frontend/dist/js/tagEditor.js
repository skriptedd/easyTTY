// Settings editor for standard & custom tags (color + risky-command guard).
import { DEFAULT_TAGS } from "./tags.js";
import { h } from "./ui.js";

/**
 * Builds the Tags section inside Settings -> Colors & Rules.
 * Returns { elements, collect() }.
 */
export function tagFields(settings) {
  let list = (Array.isArray(settings.tags) ? settings.tags : DEFAULT_TAGS)
    .map((t) => ({ name: t.name || "", color: t.color || "#64748b", guard: !!t.guard }));
  const box = h("div", { class: "tag-ed-list" });

  const render = () => {
    box.replaceChildren(...list.map((t, idx) => {
      const col = h("input", { type: "color", class: "tag-ed-col", value: /^#[0-9a-f]{6}$/i.test(t.color) ? t.color : "#64748b" });
      const name = h("input", { class: "tag-ed-name", value: t.name, placeholder: "z. B. prod, lab, core", spellcheck: "false" });
      const guard = h("input", { type: "checkbox", checked: !!t.guard });
      const pill = h("span", { class: "tag-ed-pill" });
      const paintPill = () => {
        const label = (t.name || "tag").replace(/^#+/, "").toUpperCase();
        pill.textContent = label;
        pill.style.setProperty("--tag-color", t.color);
      };
      paintPill();
      col.addEventListener("input", () => { t.color = col.value; paintPill(); });
      name.addEventListener("input", () => { t.name = name.value.replace(/^#+/, ""); paintPill(); });
      guard.addEventListener("change", () => { t.guard = guard.checked; });
      const rm = h("button", { class: "btn small", type: "button", title: "Tag entfernen",
        onclick: () => { list.splice(idx, 1); render(); } }, "×");
      return h("div", { class: "tag-ed-row" },
        col,
        name,
        h("label", { class: "check", title: "Fragt vor riskanten Befehlen (conf t, write, reload, no …) nach und zeigt ein farbiges Badge" }, guard, "Schutz"),
        pill,
        rm);
    }));
  };
  render();

  const actions = h("div", { class: "full share-row" },
    h("button", { class: "btn small", type: "button", onclick: () => {
      list.push({ name: "", color: "#3b82f6", guard: false });
      render();
      box.lastElementChild?.querySelector("input.tag-ed-name")?.focus();
    } }, "+ Tag"),
    h("button", { class: "btn small", type: "button", onclick: () => {
      list = DEFAULT_TAGS.map((t) => ({ ...t }));
      render();
    } }, "Standard wiederherstellen"));

  return {
    elements: [
      h("div", { class: "full hint" }, "Standard-Tags stehen im Session-Editor per 1 Klick bereit und färben Filter-Chips. Tags mit „Schutz“ zeigen ein farbiges Badge (wie PROD) und fragen vor riskanten Befehlen nach."),
      h("div", { class: "full" }, box),
      actions,
    ],
    collect: () => ({
      tags: list
        .map((t) => ({ name: t.name.trim().replace(/^#+/, ""), color: t.color || "#64748b", guard: !!t.guard }))
        .filter((t) => t.name),
    }),
  };
}

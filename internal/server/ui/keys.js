// Browse keys, and change them if that is allowed.
import { get, post } from "./api.js";
import { el, field, show } from "./dom.js";
import { count, encode, short, size, text } from "./format.js";
import { act, live, trouble } from "./live.js";

export async function keys(main) {
  const prefix = el("input", { type: "text", autocomplete: "off", spellcheck: "false" });
  const list = el("div", {}), nav = el("div", { class: "row" });
  let shown = [];
  const load = async (more = {}) => {
    const q = { prefix64: encode(prefix.value), ...more };
    if (!q.prefix64) delete q.prefix64;
    try {
      const page = await get("keys", q);
      trouble(null);
      // Nothing behind the last page: stay on it.
      if (!page.keys.length && more.at64) return;
      shown = page.keys;
      draw();
    } catch (err) { trouble(err); }
  };
  const edges = () => ({ first: shown[0]?.key, last: shown.at(-1)?.key });
  const write = (body, button) => act(button, async () => { await post("write", body); await load(); });
  const draw = () => {
    show(list, shown.length ? el("table", { class: "keys" },
      el("thead", {}, el("tr", {}, el("th", {}, "Key"), el("th", {}, "Value"), el("th", { class: "n" }, "Size"), el("th", {}))),
      el("tbody", {}, shown.map((p) => el("tr", {},
        el("td", { class: "key" }, el("a", { href: "#/section/" + encodeURIComponent(p.key), title: "Drill for it" }, short(text(p.key), 80))),
        el("td", { class: "value" }, short(text(p.value), 160)),
        el("td", { class: "n" }, size(p.size)),
        el("td", { class: "n" }, live.meta.write ? el("button", { class: "link", "aria-label": "Delete " + text(p.key), onclick: (e) => write({ key: p.key, delete: true }, e.target) }, "delete") : null)))))
      : el("p", { class: "quiet" }, "No key starts like this."));
    show(nav, el("button", { onclick: () => load({ at64: edges().first, back: 1 }) }, "Before"), el("button", { onclick: () => load({ at64: edges().last }) }, "After"));
  };
  const k = el("input", { type: "text", autocomplete: "off", spellcheck: "false" }), v = el("input", { type: "text", autocomplete: "off", spellcheck: "false" });
  prefix.addEventListener("input", () => load());
  show(main, el("h1", {}, "Keys"),
    el("p", { class: "lead" }, `In order, 30 at a time. The store has seen ${count(live.stats?.seq ?? 0)} writes.`),
    el("div", { class: "row" }, field("Starts with", prefix)), list, nav,
    live.meta.write ? el("form", { class: "row put", onsubmit: (e) => { e.preventDefault(); write({ key: encode(k.value), value: encode(v.value) }, e.submitter).then(() => { prefix.value = k.value; load(); }); } },
      field("Key", k), field("Value", v), el("button", { class: "main" }, "Put")) : el("p", { class: "quiet" }, "The panel was started without -write, so nothing can be changed here."));
  await load();
}

// The first page: the cut, a few numbers, and drilling for a key.
import { get } from "./api.js";
import { el, plural, show } from "./dom.js";
import { count, encode, percent, short, size, text, time } from "./format.js";
import { act, follow, live, place, swatch } from "./live.js";
import { section } from "./section.js";

const outcome = {
  value: (s) => `found, from write ${count(s.seq)}`,
  deleted: (s) => `found a deletion, from write ${count(s.seq)}: the search ends here`,
  range: () => "no table of this run reaches over the key",
  filter: (s) => `the filter of table ${s.table} says that it is not there, so nothing is read`,
  missing: (s) => (s.level < 0 ? "not there" : `table ${s.table} was read, but it is not there`),
};

function steps(drill) {
  const p = drill.path;
  return el("div", { class: "drilled" },
    el("h2", {}, el("span", { class: "key" }, short(text(drill.key), 80)), p.found ? " is there" : " is not there"),
    p.found ? el("p", { class: "value" }, short(text(p.value), 400)) : null,
    el("ol", {}, p.steps.map((s) => el("li", { class: s.result }, swatch(s.level), el("b", {}, place(s.level)), " ", outcome[s.result](s),
      s.blocks ? `; ${plural(s.blocks, "block")}${s.cached ? " from the cache" : " read"}` : ""))),
    el("p", { class: "quiet" }, `Took ${time(p.took_ns)}.`));
}

const figures = (s) => {
  const tables = s.levels.flatMap((l) => l.runs.flatMap((r) => r.files));
  const bytes = tables.reduce((n, f) => n + f.size, 0), disk = s.log_bytes + s.flush_bytes + s.merge_out;
  return [
    [count(s.seq), "writes so far"],
    [size(bytes), `in ${plural(tables.length, "table")}`],
    [s.user_bytes ? (disk / s.user_bytes).toFixed(1) + "×" : "none", "written to the disk for each byte put in"],
    [percent(s.filtered, s.asked), "of the questions to tables answered by filters"],
  ].map(([n, what]) => el("div", {}, el("b", {}, n), el("span", {}, what)));
};

let drill = null;

export async function store(main, arg) {
  const input = el("input", { type: "text", placeholder: "a key, such as " + (await example()), "aria-label": "Key to look for", autocomplete: "off", spellcheck: "false" });
  const button = el("button", { class: "main" }, "Drill");
  const cut = el("div", { class: "cut" }), below = el("div", {}), top = el("div", { class: "figures" });
  const look = (key64) => act(button, async () => {
    drill = await get("explain", { key64 });
    draw();
  });
  const draw = () => {
    if (!live.stats) return;
    show(top, figures(live.stats));
    show(cut, section(live.stats, drill, Math.max(cut.clientWidth, 340)));
    show(below, drill ? steps(drill) : el("p", { class: "quiet" }, "Every stone is a table; its width shows which keys it reaches over. Drill for a key to see where the store looks for it, from the memory down."));
  };
  show(main, el("h1", {}, "Section"), el("p", { class: "lead" }, live.meta.title, `, merged ${live.stats?.strategy ?? ""}`), top,
    el("form", { class: "row", onsubmit: (e) => { e.preventDefault(); if (input.value) look(encode(input.value)); } }, input, button,
      el("button", { type: "button", onclick: async (e) => { const k = await act(e.target, some); if (k) { input.value = text(k); look(k); } } }, "Any key")),
    cut, below);
  if (arg) {
    input.value = text(arg);
    drill = await get("explain", { key64: arg });
  }
  new ResizeObserver(() => draw()).observe(cut);
  follow((s) => {
    // A merge may have taken away what the last drilling went through.
    const runs = new Set(s.levels.flatMap((l) => l.runs.map((r) => l.level + "/" + r.id)));
    if (drill?.path.steps.some((x) => x.level >= 0 && !runs.has(x.level + "/" + x.run))) look(drill.key);
    draw();
  });
}

// some returns a key from a random table.
async function some() {
  const files = live.stats.levels.flatMap((l) => l.runs.flatMap((r) => r.files));
  if (!files.length) return (await get("keys", {})).keys[0]?.key;
  const t = await get("table", { num: files[Math.floor(Math.random() * files.length)].num });
  const blocks = t.blocks.filter((b) => b.first);
  return blocks[Math.floor(Math.random() * blocks.length)]?.first;
}

const example = async () => {
  const k = (await get("keys", {})).keys[0]?.key;
  return k ? short(text(k), 40) : "colour";
};

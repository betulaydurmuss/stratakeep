// The tables as a list, and one of them block by block.
import { get } from "./api.js";
import { el, plural, show } from "./dom.js";
import { count, percent, short, size, text } from "./format.js";
import { follow, live, place, swatch } from "./live.js";

const files = () => live.stats?.levels.flatMap((l) => l.runs.flatMap((r) => r.files)) ?? [];

function list(main) {
  const box = el("div", {});
  show(main, el("h1", {}, "Tables"), el("p", { class: "lead" }, "Files that never change. A lookup asks the ones above first."), box);
  follow(() => show(box, files().length ? el("table", {},
    el("thead", {}, el("tr", {}, ["Table", "Place"].map((h) => el("th", {}, h)), ["Size", "Entries", "Deletions"].map((h) => el("th", { class: "n" }, h)), el("th", {}, "First key"), el("th", {}, "Last key"))),
    el("tbody", {}, files().map((f) => el("tr", {},
      el("td", {}, el("a", { href: "#/tables/" + f.num }, f.num)), el("td", { class: "place" }, swatch(f.level), place(f.level)),
      el("td", { class: "n" }, size(f.size)), el("td", { class: "n" }, count(f.entries)), el("td", { class: "n" }, count(f.deletes)),
      el("td", { class: "key" }, short(text(f.min), 36)), el("td", { class: "key" }, short(text(f.max), 36))))))
    : el("p", { class: "quiet" }, "There is no table yet: all writes are in the memory and the log.")));
}

async function one(main, num) {
  const f = files().find((x) => String(x.num) === num);
  const back = el("p", {}, el("a", { href: "#/tables" }, "All tables"));
  let t;
  try {
    t = await get("table", { num });
  } catch {
    show(main, el("h1", {}, "Table " + num), el("p", {}, "It is gone: a merge has put its entries into other tables."), back);
    return;
  }
  const p = t.props, whole = t.size;
  const parts = [["blocks", p.data_bytes], ["index", p.index_bytes], ["filter", t.filter_bytes], ["rest", whole - p.data_bytes - p.index_bytes - t.filter_bytes]];
  const bar = el("div", { class: "parts", role: "img", "aria-label": parts.map(([n, b]) => `${n} ${size(b)}`).join(", ") }, parts.map(([n]) => el("i", { class: n })));
  parts.forEach(([, b], i) => { bar.children[i].style.flexGrow = b; });
  const most = Math.max(...t.blocks.map((b) => b.size));
  const blocks = el("div", { class: "blocks" }, t.blocks.map((b, i) => el("span", { class: b.error ? "bad" : null, title: `block ${i + 1} at byte ${b.offset}: ${size(b.size)}, ${b.error ?? count(b.entries) + " entries from " + short(text(b.first), 50)}` })));
  t.blocks.forEach((b, i) => { blocks.children[i].style.height = Math.max((b.size / most) * 56, 3) + "px"; });
  show(main, el("h1", {}, "Table " + num), el("p", { class: "lead" }, f ? [swatch(f.level), place(f.level), ", "] : null, `${size(whole)}, ${count(p.entries)} entries, ${percent(p.deletes, p.entries)} of them deletions, writes ${count(p.min_seq)} to ${count(p.max_seq)}`),
    bar, el("p", { class: "key-to" }, parts.map(([n, b]) => el("span", {}, el("i", { class: n }), `${n} ${size(b)}`))),
    el("h2", {}, plural(t.blocks.length, "block")), blocks,
    el("p", { class: "quiet" }, `A lookup reads one of them. The index in memory tells which, and the filter with ${p.filter_bits} bits per key whether it is worth it.`),
    el("h2", {}, "First entries"),
    el("table", { class: "keys" }, el("thead", {}, el("tr", {}, el("th", { class: "n" }, "Write"), el("th", {}, "Key"), el("th", {}, "Value"))),
      el("tbody", {}, t.entries.map((e) => el("tr", {}, el("td", { class: "n" }, count(e.seq)), el("td", { class: "key" }, short(text(e.key), 60)), el("td", { class: e.delete ? "gone" : "value" }, e.delete ? "deleted" : short(text(e.value), 120)))))),
    back);
}

export const tables = (main, num) => (num ? one(main, num) : list(main));

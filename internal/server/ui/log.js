// The log of the memory, and the list of tables as it is on the disk.
import { get } from "./api.js";
import { el, plural, show } from "./dom.js";
import { count, short, size, text } from "./format.js";
import { trouble } from "./live.js";

// change tells what an edit did to the tables.
const change = (e) => [
  e.in?.length ? "in: " + e.in.map((f) => `${f.num} at level ${f.level}`).join(", ") : null,
  e.out?.length ? "out: " + e.out.join(", ") : null,
].filter(Boolean).join("; ") || "no tables";

export async function log(main) {
  const box = el("div", {});
  const load = async () => {
    try {
      const x = await get("log");
      trouble(null);
      show(box, x.log ? [
        el("h2", {}, x.logs.at(-1)),
        el("p", { class: "quiet" }, `${size(x.log.size)}, ${count(x.log.writes)} writes in ${count(x.log.records)} batches. The last ones, newest first:`),
        el("table", { class: "keys" }, el("thead", {}, el("tr", {}, el("th", { class: "n" }, "At byte"), el("th", { class: "n" }, "Write"), el("th", {}, "Key"), el("th", {}, "Value"))),
          el("tbody", {}, x.log.last.toReversed().flatMap((r) => r.entries.map((e, i) => el("tr", {}, el("td", { class: "n" }, i ? "" : count(r.offset)), el("td", { class: "n" }, count(e.seq)), el("td", { class: "key" }, short(text(e.key), 60)), el("td", { class: e.delete ? "gone" : "value" }, e.delete ? "deleted" : short(text(e.value), 110)))))))] : null,
        el("h2", {}, x.manifest),
        el("p", { class: "quiet" }, "Which tables there are. The last ", plural(x.edits.length, "step"), ", newest first:"),
        el("table", {}, el("thead", {}, el("tr", {}, el("th", { class: "n" }, "Up to write"), el("th", {}, "Change"))),
          el("tbody", {}, x.edits.toReversed().map((e) => el("tr", {}, el("td", { class: "n" }, count(e.seq ?? 0)), el("td", {}, short(change(e), 400)))))));
    } catch (err) { trouble(err); }
  };
  show(main, el("h1", {}, "Log"),
    el("p", { class: "lead" }, "Every write goes here before it counts. After a crash the memory is filled from it again; once the memory is a table the log is removed."),
    el("div", { class: "row" }, el("button", { onclick: load }, "Read again")), box);
  await load();
}

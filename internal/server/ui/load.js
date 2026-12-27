// The same load on both strategies, side by side.
import { post } from "./api.js";
import { el, field, show } from "./dom.js";
import { count, size, time } from "./format.js";
import { act, live } from "./live.js";

const rows = [
  ["Operations per second", (x) => x.result.per_sec, count, "more"],
  ["Median", (x) => x.result.p50_ns, time, "less"],
  ["99 of 100 took at most", (x) => x.result.p99_ns, time, "less"],
  ["Longest", (x) => x.result.max_ns, time, "less"],
  ["Bytes written for each byte put in", (x) => x.result.write_amp, (n) => n.toFixed(1), "less"],
  ["Tables asked per read", (x) => x.result.tables_per_read, (n) => n.toFixed(2), "less"],
  ["Blocks looked into per read", (x) => x.result.blocks_per_read, (n) => n.toFixed(2), "less"],
  ["Size afterwards", (x) => x.bytes, size, "less"],
];

function result(list) {
  const lines = rows.filter(([, f]) => list.some((x) => f(x) > 0));
  const table = el("table", { class: "versus" },
    el("thead", {}, el("tr", {}, el("th", {}), list.map((x) => el("th", {}, x.strategy)))),
    el("tbody", {}, lines.map(([name, f, show, good]) => {
      const values = list.map(f), top = Math.max(...values), best = good === "more" ? top : Math.min(...values);
      return el("tr", {}, el("th", { scope: "row" }, name), values.map((v) => {
        const bar = el("i", { class: v === best ? "best" : null });
        bar.style.width = (100 * v) / top + "%";
        return el("td", {}, el("span", {}, show(v)), bar);
      }));
    })));
  return [table, el("p", { class: "quiet" }, "The darker bar is the better one. Both stores are in memory and start empty, so the numbers compare the strategies and not disks; the command bench measures a disk.")];
}

export function load(main) {
  const pick = el("select", {}, live.meta.loads.map((l) => el("option", { value: l.name, selected: l.name === "random" }, l.title)));
  const number = (v, max) => el("input", { type: "number", min: 1, max, value: v, required: true });
  const ops = number(100000, 200000), keys = number(50000, 200000), value = number(100, 1000);
  const out = el("div", { "aria-live": "polite" });
  show(main, el("h1", {}, "Load"),
    el("p", { class: "lead" }, "Leveled keeps one run in each level, tiered lets runs pile up before it merges them. The first is good for reads, the second writes less. Try what your load prefers."),
    el("form", { class: "row", onsubmit: (e) => {
      e.preventDefault();
      show(out, el("p", { class: "quiet" }, "Running on both, this takes some seconds."));
      act(e.submitter, () => post("load", { workload: pick.value, ops: Number(ops.value), keys: Number(keys.value), value_bytes: Number(value.value), seed: 1 })).then((r) => show(out, r ? result(r) : null));
    } }, field("Load", pick), field("Operations", ops), field("Keys", keys), field("Value bytes", value), el("button", { class: "main" }, "Run")), out);
}

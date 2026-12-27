// What the store did on its own: flushes, merges and moves.
import { get, post } from "./api.js";
import { el, plural, show } from "./dom.js";
import { count, size, time } from "./format.js";
import { act, follow, live, place, swatch, trouble } from "./live.js";

const verb = { flush: "Flushed", merge: "Merged", move: "Moved" };

function sentence(e) {
  const from = e.kind === "flush" ? "the memory" : `${plural(e.in.length, "table")} of ${e.from.length > 1 ? "levels" : "level"} ${[...new Set(e.from)].join(", ").replace(/, (\d+)$/, " and $1")}`;
  return [el("b", {}, verb[e.kind]), ` ${from} into `, swatch(e.to), e.kind === "move" ? place(e.to) : `${plural(e.out.length, "table")} of ${place(e.to)}`,
    e.dropped ? `, left out ${count(e.dropped)} old entries` : ""];
}

function cost(s) {
  const parts = [["log", s.log_bytes], ["flushes", s.flush_bytes], ["merges", s.merge_out]];
  const bar = el("div", { class: "parts cost" }, parts.map(([n]) => el("i", { class: n })));
  parts.forEach(([, b], i) => { bar.children[i].style.flexGrow = b; });
  const all = parts.reduce((n, p) => n + p[1], 0);
  return [
    el("p", { class: "lead" }, s.user_bytes ? `${size(s.user_bytes)} were put in, ${size(all)} were written to the disk: ${(all / s.user_bytes).toFixed(1)} bytes for each.` : "Nothing was written since the start."),
    bar, el("p", { class: "key-to" }, parts.map(([n, b]) => el("span", {}, el("i", { class: n }), `${n} ${size(b)}`)),
      s.stalled_ns ? el("span", {}, `writers waited ${time(s.stalled_ns)}`) : null)];
}

export async function work(main) {
  const top = el("div", {}), list = el("ol", { class: "events" });
  let last = 0, busy = false;
  const more = async () => {
    if (busy) return;
    busy = true;
    try {
      for (const e of await get("events", { after: last })) {
        last = e.id;
        const bar = el("span", { class: "io", title: `${size(e.bytes_in)} in, ${size(e.bytes_out)} out` }, el("i", { class: "in" }), el("i", { class: "out" }));
        const w = (n) => Math.min(Math.sqrt(n) / 6, 130) + "px";
        bar.children[0].style.width = w(e.bytes_in);
        bar.children[1].style.width = w(e.kind === "move" ? 0 : e.bytes_out);
        list.prepend(el("li", {}, el("time", {}, new Date(e.at).toLocaleTimeString("en-GB")), el("span", {}, sentence(e), el("small", {}, e.reason + (e.took_ns ? ", " + time(e.took_ns) : ""))), bar));
      }
      while (list.children.length > 60) list.lastChild.remove();
    } catch (err) { trouble(err); }
    busy = false;
  };
  show(main, el("h1", {}, "Work"), top,
    live.meta.write ? el("div", { class: "row" }, el("button", { onclick: (e) => act(e.target, () => post("compact", {})) }, "Merge everything now")) : null,
    el("p", { class: "quiet" }, "Newest first. The bars show what was read, and below it what was written."), list);
  follow((s) => { show(top, cost(s)); more(); });
}

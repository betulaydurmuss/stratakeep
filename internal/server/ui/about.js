import { el, show } from "./dom.js";
import { count, size } from "./format.js";
import { live } from "./live.js";

const terms = [
  ["Memory", "Writes are kept in a sorted list, and in a log for the case of a crash. When it is full, the list becomes a table of level 0."],
  ["Table", "A file of sorted entries in blocks, with an index and a filter. It is never changed, only replaced."],
  ["Run", "Tables that share no key. A lookup needs one table of a run at most, but has to ask every run."],
  ["Filter", "A few bits per key that tell for sure that a key is not in a table. Now and then it lets a question through for nothing."],
  ["Merge", "Several tables become new ones of a deeper level. Values that were replaced and keys that were deleted are left out if no snapshot sees them."],
];

export function about(main) {
  const r = live.meta.recovered, s = live.stats;
  show(main, el("h1", {}, "About"),
    el("p", { class: "lead" }, "stratakeep is a key-value store that lives inside a program. It never writes to the middle of a file: new entries lie on top, and sink from layer to layer as they grow old."),
    el("dl", { class: "terms" }, terms.flatMap(([t, d]) => [el("dt", {}, t), el("dd", {}, d)])),
    el("h2", {}, "This store"),
    el("dl", { class: "terms" },
      el("dt", {}, "Where"), el("dd", {}, live.meta.title, live.meta.write ? "" : ", for reading only"),
      el("dt", {}, "At the start"), el("dd", {}, `read ${count(r.logs)} logs with ${count(r.writes)} writes`, r.lost ? `, and left out ${size(r.lost)} of a write that a crash had cut off` : ""),
      el("dt", {}, "Cache"), el("dd", {}, s ? `${size(s.cache.bytes)} of ${size(s.cache.limit)} in ${count(s.cache.blocks)} blocks, ${count(s.cache.hits)} hits and ${count(s.cache.misses)} misses` : ""),
      el("dt", {}, "Version"), el("dd", {}, live.meta.version)),
    el("p", {}, el("a", { href: "https://github.com/betulaydurmuss/stratakeep", rel: "noreferrer" }, "Source and documentation")));
}

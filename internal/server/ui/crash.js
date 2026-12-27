// Lets the power go out at every change to the disk.
import { post } from "./api.js";
import { el, field, plural, show } from "./dom.js";
import { count } from "./format.js";
import { act } from "./live.js";

const doing = { write: "writing to", sync: "syncing", create: "creating", rename: "renaming", remove: "removing", syncdir: "syncing the directory", link: "linking" };

const tell = (p, i) => `${i + 1}, before ${doing[p.op] ?? p.op}${p.op === "syncdir" ? "" : " " + p.file}: ${p.acked} of the batches had returned, ${p.kept} were there after the restart` + (p.error ? `. ${p.error}` : "");

function result(r) {
  const lost = r.points.filter((p) => p.acked > p.kept), broken = r.points.filter((p) => p.error);
  const most = Math.max(0, ...lost.map((p) => p.acked - p.kept));
  const said = el("p", { class: "said" }, "Point at a square to read what happened there.");
  const verdict = broken.length ? `${plural(broken.length, "crash")} left a store that is damaged.`
    : lost.length ? `The store opened every time. ${count(lost.length)} crashes took the last batches with them, at most ${most}, but never one from the middle.`
      : "The store opened every time, and every batch whose write had returned was there.";
  const grid = el("div", { class: "points" }, r.points.map((p, i) => {
    const n = Math.max(p.acked - p.kept, 0);
    return el("span", { class: p.error ? "bad" : n ? "lost" + (n > most / 2 ? " many" : "") : "kept", title: tell(p, i) });
  }));
  grid.addEventListener("pointerover", (e) => { const i = [...grid.children].indexOf(e.target); if (i >= 0) said.textContent = tell(r.points[i], i); });
  return [el("h2", {}, `${count(r.points.length)} crashes`), el("p", {}, verdict), grid,
    el("p", { class: "key-to" }, el("span", {}, el("i", { class: "kept" }), "all there"), el("span", {}, el("i", { class: "lost" }), "last batches lost"), el("span", {}, el("i", { class: "bad" }), "damaged")), said];
}

export function crash(main) {
  const strategy = el("select", {}, ["leveled", "tiered"].map((s) => el("option", {}, s)));
  const sync = el("select", {}, el("option", { value: "" }, "waits for the disk"), el("option", { value: "1" }, "does not wait"));
  const kind = el("select", {}, el("option", { value: "" }, "is lost"), el("option", { value: "1" }, "is kept by chance"));
  const writes = el("input", { type: "number", min: 1, max: 400, value: 150, required: true });
  const out = el("div", { "aria-live": "polite" });
  show(main, el("h1", {}, "Crash"),
    el("p", { class: "lead" }, "A store in memory is written to, and before every single change to its files the power goes out. Each time the store is opened from what was left, and its content is compared with what it had at any time before. While it opens, the power goes out once more."),
    el("form", { class: "row", onsubmit: (e) => {
      e.preventDefault();
      show(out, el("p", { class: "quiet" }, "Crashing, this takes some seconds."));
      act(e.submitter, () => post("crash", { writes: Number(writes.value), strategy: strategy.value, no_sync: !!sync.value, kind: !!kind.value, seed: 1 })).then((r) => show(out, r ? result(r) : null));
    } }, field("Batches", writes), field("Strategy", strategy), field("A write", sync), field("What was not synced", kind), el("button", { class: "main" }, "Crash it")), out);
}

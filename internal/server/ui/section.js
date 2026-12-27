// The cut through the store: memory on top, below it the levels with their
// tables. From left to right run the keys.
import { svg } from "./dom.js";
import { count, raw, short, size, text } from "./format.js";
import { layer } from "./live.js";

const ROW = 30, PAD = 9, LEFT = 104, TOP = 26;

const find = (list, k) => {
  let a = 0, b = list.length;
  while (a < b) {
    const m = (a + b) >> 1;
    if (list[m] < k) a = m + 1; else b = m;
  }
  return a;
};

// layout gives every run a row, and every key a place.
function layout(stats, width) {
  const files = stats.levels.flatMap((l) => l.runs.flatMap((r) => r.files));
  const ends = [...new Set(files.flatMap((f) => [raw(f.min), raw(f.max)]))].sort((a, b) => (a < b ? -1 : a > b ? 1 : 0));
  const x = (rank) => LEFT + 8 + (rank / Math.max(ends.length - 1, 1)) * (width - LEFT - 20);
  const at = (k) => {
    const i = find(ends, k);
    return x(ends[i] === k ? i : Math.min(Math.max(i - 0.5, 0), ends.length - 1));
  };
  const rows = new Map();
  let y = TOP;
  const bands = [{ level: -1, y, height: 46 }];
  rows.set("-1", y + 23);
  y += 46;
  const deepest = Math.max(1, ...stats.levels.filter((l) => l.runs.length).map((l) => l.level));
  for (const l of stats.levels) {
    if (l.level > deepest) break;
    const height = Math.max(l.runs.length, 1) * ROW + 2 * PAD;
    bands.push({ level: l.level, y, height, data: l });
    l.runs.forEach((r, i) => rows.set(l.level + "/" + r.id, y + PAD + i * ROW + ROW / 2));
    y += height;
  }
  return { at, rows, bands, deepest, bottom: y };
}

function stones(band, at) {
  return band.data.runs.flatMap((run, i) => run.files.map((f) => {
    const a = at(raw(f.min)), b = at(raw(f.max)), w = Math.max(b - a, 5);
    const label = `table ${f.num}: ${count(f.entries)} entries, ${size(f.size)}, ${short(text(f.min), 40)} to ${short(text(f.max), 40)}`;
    return svg("a", { href: "#/tables/" + f.num, class: "stone", "aria-label": label },
      svg("title", {}, label),
      svg("rect", { x: a, y: band.y + PAD + i * ROW + 3, width: w, height: ROW - 6, rx: Math.min(7, w / 2) }),
      w > 34 ? svg("text", { x: a + w / 2, y: band.y + PAD + i * ROW + ROW / 2 + 4 }, f.num) : null);
  }));
}

const wave = (y, width) => {
  let d = `M0 ${y}`;
  for (let x = 0; x < width; x += 80) d += `q20 -5 40 0t40 0`;
  return d;
};

// hole draws the way of a lookup: down through all that was asked, with a
// number at each stop.
function hole(drill, l) {
  const x = l.at(raw(drill.key));
  const stops = drill.path.steps.map((s) => [s, l.rows.get(s.level < 0 ? "-1" : s.level + "/" + s.run)]).filter((s) => s[1]);
  if (!stops.length) return null;
  const last = stops.at(-1);
  return svg("g", { class: "hole" },
    svg("path", { d: `M${x} 6V${last[1]}`, class: "shaft" }),
    svg("path", { d: `M${x - 7} 2h14l-7 9z`, class: "tip" }),
    stops.map(([s, y], i) => svg("g", { class: "stop " + s.result },
      svg("circle", { cx: x, cy: y, r: 10 }), svg("text", { x, y: y + 4 }, i + 1))));
}

export function section(stats, drill, width) {
  const l = layout(stats, width), empty = 6 - l.deepest;
  const height = l.bottom + (empty ? 40 : 6);
  const full = Math.min(stats.memory / stats.memory_limit, 1);
  const root = svg("svg", { class: "section", viewBox: `0 0 ${width} ${height}`, width, height, role: "group", "aria-label": "Levels of the store" });
  for (const b of l.bands) {
    root.append(svg("rect", { class: "band " + layer(b.level), x: 0, y: b.y, width, height: b.height + 1 }));
    if (b.level >= 0) root.append(svg("path", { class: "edge", d: wave(b.y, width) }));
    root.append(svg("text", { class: "name " + layer(b.level), x: 12, y: b.y + 20 }, b.level < 0 ? "Memory" : "Level " + b.level),
      svg("text", { class: "size " + layer(b.level), x: 12, y: b.y + 36 }, b.level < 0 ? size(stats.memory) : b.data.runs.length ? size(b.data.bytes) : "empty"));
    if (b.level >= 0) root.append(...stones(b, l.at));
  }
  root.append(
    svg("rect", { class: "gauge", x: LEFT + 8, y: TOP + 11, width: width - LEFT - 20, height: 24, rx: 4 }),
    svg("rect", { class: "gauge full", x: LEFT + 8, y: TOP + 11, width: full * (width - LEFT - 20), height: 24, rx: 4 }),
    svg("text", { class: "size mem", x: LEFT + 20, y: TOP + 27 }, `${count(stats.memory_entries)} entries, becomes a table at ${size(stats.memory_limit)}`));
  if (empty) {
    root.append(svg("rect", { class: "band rock", x: 0, y: l.bottom, width, height: 40 }),
      svg("text", { class: "size rock", x: 12, y: l.bottom + 24 }, empty === 1 ? "Level 6 is empty" : `Levels ${l.deepest + 1} to 6 are empty`));
  }
  if (drill) root.append(hole(drill, l) ?? "");
  return root;
}

// Keeps the state of the store that the server streams.
import { stream } from "./api.js";
import { el } from "./dom.js";

export const live = { stats: null, meta: null };
const listeners = new Set();

// follow calls f now and with every change until the page is left.
export function follow(f) {
  listeners.add(f);
  if (live.stats) f(live.stats);
}
export const leave = () => listeners.clear();

const box = document.getElementById("trouble");
export function trouble(err) {
  box.hidden = !err;
  box.textContent = err ? "It did not work: " + err.message + "." : "";
}

let lost = false;
export function connect() {
  return new Promise((ready) => {
    const s = stream();
    s.onmessage = (e) => {
      if (lost) trouble(null);
      lost = false;
      live.stats = JSON.parse(e.data);
      for (const l of live.stats.levels) l.runs ??= [];
      ready();
      for (const f of listeners) f(live.stats);
    };
    s.onerror = () => {
      lost = true;
      trouble(new Error("the panel does not answer; this page shows the last state it knows"));
      ready();
    };
  });
}

// act runs a request for a button that cannot be pressed meanwhile.
export async function act(button, f) {
  button.disabled = true;
  trouble(null);
  try {
    return await f();
  } catch (err) {
    trouble(err);
    return null;
  } finally {
    button.disabled = false;
  }
}

export const swatch = (level) => el("i", { class: "swatch " + layer(level), "aria-hidden": "true" });
export const layer = (level) => (level < 0 ? "mem" : "l" + level);
export const place = (level) => (level < 0 ? "memory" : "level " + level);

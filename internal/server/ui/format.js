// Turns bytes, numbers and times into text.

const utf8 = new TextDecoder("utf-8", { fatal: true });

// raw turns base64 into a string with one character per byte. Such strings
// compare like the bytes do.
export const raw = (b64) => atob(b64 ?? "");

const bytesOf = (bin) => Uint8Array.from(bin, (c) => c.charCodeAt(0));

// text shows bytes: as they are if they are text, else in hex.
export function text(b64) {
  const b = bytesOf(raw(b64));
  try {
    const s = utf8.decode(b);
    if (!/[\x00-\x08\x0b-\x1f\x7f]/.test(s)) return s === "" ? "(empty)" : s;
  } catch { /* no text */ }
  return "0x" + [...b.slice(0, 200)].map((x) => x.toString(16).padStart(2, "0")).join("") + (b.length > 200 ? "…" : "");
}

export const encode = (s) => btoa(Array.from(new TextEncoder().encode(s), (c) => String.fromCharCode(c)).join(""));

export const short = (s, n) => (s.length > n ? s.slice(0, n - 1) + "…" : s);

export const count = (n) => Math.round(n).toLocaleString("en");

export function size(n) {
  if (n < 1024) return n + " B";
  let unit = "";
  for (unit of ["KiB", "MiB", "GiB", "TiB"]) {
    n /= 1024;
    if (n < 1024) break;
  }
  return (n < 10 ? n.toFixed(1) : Math.round(n)) + " " + unit;
}

export function time(ns) {
  if (ns >= 1e9) return (ns / 1e9).toFixed(2) + " s";
  if (ns >= 1e6) return (ns / 1e6).toFixed(ns >= 1e7 ? 0 : 1) + " ms";
  return (ns / 1e3).toFixed(1) + " µs";
}

export const percent = (part, all) => (all ? ((100 * part) / all).toFixed(part && part < all / 100 ? 1 : 0) + "%" : "none yet");

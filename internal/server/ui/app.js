import { get } from "./api.js";
import { el, show } from "./dom.js";
import { connect, leave, live, trouble } from "./live.js";
import { store } from "./store.js";
import { keys } from "./keys.js";
import { tables } from "./tables.js";
import { log } from "./log.js";
import { work } from "./work.js";
import { load } from "./load.js";
import { crash } from "./crash.js";
import { about } from "./about.js";

const pages = {
  section: ["Section", store],
  keys: ["Keys", keys],
  tables: ["Tables", tables],
  log: ["Log", log],
  work: ["Work", work],
  load: ["Load", load],
  crash: ["Crash", crash],
  about: ["About", about],
};

const main = document.getElementById("main"), core = document.getElementById("core");

async function draw() {
  const [name, arg = ""] = location.hash.replace(/^#\/?/, "").split("/");
  const page = pages[name] ? name : "section";
  leave();
  trouble(null);
  show(core, el("a", { class: "cap", href: "#/section" }, "stratakeep"),
    Object.entries(pages).map(([id, [title]]) => el("a", { href: "#/" + id, class: "layer " + id, "aria-current": id === page ? "page" : null }, title)));
  document.title = pages[page][0] + " - stratakeep";
  main.dataset.page = page;
  try {
    live.meta ??= await get("meta");
    await pages[page][1](main, decodeURIComponent(arg));
  } catch (err) {
    trouble(err);
  }
  scrollTo(0, 0);
}

addEventListener("hashchange", draw);
await connect();
draw();

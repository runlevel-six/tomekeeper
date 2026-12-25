// A page for tome.js to run in: the list and the article side by side.
//
// gestures.test.mjs gets by with a handful of hand-built elements. The split view
// moves whole lists and articles about, so it needs a tree, selectors and a little
// geometry. Still node and nothing else, and still only what tome.js touches: a
// selector or a tag this does not understand throws, rather than matching nothing and
// sending the script down a path no browser takes.
//
// The layout is as simple as the questions asked of it. Every row is 100 pixels tall,
// the window is 500, and an element that is not displayed measures zero, which is what
// a browser says of one.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";
import vm from "node:vm";

const here = dirname(fileURLToPath(import.meta.url));
const source = readFileSync(join(here, "..", "static", "tome.js"), "utf8");

export const rowHeight = 100;

// --- a small document -----------------------------------------------------

const voids = new Set(["input", "br", "img"]);

function compound(text) {
  const tests = [];
  let rest = text;
  const take = (pattern, make) => {
    const m = pattern.exec(rest);
    if (!m) return false;
    rest = rest.slice(m[0].length);
    tests.push(make(m));
    return true;
  };
  take(/^[a-z][a-z0-9]*/, (m) => (el) => el.tagName === m[0].toUpperCase());
  while (rest) {
    const ok =
      take(/^\.([\w-]+)/, (m) => (el) => el.classList.contains(m[1])) ||
      take(/^#([\w-]+)/, (m) => (el) => el.id === m[1]) ||
      take(/^\[([\w-]+)\]/, (m) => (el) => el.hasAttribute(m[1])) ||
      take(/^\[([\w-]+)(\*?)='([^']*)'\]/, (m) => (el) => {
        const value = el.getAttribute(m[1]);
        return value !== null && (m[2] ? value.includes(m[3]) : value === m[3]);
      });
    if (!ok) throw new Error("the stub does not understand the selector " + text);
  }
  return (el) => tests.every((test) => test(el));
}

const selectors = new Map();

function matches(el, selector) {
  if (!selectors.has(selector)) {
    selectors.set(selector, selector.split(",").map((one) => one.trim().split(/\s+/).map(compound)));
  }
  return selectors.get(selector).some((parts) => {
    if (!parts[parts.length - 1](el)) return false;
    let at = el.parentElement;
    for (let i = parts.length - 2; i >= 0; i--) {
      while (at && !parts[i](at)) at = at.parentElement;
      if (!at) return false;
      at = at.parentElement;
    }
    return true;
  });
}

class Node {
  constructor(tag) {
    this.tagName = tag.toUpperCase();
    this.attributes = new Map();
    this.childNodes = [];
    this.parentNode = null;
    this.listeners = new Map();
    this.scrollTop = 0;
    this.scrollWidth = 100;
    this.clientWidth = 100;
    const el = this;
    this.classList = {
      list: () => (el.getAttribute("class") || "").split(/\s+/).filter(Boolean),
      contains(name) { return this.list().includes(name); },
      add(name) { if (!this.contains(name)) el.setAttribute("class", [...this.list(), name].join(" ")); },
      remove(name) { el.setAttribute("class", this.list().filter((n) => n !== name).join(" ")); },
    };
    this.style = {
      props: new Map(),
      setProperty(k, v) { this.props.set(k, v); },
      removeProperty(k) { this.props.delete(k); },
    };
  }
  // As in a browser: what is at the top of a fragment has a parent and no parent element.
  get parentElement() {
    return this.parentNode && this.parentNode.tagName !== "#FRAGMENT" ? this.parentNode : null;
  }
  get id() { return this.getAttribute("id") || ""; }
  get href() { return this.getAttribute("href"); }
  get target() { return this.getAttribute("target") || ""; }
  get hidden() { return this.hasAttribute("hidden"); }
  set hidden(value) { if (value) this.setAttribute("hidden", ""); else this.removeAttribute("hidden"); }
  getAttribute(k) { return this.attributes.get(k) ?? null; }
  setAttribute(k, v) { this.attributes.set(k, String(v)); }
  removeAttribute(k) { this.attributes.delete(k); }
  hasAttribute(k) { return this.attributes.has(k); }

  get children() { return this.childNodes.filter((n) => typeof n !== "string"); }
  get textContent() {
    return this.childNodes.map((n) => (typeof n === "string" ? n : n.textContent)).join("");
  }
  set textContent(text) { this.childNodes = [text]; }
  get outerHTML() {
    const tag = this.tagName.toLowerCase();
    const attrs = [...this.attributes].map(([k, v]) => ` ${k}="${v}"`).join("");
    if (voids.has(tag)) return `<${tag}${attrs}>`;
    return `<${tag}${attrs}>${this.innerHTML}</${tag}>`;
  }
  get innerHTML() {
    return this.childNodes.map((n) => (typeof n === "string" ? n : n.outerHTML)).join("");
  }

  append(node) {
    if (typeof node === "string") { this.childNodes.push(node); return; }
    if (node.tagName === "#FRAGMENT") {
      [...node.childNodes].forEach((child) => this.append(child));
      node.childNodes = [];
      return;
    }
    node.remove();
    node.parentNode = this;
    this.childNodes.push(node);
  }
  remove() {
    if (!this.parentNode) return;
    const siblings = this.parentNode.childNodes;
    siblings.splice(siblings.indexOf(this), 1);
    this.parentNode = null;
  }
  replaceWith(node) {
    node.remove();
    const siblings = this.parentNode.childNodes;
    node.parentNode = this.parentNode;
    siblings.splice(siblings.indexOf(this), 1, node);
    this.parentNode = null;
  }
  replaceChildren(...nodes) {
    this.children.forEach((child) => child.remove());
    this.childNodes = [];
    nodes.forEach((node) => this.append(node));
  }

  descendants() { return this.children.flatMap((child) => [child, ...child.descendants()]); }
  querySelectorAll(selector) { return this.descendants().filter((el) => matches(el, selector)); }
  querySelector(selector) { return this.querySelectorAll(selector)[0] || null; }
  closest(selector) {
    for (let el = this; el; el = el.parentElement) if (matches(el, selector)) return el;
    return null;
  }
  contains(other) {
    for (let el = other; el; el = el.parentElement) if (el === this) return true;
    return false;
  }

  addEventListener(type, fn) {
    if (!this.listeners.has(type)) this.listeners.set(type, []);
    this.listeners.get(type).push(fn);
  }
  removeEventListener(type, fn) {
    this.listeners.set(type, (this.listeners.get(type) || []).filter((other) => other !== fn));
  }
  hear(type, event) { (this.listeners.get(type) || []).forEach((fn) => fn(event)); }
}

function parse(html) {
  const root = new Node("#fragment");
  let at = root;
  const token = /<!--[^]*?-->|<\/([a-z0-9]+)>|<([a-z0-9]+)((?:\s+[\w-]+(?:="[^"]*")?)*)\s*>|[^<]+/g;
  let end = 0;
  for (const m of html.matchAll(token)) {
    if (m.index !== end) throw new Error("the stub cannot parse " + html.slice(end, end + 60));
    end = m.index + m[0].length;
    if (m[1]) {
      if (at.tagName !== m[1].toUpperCase()) throw new Error(`</${m[1]}> closes ${at.tagName}`);
      at = at.parentNode;
    } else if (m[2]) {
      const el = new Node(m[2]);
      for (const a of m[3].matchAll(/([\w-]+)(?:="([^"]*)")?/g)) {
        el.setAttribute(a[1], (a[2] ?? "").replaceAll("&quot;", `"`).replaceAll("&amp;", "&"));
      }
      at.append(el);
      if (!voids.has(m[2])) at = el;
    } else if (!m[0].startsWith("<!--")) {
      at.append(m[0]);
    }
  }
  return root;
}

// --- the markup -----------------------------------------------------------
//
// What the templates draw, with nothing in it that tome.js does not look at. That the
// templates draw these is split_integration_test.go's to say.

// place is where a set of controls is: "" for the row, "reader-" or "bar-".
export function controls(id, { place = "", oob = false, read = false, starred = false } = {}) {
  const own = place + "actions-" + id;
  const form = (what, on = false) => `<form action="/articles/${id}/${what}">` +
    `<input type="hidden" name="on" value="${!on}"><button aria-pressed="${on}">${what}</button></form>`;
  return `<span class="actions" id="${own}" data-article="${id}" data-read="${read}"` +
    `${oob ? ' hx-swap-oob="true"' : ""}>${form("star", starred)}${form("keep")}${form("read", read)}</span>`;
}

// response is what the server answers a press with: the set that was pressed, and then
// the others.
export function response(id, place, state) {
  return controls(id, { place, ...state }) + ["", "reader-", "bar-"].filter((other) => other !== place)
    .map((other) => controls(id, { place: other, oob: true, ...state })).join("");
}

function row(id, from, read) {
  return `<article class="entry${read ? " is-read" : ""}" data-article="${id}">` +
    `<h2><a href="/articles/${id}?from=${from}">Article ${id}</a></h2>` +
    `<p class="excerpt">Words</p>${controls(id, { read })}</article>`;
}

// A search is its form and its results. A result has no buttons, and the list nothing to
// mark on the way past or at its end.
function searchMarkup({ from, ids, read = [] }) {
  return `<div class="search" data-title="Search — Tomekeeper"><form class="search-form" action="/search">` +
    `<input name="q"><button class="go">Search</button><a class="clear" href="/search?q=x">Clear filters</a></form>` +
    ids.map((id) => `<div class="result${read.includes(id) ? " is-read" : ""}" data-article="${id}">` +
      `<h2><a href="/articles/${id}?from=${encodeURIComponent(from)}">Article ${id}</a></h2></div>`).join("") + `</div>`;
}

export function listMarkup({ from = "unread", ids, read = [] }) {
  if (from.startsWith("search")) return searchMarkup({ from, ids, read });
  return `<div class="stream" data-keyboard="stream" data-title="Unread — Tomekeeper" data-mark-on-scroll="1">` +
    ids.map((id) => row(id, from, read.includes(id))).join("") +
    `<div class="stream-end" data-pull-to-mark=""><a class="mark-read" href="/mark-read?from=${from}">Mark</a></div></div>`;
}

export function articleMarkup(id, { from = "unread", up = "/", ids = [] } = {}) {
  const i = ids.indexOf(id);
  const link = (rel, other) => (other === undefined ? ""
    : `<a rel="${rel}" href="/articles/${other}?from=${encodeURIComponent(from)}">${rel}</a>`);
  return `<article class="reader" data-article="${id}" data-title="Article ${id} — Tomekeeper">` +
    `<nav class="reader-nav"><a class="back" rel="up" href="${attr(up)}">Unread</a>` +
    link("prev", i > 0 ? ids[i - 1] : undefined) +
    link("next", i >= 0 && i < ids.length - 1 ? ids[i + 1] : undefined) +
    `</nav><h1>Article ${id}</h1>${controls(id, { place: "reader-", read: true })}` +
    `<div class="body"><p>Prose <a href="https://example.com/">away</a></p></div></article>` +
    `<section class="reader-bar"><a rel="up" href="${attr(up)}">Back</a>${controls(id, { place: "bar-", read: true })}` +
    `${link("next", i >= 0 && i < ids.length - 1 ? ids[i + 1] : undefined)}</section>`;
}

// As the templates escape an address, and parse undoes it.
const attr = (value) => value.replaceAll("&", "&amp;").replaceAll(`"`, "&quot;");

const head = (open) =>
  `<button class="list-toggle" aria-controls="list-pane" aria-expanded="true" hidden>Hide list</button>` +
  `<p class="placeholder pane-empty"${open ? " hidden" : ""}>Choose</p>`;

// --- the window -----------------------------------------------------------

/**
 * page is "list", "article" (opened from a list), "bare" (an article opened from
 * nowhere), or "form", a search with nothing found yet. from and listPath are the list's
 * token and its page. storage, session and history are what outlives one document: the
 * browser's two stores, and its history.
 */
export function open({
  page = "list", ids = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10], id = 1, read = [],
  width = 1200, height = 500, scripting = true, storage = new Map(),
  session = new Map(), history = null, scrollY = 0, hold = false, from = "unread", listPath = "/",
} = {}) {
  const document = new Node("#document");
  const start = {
    list: listPath, article: `/articles/${id}?from=${encodeURIComponent(from)}`, bare: `/articles/${id}`, form: "/search",
  }[page];
  // Results have no article before or after them.
  const opened = (n) => articleMarkup(n, { from, up: listPath, ids: from.startsWith("search") ? [] : ids });

  let main;
  if (page === "list") {
    main = `<div class="list-pane" id="list-pane" data-from="${attr(from)}" data-path="${attr(listPath)}">${listMarkup({ from, ids, read })}</div>` +
      `<div class="article-pane" id="article-pane" hidden>${head(false)}<div class="article-slot"></div></div>`;
  } else if (page === "article") {
    main = `<div class="list-pane" id="list-pane" data-from="${attr(from)}" data-path="${attr(listPath)}" hidden></div>` +
      `<div class="article-pane" id="article-pane">${head(true)}<div class="article-slot">${opened(id)}</div></div>`;
  } else if (page === "bare") {
    main = articleMarkup(id);
  } else {
    main = searchMarkup({ from: "search:", ids: [] });
  }
  document.append(parse(
    `<body data-unread="9"><header class="chrome"><span class="badge count">9</span>` +
    `<a class="tool reload" href="${attr(start)}">Reload</a></header>` +
    `<nav class="sidebar"><button class="shortcuts-open">Keyboard shortcuts</button></nav><main>${main}</main>` +
    `<div class="shortcuts" id="shortcuts"><h2>Keyboard shortcuts</h2><button>Close</button></div></body>`));
  const body = document.children[0];
  document.body = body;
  document.title = "(9) Page — Tomekeeper";
  document.visibilityState = "visible";
  document.getElementById = (wanted) => document.descendants().find((el) => el.id === wanted) || null;
  document.createElement = (tag) => {
    const el = new Node(tag);
    if (tag === "template") {
      Object.defineProperty(el, "innerHTML", { set(html) { el.content = parse(html); } });
    }
    return el;
  };
  document.activeElement = body;
  // As tall as its rows, by the definition below.
  document.documentElement = { get scrollHeight() { return document.scrollHeight; } };

  const state = { width, height, clock: 1000 };
  const split = () => scripting && state.width >= 1056;
  const pane = () => document.querySelector(".list-pane");
  const articles = () => document.querySelector(".article-pane");

  // display answers what the stylesheet would. The two halves are the only elements
  // it hides, and the bar under an article; anything inside them goes with them.
  function displayed(el) {
    if (!document.contains(el)) return false;
    for (let at = el; at; at = at.parentElement) {
      if (at === pane()) {
        if (split() ? body.hasAttribute("data-list-hidden") : at.hidden) return false;
      } else if (at === articles()) {
        if (!split() && at.hidden) return false;
      } else if (at.classList.contains("reader-bar")) {
        if (state.width >= 1056) return false;
      } else if (at !== document && at.hidden) {
        return false;
      }
    }
    return true;
  }

  const zero = { top: 0, bottom: 0, left: 0, width: 0, height: 0 };
  Node.prototype.getBoundingClientRect = function () { return rect(this); };
  function rect(el) {
    if (!displayed(el)) return zero;
    const box = (top, h) => ({ top, bottom: top + h, left: 0, width: 300, height: h });
    if (el === pane()) return box(split() ? 0 : -window.scrollY, state.height);
    const entry = el.closest(".entry, .result");
    if (entry) {
      const index = document.querySelectorAll(".entry, .result").indexOf(entry);
      const scrolled = split() && pane() ? pane().scrollTop : window.scrollY;
      return box(index * rowHeight - scrolled, rowHeight);
    }
    return box(-window.scrollY, 3000);
  }
  Node.prototype.scrollIntoView = function () {
    if (!displayed(this)) return;
    const { top, bottom } = rect(this);
    const by = top < 0 ? top : Math.max(0, bottom - state.height);
    if (split() && this.closest(".list-pane")) pane().scrollTop += by;
    else window.scrollY += by;
  };
  Node.prototype.focus = function (options) {
    document.activeElement = this;
    focused.push({ el: this, options });
  };
  Node.prototype.blur = function () {
    if (document.activeElement === this) document.activeElement = body;
  };
  // The shortcuts, as a browser opens and closes them: focus goes in, and comes back out
  // unless the drawer is open underneath. Then it is still in the panel when the panel
  // hears that it has closed, and only afterwards nowhere.
  const panel = document.querySelector(".shortcuts");
  let drawerOpen = false;
  let before = null;
  function setPanel(newState) {
    panel.hear("beforetoggle", { newState });
    if (newState === "open") {
      before = drawerOpen ? null : document.activeElement;
      document.activeElement = panel;
    } else if (before && panel.contains(document.activeElement)) {
      document.activeElement = before;
    }
    panel.hear("toggle", { newState });
    if (newState === "closed" && panel.contains(document.activeElement)) document.activeElement = body;
    state.panel = newState;
  }
  panel.showPopover = () => setPanel("open");
  Node.prototype.click = function () { click(this); };
  Node.prototype.dispatchEvent = function (event) { this.hear(event.type, event); };
  Object.defineProperty(Node.prototype, "clientHeight", {
    configurable: true, get() { return state.height; },
  });
  Object.defineProperty(Node.prototype, "scrollHeight", {
    configurable: true,
    get() { return this.querySelectorAll(".entry, .result").length * rowHeight; },
  });
  const focused = [];

  // --- history and navigation. left is every time the page was left: by a link
  // followed, an address set or a reload.
  const left = [];
  const entries = history || [{ url: start, state: null }];
  let at = entries.length - 1;
  const location = {
    get pathname() { return entries[at].url.split("?")[0]; },
    get search() { const q = entries[at].url.split("?")[1]; return q ? "?" + q : ""; },
    get href() { return "https://tome.example" + entries[at].url; },
    set href(url) { left.push(url); },
    reload() { left.push("reload"); },
  };
  const historyCalls = [];
  const windowListeners = new Map();
  const hearWindow = (type, event = {}) => (windowListeners.get(type) || []).forEach((fn) => fn(event));

  // --- a server whose answers a test can hold back and choose.
  const requests = [];
  const server = {
    article: (n) => ({ headers: { "Tome-Pane": "article", "HX-Trigger": `{"tome:unread":{"count":${20 - n}}}` },
      html: opened(n) + controls(n, { oob: true, read: true }) }),
    list: () => ({ headers: { "Tome-Pane": "list" }, html: listMarkup({ from, ids, read }) }),
  };
  function fetch(url, options) {
    return new Promise((resolve, reject) => {
      const request = { url, options };
      request.answer = (with_ = {}) => {
        if (with_.fails) { reject(new Error("the network is down")); return; }
        const path = new URL(url, "https://tome.example").pathname;
        const reply = {
          ...(path === "/list" ? server.list() : server.article(Number(path.split("/").pop()))), ...with_,
        };
        resolve({
          ok: (reply.status ?? 200) < 400, status: reply.status ?? 200, redirected: !!reply.redirected,
          headers: { get: (name) => reply.headers[name] ?? null },
          text: () => Promise.resolve(reply.html),
        });
      };
      requests.push(request);
      if (!hold) request.answer();
    });
  }

  // --- observers report when a test draws a frame, as a browser does after layout.
  const observers = new Set();
  class IntersectionObserver {
    constructor(fn, options) { this.fn = fn; this.root = options.root; this.targets = new Map(); observers.add(this); }
    observe(el) { if (!this.targets.has(el)) this.targets.set(el, null); }
    unobserve(el) { this.targets.delete(el); }
    disconnect() { this.targets.clear(); observers.delete(this); }
  }
  function frame() {
    [...observers].forEach((observer) => {
      const records = [];
      observer.targets.forEach((was, target) => {
        const boundingClientRect = rect(target);
        const now = displayed(target) && displayed(observer.root || body) &&
          boundingClientRect.bottom > 0 && boundingClientRect.top < state.height;
        if (now === was) return;
        observer.targets.set(target, now);
        records.push({ target, isIntersecting: now, boundingClientRect, rootBounds: { top: 0 } });
      });
      if (records.length) observer.fn(records, observer);
    });
  }

  const timers = new Map();
  let nextTimer = 1;
  const media = new Map();
  const asked = [];
  const answers = (query) => ({
    "(min-width: 66em) and (scripting: enabled)": split(),
    "(min-width: 87.5em)": state.width >= 1400,
    "(max-width: 34rem)": state.width <= 544,
  })[query];

  const window = {
    get scrollY() { return state.scrollY; },
    set scrollY(v) { state.scrollY = Math.max(0, v); },
    scrollTo(x, y) { this.scrollY = y; hearWindow("scroll"); },
    get innerWidth() { return state.width; },
    get innerHeight() { return state.height; },
    addEventListener(type, fn) {
      if (!windowListeners.has(type)) windowListeners.set(type, []);
      windowListeners.get(type).push(fn);
    },
    setTimeout(fn, ms) { timers.set(nextTimer, { fn, due: state.clock + ms }); return nextTimer++; },
    clearTimeout(n) { timers.delete(n); },
    matchMedia(query) {
      if (answers(query) === undefined) throw new Error("the stub does not know the query " + query);
      if (!media.has(query)) {
        asked.push(query);
        const list = new Node("media");
        list.matches = answers(query);
        media.set(query, list);
      }
      return media.get(query);
    },
    get localStorage() {
      // What a browser with storage switched off does: the property itself throws.
      if (!storage) throw new Error("storage is unavailable");
      return { getItem: (k) => storage.get(k) ?? null, setItem: (k, v) => { storage.set(k, v); } };
    },
    get sessionStorage() {
      if (!storage) throw new Error("storage is unavailable");
      return { removeItem: (k) => { session.delete(k); } };
    },
    getComputedStyle: () => ({ overflowX: "visible" }),
    location,
    history: {
      scrollRestoration: "auto",
      get state() { return entries[at].state; },
      pushState(s, _, url) {
        historyCalls.push("push " + url);
        entries.splice(at + 1);
        entries.push({ state: structuredClone(s), url });
        at++;
      },
      replaceState(s, _, url) {
        historyCalls.push("replace");
        entries[at] = { state: structuredClone(s), url: url || entries[at].url };
      },
    },
    IntersectionObserver,
    // Records what htmx was asked for. Its history is not among the things it can be.
    htmx: {
      processed: [], posted: [],
      process(el) { this.processed.push(el); },
      ajax(method, path, { values }) { this.posted.push(values.ids); return Promise.resolve(); },
    },
  };
  state.scrollY = scrollY;

  const sandbox = {
    document, window, fetch, URL, URLSearchParams, IntersectionObserver, console,
    navigator: {}, performance: { now: () => state.clock },
    CustomEvent: class { constructor(type, { detail }) { this.type = type; this.detail = detail; } },
  };
  vm.createContext(sandbox);
  vm.runInContext(source, sandbox);

  // --- what a reader does ---

  function event(target, extra = {}) {
    return { target, button: 0, defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, ...extra };
  }
  function bubble(type, e) {
    for (let el = e.target; el; el = el.parentElement) el.hear(type, e);
  }

  // click reports whether the page took it. A link the page leaves alone is followed.
  function click(el, extra = {}) {
    const e = event(el, extra);
    bubble("click", e);
    const link = el.closest("a[href]");
    if (link && !e.defaultPrevented) {
      const plain = !(e.button || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey || link.target);
      left.push(plain ? link.href : "elsewhere " + link.href);
    }
    const form = el.tagName === "BUTTON" && el.closest("form");
    if (form) {
      pressed.push(form.getAttribute("action"));
      sent.push(`${form.getAttribute("action")} ${form.querySelector("input").getAttribute("value")}`);
    }
    return e.defaultPrevented;
  }
  const pressed = [];  // where each form went
  const sent = [];     // and what it asked for

  // Long enough for anything that is going to happen without another answer or timer.
  async function settle() { for (let i = 0; i < 30; i++) await Promise.resolve(); }

  const w = {
    document, window, body, storage, requests, server, left, pressed, sent, focused, historyCalls, entries, asked,
    settle, frame,
    $: (selector) => document.querySelector(selector),
    row: (n) => document.querySelector(`.entry[data-article='${n}'], .result[data-article='${n}']`),
    link: (n) => document.querySelector(`.entry[data-article='${n}'] h2 a, .result[data-article='${n}'] h2 a`),
    get list() { return pane(); },
    get button() { return document.querySelector(".list-toggle"); },
    get url() { return entries[at].url; },
    get shown() { return document.querySelector(".reader")?.getAttribute("data-article") ?? null; },
    get selected() { return document.querySelector(".is-selected")?.getAttribute("data-article") ?? null; },
    get listShows() { return displayed(pane()); },
    get pushes() { return historyCalls.filter((c) => c.startsWith("push")); },
    get marked() { return window.htmx.posted.join(","); },
    displayed,
    async click(el, extra) { const taken = click(el, extra); await settle(); return taken; },
    async key(name, target = document.activeElement, extra = {}) {
      const e = event(target, { key: name, ...extra });
      bubble("keydown", e);
      await settle();
      return e.defaultPrevented;
    },
    async advance(ms) {
      state.clock += ms;
      [...timers].filter(([, t]) => t.due <= state.clock).forEach(([n, t]) => { timers.delete(n); t.fn(); });
      await settle();
    },
    scrollList(top) { pane().scrollTop = top; pane().hear("scroll", {}); frame(); },
    scrollPage(y) { window.scrollTo(0, y); frame(); },
    // resize tells the page in the order a browser does: resize, then the queries, and
    // only then what each observer sees.
    async resize(nextWidth, nextHeight = state.height) {
      state.width = nextWidth;
      state.height = nextHeight;
      hearWindow("resize");
      media.forEach((list, query) => {
        if (list.matches === answers(query)) return;
        list.matches = answers(query);
        list.hear("change", {});
      });
      frame();
      await settle();
      frame();
    },
    async travel(by) {
      at += by;
      hearWindow("popstate", { state: entries[at].state });
      await settle();
    },
    // touch reports whether the page kept the touch from the browser. more is any other
    // fingers that are down.
    touch(type, x, y, target, more = []) {
      const points = [[x, y], ...more].map(([clientX, clientY]) => ({ clientX, clientY }));
      const e = event(target, { cancelable: true, touches: points, changedTouches: points.slice(0, 1) });
      bubble(type, e);
      return e.defaultPrevented;
    },
    get panelOpen() { return state.panel === "open"; },
    setPanel,
    drawer(newState) { drawerOpen = newState === "open"; document.querySelector(".sidebar").hear("toggle", { newState }); },
    // swap does what htmx does with a response: asks beforeSwap, then puts it in.
    swap(html, target) {
      const detail = { shouldSwap: true, serverResponse: html };
      body.hear("htmx:beforeSwap", { detail });
      const content = parse(detail.serverResponse);
      const missing = [];
      content.querySelectorAll("[hx-swap-oob]").forEach((el) => {
        const old = document.getElementById(el.id);
        el.remove();
        if (old) old.replaceWith(el); else missing.push(el.id);
      });
      if (target) document.getElementById(target).replaceWith(content.children[0]);
      return missing;
    },
  };
  return w;
}

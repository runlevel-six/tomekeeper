// Tests for the touch gestures in static/tome.js.
//
// There is no build step, no framework and no package.json, and this does not add
// any: it is a stub DOM built by hand, the real tome.js run against it, and
// synthetic touch sequences dispatched at the listeners it registered. Run it with
// `task test:js`, which is `node` and nothing else.
//
// It exists because the two gestures have guards that cannot be checked by hand.
// Whether a left-to-right drag inside a wide code block scrolls the block or
// navigates away is not something anybody can reliably reproduce on a phone, and
// "I let go earlier than I meant to" is a real explanation for a failed manual
// test — one that already cost a round of investigation.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";
import vm from "node:vm";

import { rowSwipeChecks } from "./rowswipe.test.mjs";
import { splitChecks } from "./split.test.mjs";

const here = dirname(fileURLToPath(import.meta.url));
const source = readFileSync(join(here, "..", "static", "tome.js"), "utf8");

let failures = 0;
let checks = 0;

function check(what, got, want) {
  checks++;
  if (got !== want) {
    failures++;
    console.error(`FAIL ${what}\n       got  ${JSON.stringify(got)}\n       want ${JSON.stringify(want)}`);
  }
}

// --- the stub -------------------------------------------------------------
//
// Only what tome.js actually touches. Anything it reaches for that is missing
// throws, which is the point: a stub that quietly answers undefined would let the
// script take a path no browser takes.

function element(attrs = {}) {
  const el = {
    tagName: attrs.tagName || "DIV",
    className: attrs.className || "",
    parentElement: null,
    scrollWidth: attrs.scrollWidth ?? 100,
    clientWidth: attrs.clientWidth ?? 100,
    overflowX: attrs.overflowX || "visible",
    attributes: new Map(),
    style: {
      props: new Map(),
      setProperty(k, v) { this.props.set(k, v); },
      removeProperty(k) { this.props.delete(k); },
    },
    clicks: 0,
    classList: { contains: () => false, add() {}, remove() {} },
    listeners: new Map(),
    addEventListener(type, fn) { this.listeners.set(type, fn); },
    setAttribute(k, v) { this.attributes.set(k, v); },
    removeAttribute(k) { this.attributes.delete(k); },
    hasAttribute(k) { return this.attributes.has(k); },
    getAttribute(k) { return this.attributes.get(k) ?? null; },
    click() { this.clicks++; },
    querySelector: () => null,
    closest: () => null,
  };
  return el;
}

function makeWorld({
  page = "article", bodyScrollsSideways = false, scrollY = 1000,
  wide = false, storage = new Map(), counts = { total: 3, feeds: {}, categories: {} },
} = {}) {
  const listeners = new Map();
  const navigated = [];

  const backLink = element({ tagName: "A", className: "back" });
  backLink.click = () => navigated.push("up");

  const markLink = element({ tagName: "A", className: "mark-read" });
  markLink.href = "/mark-read?from=unread";

  const streamEnd = element({ className: "stream-end" });
  streamEnd.querySelector = (sel) => (sel === "a.mark-read" ? markLink : null);

  // Where a touch starts. A wide code block is the case that must not be stolen.
  const wideBlock = element({
    tagName: "PRE", scrollWidth: 800, clientWidth: 300, overflowX: "auto",
  });
  const proseNode = element({ tagName: "P" });
  const body = element({ tagName: "BODY" });
  wideBlock.parentElement = body;
  proseNode.parentElement = body;

  const article = element({ tagName: "ARTICLE", className: "reader" });

  const reloadLink = element({ tagName: "A", className: "tool reload" });
  reloadLink.click = () => navigated.push("reload");
  const glyph = element({ tagName: "SPAN" });
  const chrome = element({ tagName: "HEADER", className: "chrome" });

  // The unread badges, and a body that carries the count as an attribute.
  const navBadge = element({ tagName: "SPAN", className: "badge count" });
  const tabBadge = element({ tagName: "SPAN", className: "badge count" });

  // The sidebar: its own Unread badge, one category with one feed in it, and the
  // hooks the counts are written to.
  const sideBadge = element({ tagName: "SPAN", className: "badge count" });
  const feedCount = element({ tagName: "SPAN", className: "sidebar-count" });
  feedCount.setAttribute("data-count-feed", "7");
  const categoryCount = element({ tagName: "SPAN", className: "sidebar-count" });
  categoryCount.setAttribute("data-count-category", "4");
  const summary = element({ tagName: "SUMMARY" });
  const details = element({ tagName: "DETAILS" });
  details.open = false;
  details.setAttribute("data-category", "4");
  details.querySelector = (sel) => (sel === "summary" ? summary : null);
  const sidebar = element({ tagName: "NAV", className: "sidebar" });
  sidebar.querySelectorAll = (sel) => {
    if (sel === "[data-count-feed]") return [feedCount];
    if (sel === "[data-count-category]") return [categoryCount];
    if (sel === "details[data-category]") return [details];
    throw new Error("unexpected selector " + sel);
  };
  sidebar.hidePopover = () => toggleDrawer("closed");
  const sideLink = element({ tagName: "A" });
  sideLink.closest = (sel) => (sel.includes(".sidebar") ? sidebar : null);
  // The shortcuts panel. A browser opens it when asked, and says so before and after.
  const panel = element({ className: "shortcuts" });
  const togglePanel = (newState) => {
    panel.listeners.get("beforetoggle")({ newState });
    panel.listeners.get("toggle")({ newState });
  };
  panel.showPopover = () => { navigated.push("shortcuts"); togglePanel("open"); };
  const panelText = element({ tagName: "DD" });
  panelText.closest = (sel) => (sel.includes(".shortcuts") ? panel : null);
  const toggleDrawer = (newState) => sidebar.listeners.get("toggle")({ newState });

  // What the page asked the server for, and timers that run when a test says so.
  const requests = [];
  const timers = new Map();
  let nextTimer = 1;
  const widths = new Map();

  const badgeCalls = [];
  const document = {
    body,
    documentElement: { scrollHeight: 2000 },
    visibilityState: "visible",
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    querySelector(sel) {
      if (sel === ".reader-nav a[rel='up']") return page === "article" ? backLink : null;
      if (sel === "article.reader") return page === "article" ? article : null;
      if (sel === ".stream-end[data-pull-to-mark]") return page === "list" ? streamEnd : null;
      if (sel === ".chrome .reload") return reloadLink;
      if (sel === ".chrome") return chrome;
      if (sel === ".stream[data-mark-on-scroll]") return null;
      if (sel === ".sidebar") return sidebar;
      if (sel === ".shortcuts") return panel;
      return null;
    },
    querySelectorAll(sel) {
      if (sel.includes(".badge.count")) {
        return sel.split(",").map((part) => ({
          ".chrome .badge.count": navBadge,
          ".sidebar .badge.count": sideBadge,
          ".tabbar .badge.count": tabBadge,
        })[part.trim()]);
      }
      return [];
    },
    title: "(3) Unread — Tomekeeper",
    // For what a swiped row uncovers, which no page here has a row to put it in.
    createElement: (tag) => Object.assign(element({ tagName: tag.toUpperCase() }), { append() {}, remove() {} }),
  };
  const bodyListeners = new Map();
  body.addEventListener = (type, fn) => {
    if (!bodyListeners.has(type)) bodyListeners.set(type, []);
    bodyListeners.get(type).push(fn);
  };

  const window = {
    scrollY,
    innerHeight: 1000,
    addEventListener() {},
    setTimeout: (fn) => { timers.set(nextTimer, fn); return nextTimer++; },
    clearTimeout: (id) => timers.delete(id),
    matchMedia(query) {
      if (!widths.has(query)) {
        const width = element();
        width.matches = query === "(min-width: 87.5em)" && wide;
        widths.set(query, width);
      }
      return widths.get(query);
    },
    get localStorage() {
      // What a browser with storage switched off does: the property itself throws.
      if (!storage) throw new Error("storage is unavailable");
      return {
        getItem: (k) => storage.get(k) ?? null,
        setItem: (k, v) => { storage.set(k, v); },
      };
    },
    getComputedStyle: (el) => ({ overflowX: el.overflowX }),
    location: { href: "", assign(h) { this.href = h; } },
    IntersectionObserver: class { observe() {} disconnect() {} },
  };

  const sandbox = {
    document, window,
    navigator: {
      setAppBadge: (n) => { badgeCalls.push(n); return Promise.resolve(); },
      clearAppBadge: () => { badgeCalls.push(0); return Promise.resolve(); },
    },
    performance: { now: () => 0 },
    IntersectionObserver: window.IntersectionObserver,
    Map, Set, Array, Math, String, Number, JSON, URLSearchParams,
    setTimeout: window.setTimeout, clearTimeout: window.clearTimeout,
    fetch: (url, options) => {
      requests.push({ url, options });
      if (!counts) return Promise.resolve({ ok: false, status: 500 });
      return Promise.resolve({ ok: true, json: () => Promise.resolve(counts) });
    },
    console,
  };
  vm.createContext(sandbox);
  vm.runInContext(source, sandbox);

  // fireOn dispatches at the body, which is where the unread-count listener lives.
  function fireOn(type, detail) {
    (bodyListeners.get(type) || []).forEach((h) => h({ detail }));
  }

  function fire(type, points, { changed, target } = {}) {
    const handlers = listeners.get(type) || [];
    const event = {
      touches: points.map(([x, y]) => ({ clientX: x, clientY: y })),
      changedTouches: (changed || points).map(([x, y]) => ({ clientX: x, clientY: y })),
      target: target || (bodyScrollsSideways ? wideBlock : proseNode),
      preventDefault() {},
    };
    handlers.forEach((h) => h(event));
  }

  // key presses one key and reports whether the page took it from the browser.
  function key(name, target = proseNode, extra = {}) {
    let taken = false;
    const event = { key: name, target, ...extra, preventDefault() { taken = true; } };
    (listeners.get("keydown") || []).forEach((h) => h(event));
    return taken;
  }

  function becomeVisible() {
    (listeners.get("visibilitychange") || []).forEach((h) => h({}));
  }

  // settle lets answers arrive; runTimers lets a pause elapse, then settles.
  async function settle() { for (let i = 0; i < 10; i++) await Promise.resolve(); }
  async function runTimers() {
    const due = [...timers.values()];
    timers.clear();
    due.forEach((fn) => fn());
    await settle();
  }

  function resize(query) {
    widths.forEach((width, q) => { width.matches = q === query; });
    widths.get(query).listeners.get("change")({});
  }

  return {
    key, becomeVisible, settle, runTimers, resize, toggleDrawer, requests, storage,
    togglePanel, panelText, element, sideBadge, sideLink, feedCount, categoryCount, details, summary,
    setCounts(next) { counts = next; },
    fire, fireOn, navigated, article, streamEnd, chrome, navBadge, tabBadge,
    get title() { return document.title; },
    get bodyUnread() { return body.getAttribute("data-unread"); },
    badged: badgeCalls,
    get href() { return window.location.href; },
    set scrollY(v) { window.scrollY = v; },
  };
}

// --- swipe left-to-right to go back --------------------------------------

{
  const w = makeWorld();
  w.fire("touchstart", [[20, 400]]);
  w.fire("touchmove", [[140, 405]]);
  w.fire("touchend", [[140, 405]]);
  check("a clear left-to-right swipe goes back", w.navigated.join(","), "up");
}

{
  const w = makeWorld();
  w.fire("touchstart", [[20, 400]]);
  w.fire("touchmove", [[60, 402]]);
  w.fire("touchend", [[60, 402]]);
  check("a short swipe does not go back", w.navigated.length, 0);
}

{
  const w = makeWorld();
  w.fire("touchstart", [[200, 400]]);
  w.fire("touchmove", [[80, 402]]);
  w.fire("touchend", [[80, 402]]);
  check("a right-to-left swipe does nothing", w.navigated.length, 0);
}

{
  // Reading is mostly vertical scrolling, and a diagonal must not finish as a
  // navigation just because it ended up far enough across.
  const w = makeWorld();
  w.fire("touchstart", [[20, 400]]);
  w.fire("touchmove", [[60, 600]]);
  w.fire("touchmove", [[140, 700]]);
  w.fire("touchend", [[140, 700]]);
  check("a drag that turns into a scroll does not go back", w.navigated.length, 0);
}

{
  // The guard nobody can test on a phone: archived bodies carry wide code blocks
  // and tables, and the first sideways drag inside one belongs to the block.
  const w = makeWorld({ bodyScrollsSideways: true });
  w.fire("touchstart", [[20, 400]]);
  w.fire("touchmove", [[140, 405]]);
  w.fire("touchend", [[140, 405]]);
  check("a swipe starting in a wide code block is left alone", w.navigated.length, 0);
}

{
  // A drag that begins vertical and ends horizontal. The end-of-gesture check
  // cannot catch this one — by the time the finger lifts it has traveled further
  // across than down — so this is what makes the mid-drag bail load-bearing. Found
  // by neutering that bail and watching every case still pass.
  const w = makeWorld();
  w.fire("touchstart", [[20, 400]]);
  w.fire("touchmove", [[40, 700]]);
  w.fire("touchmove", [[460, 760]]);
  w.fire("touchend", [[460, 760]]);
  check("a scroll that turns into a swipe does not go back", w.navigated.length, 0);
}

{
  // Two fingers down, then one lifted and dragged. The mid-drag guard sees a
  // single touch by then, so only refusing to start on two fingers stops this.
  const w = makeWorld();
  w.fire("touchstart", [[20, 400], [40, 500]]);
  w.fire("touchmove", [[140, 405]]);
  w.fire("touchend", [[140, 405]]);
  check("a pinch that becomes a drag does not go back", w.navigated.length, 0);
}

{
  const w = makeWorld();
  w.fire("touchstart", [[20, 400], [40, 500]]);
  w.fire("touchmove", [[140, 405], [160, 505]]);
  w.fire("touchend", [[140, 405]]);
  check("two fingers is not a swipe", w.navigated.length, 0);
}

{
  const w = makeWorld({ page: "list" });
  w.fire("touchstart", [[20, 400]]);
  w.fire("touchmove", [[140, 405]]);
  w.fire("touchend", [[140, 405]]);
  check("there is nothing to go back from on a list", w.navigated.length, 0);
}

{
  // The article follows the finger, and stops following it when the swipe is
  // abandoned. This is the feedback, so it is worth asserting it clears.
  const w = makeWorld();
  w.fire("touchstart", [[20, 400]]);
  w.fire("touchmove", [[65, 402]]);
  check("mid-swipe, the article is offset", w.article.style.props.get("--swipe"), "0.5");
  check("mid-swipe, the article is marked", w.article.hasAttribute("data-swiping"), true);
  w.fire("touchend", [[65, 402]]);
  check("after release, the offset is gone", w.article.style.props.has("--swipe"), false);
  check("after release, the mark is gone", w.article.hasAttribute("data-swiping"), false);
}

// --- pull past the bottom to mark a list read ----------------------------

{
  const w = makeWorld({ page: "list" });
  w.fire("touchstart", [[200, 800]]);
  w.fire("touchmove", [[200, 700]]);
  check("past the threshold, the control is armed", w.streamEnd.hasAttribute("data-pull-armed"), true);
  w.fire("touchend", [[200, 700]]);
  check("releasing an armed pull follows the mark link", w.href, "/mark-read?from=unread");
}

{
  // The behavior the maintainer could not confirm by hand: pulling up past the
  // threshold and then back down again abandons it.
  const w = makeWorld({ page: "list" });
  w.fire("touchstart", [[200, 800]]);
  w.fire("touchmove", [[200, 700]]);
  check("armed on the way up", w.streamEnd.hasAttribute("data-pull-armed"), true);
  w.fire("touchmove", [[200, 780]]);
  check("disarmed on the way back down", w.streamEnd.hasAttribute("data-pull-armed"), false);
  w.fire("touchend", [[200, 780]]);
  check("releasing a disarmed pull does nothing", w.href, "");
}

{
  const w = makeWorld({ page: "list" });
  w.fire("touchstart", [[200, 800]]);
  w.fire("touchmove", [[200, 770]]);
  w.fire("touchend", [[200, 770]]);
  check("a short pull does nothing", w.href, "");
}


// --- pull down from the top to reload ---------------------------------------

{
  const w = makeWorld({ scrollY: 0 });
  w.fire("touchstart", [[200, 100]]);
  w.fire("touchmove", [[202, 200]]);
  check("armed past the threshold", w.chrome.hasAttribute("data-pull-armed"), true);
  w.fire("touchend", [[202, 200]]);
  check("a pull from the top reloads", w.navigated.join(","), "reload");
}

{
  const w = makeWorld({ scrollY: 0 });
  w.fire("touchstart", [[200, 100]]);
  w.fire("touchmove", [[202, 140]]);
  w.fire("touchend", [[202, 140]]);
  check("a short pull does not reload", w.navigated.length, 0);
}

{
  // Part-way down a page, pulling down is just scrolling.
  const w = makeWorld({ scrollY: 800 });
  w.fire("touchstart", [[200, 100]]);
  w.fire("touchmove", [[202, 300]]);
  w.fire("touchend", [[202, 300]]);
  check("a pull away from the top does nothing", w.navigated.length, 0);
}

{
  // Scrolling up is the ordinary thing this gesture must not steal.
  const w = makeWorld({ scrollY: 0 });
  w.fire("touchstart", [[200, 300]]);
  w.fire("touchmove", [[202, 100]]);
  w.fire("touchend", [[202, 100]]);
  check("an upward drag does not reload", w.navigated.length, 0);
}

{
  // The two gestures start from the same touch at the top of an article, and only
  // one of them may fire. A mostly-sideways drag belongs to the swipe.
  const w = makeWorld({ scrollY: 0 });
  w.fire("touchstart", [[20, 300]]);
  w.fire("touchmove", [[160, 320]]);
  w.fire("touchend", [[160, 320]]);
  check("a sideways drag goes back rather than reloading", w.navigated.join(","), "up");
}

{
  // And a mostly-downward drag belongs to the refresh, not the swipe.
  const w = makeWorld({ scrollY: 0 });
  w.fire("touchstart", [[20, 100]]);
  w.fire("touchmove", [[60, 300]]);
  w.fire("touchend", [[60, 300]]);
  check("a downward drag reloads rather than going back", w.navigated.join(","), "reload");
}

{
  // Scrolling up to the top and continuing past it. The drag begins a few pixels
  // down, so this gesture never starts — without the check at touchstart it would
  // arm the moment the browser reached zero, refreshing under someone who was only
  // scrolling up. The mid-drag check cannot catch this: by then it *is* at the top.
  const w = makeWorld({ scrollY: 5 });
  w.fire("touchstart", [[200, 100]]);
  w.scrollY = 0;
  w.fire("touchmove", [[202, 250]]);
  w.fire("touchend", [[202, 250]]);
  check("a drag that arrives at the top does not reload", w.navigated.length, 0);
}

{
  // An upward drag must not move the header either. The release check already stops
  // it reloading, so without this the only symptom would be the header sliding the
  // wrong way — visible, and nothing else would catch it.
  const w = makeWorld({ scrollY: 0 });
  w.fire("touchstart", [[200, 300]]);
  w.fire("touchmove", [[202, 100]]);
  check("an upward drag does not offset the header", w.chrome.hasAttribute("data-pulling"), false);
}

{
  // A long diagonal: far enough down to arm the refresh *and* far enough across to
  // arm the swipe. Exactly one may fire, and which one is decided by dominance —
  // without that, both do, and the page navigates twice.
  const w = makeWorld({ scrollY: 0 });
  w.fire("touchstart", [[20, 100]]);
  w.fire("touchmove", [[300, 200]]);
  w.fire("touchend", [[300, 200]]);
  check("a long diagonal fires one gesture, not both", w.navigated.join(","), "up");
}

{
  const w = makeWorld({ scrollY: 0 });
  w.fire("touchstart", [[200, 100], [210, 110]]);
  w.fire("touchmove", [[202, 200]]);
  w.fire("touchend", [[202, 200]]);
  check("two fingers is not a pull", w.navigated.length, 0);
}

{
  const w = makeWorld({ scrollY: 0 });
  w.fire("touchstart", [[200, 100]]);
  w.fire("touchmove", [[202, 200]]);
  w.fire("touchmove", [[202, 120]]);
  check("disarmed on the way back up", w.chrome.hasAttribute("data-pull-armed"), false);
  w.fire("touchend", [[202, 120]]);
  check("releasing a disarmed pull does nothing", w.navigated.length, 0);
}

// --- the unread count, applied everywhere it is shown ----------------------
//
// Four displays: the document title, the nav badge, the tab bar badge and the app
// icon. All four used to be rendered at page load and then left to drift while
// somebody read, and fixing only the app icon would have left two numbers on one
// screen disagreeing — which reads as a broken count rather than a stale page.

{
  const w = makeWorld({ page: "list" });
  w.fireOn("tome:unread", { count: 1 });
  check("the body attribute is updated", w.bodyUnread, "1");
  check("the nav badge shows the new count", w.navBadge.textContent, "1");
  check("the tab bar badge shows it too", w.tabBadge.textContent, "1");
  check("the title prefix is rewritten", w.title, "(1) Unread — Tomekeeper");
  check("the app icon is set", w.badged[w.badged.length - 1], 1);
}

{
  // Zero hides the badges rather than showing "0", which is what the markup does at
  // page load — and clears the icon, because a badge stuck at a number after
  // everything is read is a lie the reader cannot dismiss.
  const w = makeWorld({ page: "list" });
  w.fireOn("tome:unread", { count: 0 });
  check("the badges are hidden at zero", w.navBadge.hidden, true);
  check("the title loses its prefix", w.title, "Unread — Tomekeeper");
  check("the app icon is cleared", w.badged[w.badged.length - 1], 0);
}

{
  // The prefix must not accumulate. Rewritten rather than prepended, or reading
  // through a list would leave "(3) (4) (5) Unread".
  const w = makeWorld({ page: "list" });
  w.fireOn("tome:unread", { count: 4 });
  w.fireOn("tome:unread", { count: 2 });
  check("the title carries one prefix, not two", w.title, "(2) Unread — Tomekeeper");
}

{
  // Nonsense from a response must not blank the count.
  const w = makeWorld({ page: "list" });
  w.fireOn("tome:unread", { count: -1 });
  check("a negative count is ignored", w.title, "(3) Unread — Tomekeeper");
  w.fireOn("tome:unread", {});
  check("a missing count is ignored", w.title, "(3) Unread — Tomekeeper");
}

// --- the sidebar -----------------------------------------------------------

const someCounts = { total: 9, feeds: { 7: 5 }, categories: { 4: 6 } };

{
  // The counts cost an aggregate over the archive, so a page that shows no sidebar
  // must not ask: not on arrival, not after marking, not on coming back.
  const w = makeWorld({ page: "list" });
  await w.runTimers();
  w.fireOn("tome:unread", { count: 2 });
  w.becomeVisible();
  await w.runTimers();
  check("no counts are requested while the sidebar is not showing", w.requests.length, 0);
}

{
  const w = makeWorld({ page: "list", wide: true, counts: someCounts });
  await w.settle();
  check("a permanent sidebar asks once on arrival", w.requests.length, 1);
  check("it asks the counts endpoint", w.requests[0].url, "/unread-counts");
  check("a feed's count is shown", w.feedCount.textContent, "5");
  check("a feed's count is visible", w.feedCount.hidden, false);
  check("a category's count is shown", w.categoryCount.textContent, "6");
  check("the total comes with them", w.sideBadge.textContent, "9");
}

{
  const w = makeWorld({ page: "list", counts: someCounts });
  w.toggleDrawer("open");
  await w.settle();
  check("opening the drawer asks", w.requests.length, 1);
  check("and fills it in", w.feedCount.textContent, "5");
  w.toggleDrawer("closed");
  w.fireOn("tome:unread", { count: 2 });
  await w.runTimers();
  check("a closed drawer does not ask again", w.requests.length, 1);
}

{
  const w = makeWorld({ page: "list", wide: true, counts: someCounts });
  await w.settle();
  w.fireOn("tome:unread", { count: 8 });
  w.fireOn("tome:unread", { count: 7 });
  w.becomeVisible();
  check("a refresh waits for the burst to finish", w.requests.length, 1);
  await w.runTimers();
  check("a burst is one request", w.requests.length, 2);
}

{
  // The reader's total goes to every Unread badge, and to nothing else.
  const w = makeWorld({ page: "list", wide: true, counts: someCounts });
  await w.settle();
  w.fireOn("tome:unread", { count: 2 });
  check("the sidebar's Unread total is updated", w.sideBadge.textContent, "2");
  check("a feed's count is not the total's to change", w.feedCount.textContent, "5");
  check("nor is a category's", w.categoryCount.textContent, "6");
}

{
  const w = makeWorld({ page: "list", wide: true, counts: null });
  await w.settle();
  check("a failed request leaves the counts hidden", w.feedCount.hidden, true);
  check("and leaves the total alone", w.title, "(3) Unread — Tomekeeper");
  // A later failure takes away numbers that may no longer be true.
  w.setCounts(someCounts);
  w.becomeVisible();
  await w.runTimers();
  check("a later answer is shown", w.feedCount.hidden, false);
  w.setCounts(null);
  w.becomeVisible();
  await w.runTimers();
  check("a failure after that hides them again", w.feedCount.hidden, true);
}

{
  // The three gestures, each performed exactly as the cases above perform it, but
  // starting in the sidebar.
  const swipe = makeWorld();
  const from = { target: swipe.sideLink };
  swipe.fire("touchstart", [[20, 400]], from);
  swipe.fire("touchmove", [[140, 405]], from);
  swipe.fire("touchend", [[140, 405]], from);
  check("a swipe in the sidebar does not go back", swipe.navigated.length, 0);

  const reload = makeWorld({ scrollY: 0 });
  const top = { target: reload.sideLink };
  reload.fire("touchstart", [[200, 100]], top);
  reload.fire("touchmove", [[202, 200]], top);
  check("a pull in the sidebar does not move the header", reload.chrome.hasAttribute("data-pulling"), false);
  reload.fire("touchend", [[202, 200]], top);
  check("a pull in the sidebar does not reload", reload.navigated.length, 0);

  const mark = makeWorld({ page: "list" });
  const end = { target: mark.sideLink };
  mark.fire("touchstart", [[200, 800]], end);
  mark.fire("touchmove", [[200, 700]], end);
  check("a pull in the sidebar does not arm the mark control", mark.streamEnd.hasAttribute("data-pull-armed"), false);
  mark.fire("touchend", [[200, 700]], end);
  check("a pull in the sidebar marks nothing", mark.href, "");

  // The drawer lies over the page, so while it is open a drag beside it is meant
  // for the drawer too.
  const beside = makeWorld();
  beside.toggleDrawer("open");
  beside.fire("touchstart", [[320, 400]]);
  beside.fire("touchmove", [[440, 405]]);
  beside.fire("touchend", [[440, 405]]);
  check("a swipe beside the open drawer does not go back", beside.navigated.length, 0);
}

{
  const w = makeWorld();
  w.toggleDrawer("open");
  check("Escape with the drawer open is left to the browser", w.key("Escape"), false);
  check("and does not go back to the list", w.navigated.length, 0);
  w.toggleDrawer("closed");
  w.key("Escape");
  check("Escape with it closed goes back as before", w.navigated.join(","), "up");
}

{
  // Enter opens the selected entry, and used to take the key from whatever had
  // focus. A link in the sidebar needs it.
  const w = makeWorld({ page: "list" });
  check("Enter on a sidebar control is left to the browser", w.key("Enter", w.sideLink), false);
  check("Enter elsewhere is still the page's", w.key("Enter"), true);
}

{
  // Left open, it would be invisible and still swallowing Escape and the gestures.
  const w = makeWorld({ counts: someCounts });
  w.toggleDrawer("open");
  w.resize("(max-width: 34rem)");
  w.key("Escape");
  check("narrowing to a phone closes the drawer", w.navigated.join(","), "up");
  await w.settle();
  w.fireOn("tome:unread", { count: 2 });
  await w.runTimers();
  check("and stops the counts", w.requests.length, 1);
}

{
  // Remembered by id, across pages, and only when somebody chose it.
  const storage = new Map();
  const first = makeWorld({ page: "list", storage });
  check("a folder starts closed", first.details.open, false);
  first.summary.listeners.get("click")({});
  check("only the id is stored", [...storage.values()].join("|"), '["4"]');

  const second = makeWorld({ page: "list", storage });
  check("an opened folder stays open on the next page", second.details.open, true);
  second.summary.listeners.get("click")({});
  const third = makeWorld({ page: "list", storage });
  check("and a closed one stays closed", third.details.open, false);
}

{
  // With storage switched off, or holding nonsense, the page works the same.
  const w = makeWorld({ page: "list", storage: null, wide: true, counts: someCounts });
  w.summary.listeners.get("click")({});
  await w.settle();
  check("no storage costs only the remembering", w.feedCount.textContent, "5");
  const odd = makeWorld({ page: "list", storage: new Map([["tome:open-categories", "{nonsense"]]) });
  check("unreadable storage is ignored", odd.details.open, false);
}

// --- the keyboard shortcuts ------------------------------------------------

{
  const w = makeWorld();
  check("? is the page's", w.key("?"), true);
  check("and opens the shortcuts", w.navigated.join(","), "shortcuts");
  const shifted = makeWorld();
  shifted.key("?", undefined, { shiftKey: true });
  check("with Shift held too, which is how most layouts type it", shifted.navigated.join(","), "shortcuts");
  // The same key without Shift is another character, and another shortcut.
  const slash = makeWorld();
  slash.key("/");
  check("/ is still search", slash.navigated.length + " " + slash.href, "0 /search");
  const control = makeWorld();
  check("with Control held it is the browser's", control.key("?", undefined, { ctrlKey: true }), false);
}

for (const tagName of ["INPUT", "TEXTAREA", "SELECT", "editable"]) {
  const w = makeWorld();
  const field = w.element({ tagName });
  field.isContentEditable = tagName === "editable";
  check(`? in ${tagName} is typed`, w.key("?", field, { shiftKey: true }), false);
  check(`and in ${tagName} opens nothing`, w.navigated.length, 0);
}

{
  const w = makeWorld();
  w.key("?");
  w.navigated.length = 0;
  const taken = ["j", "k", "o", "n", "p", "u", "l", "r", "s", "m", "/", "?", "g", "a", "Enter",
    "ArrowDown", "ArrowUp", "Escape"].filter((name) => w.key(name));
  check("with the shortcuts open every key is the browser's", taken.join(), "");
  check("and none goes anywhere", w.navigated.length + w.href, "0");
  w.togglePanel("closed");
  w.key("Escape");
  check("Escape goes back again once they are closed", w.navigated.join(","), "up");
}

{
  // Half of a two-key shortcut, and then the panel by its button.
  const w = makeWorld();
  w.key("g");
  w.togglePanel("open");
  w.key("x");
  w.togglePanel("closed");
  w.key("a");
  check("a g from before the shortcuts opened is forgotten", w.href, "");
}

{
  const w = makeWorld();
  const button = w.element({ tagName: "BUTTON" });
  button.closest = (sel) => (sel.includes(".shortcuts-open") ? button : null);
  check("Enter on a button that opens them is left to the browser", w.key("Enter", button), false);
}

{
  // Each gesture as the cases above perform it, starting in the panel; and again
  // anywhere while it is open. The first is asked with the panel shut, because a drag
  // can outlast it.
  for (const [what, open] of [["starting in the panel", false], ["beside the open panel", true]]) {
    const world = (options) => {
      const w = makeWorld(options);
      if (open) w.togglePanel("open");
      w.from = open ? {} : { target: w.panelText };
      return w;
    };
    const drag = (w, from, to) => {
      w.fire("touchstart", [from], w.from);
      w.fire("touchmove", [to], w.from);
      w.moved = w.chrome.hasAttribute("data-pulling") || w.article.hasAttribute("data-swiping") ||
        w.streamEnd.hasAttribute("data-pulling");
      w.fire("touchend", [to], w.from);
      return `${w.moved} ${w.navigated.length} ${w.href}`;
    };
    check(`a swipe ${what} does nothing`, drag(world(), [20, 400], [140, 405]), "false 0 ");
    check(`a pull down ${what} does nothing`, drag(world({ scrollY: 0 }), [200, 100], [202, 200]), "false 0 ");
    check(`a pull up ${what} does nothing`, drag(world({ page: "list" }), [200, 800], [200, 700]), "false 0 ");
  }
}

// --- the list and the article side by side ---------------------------------

await splitChecks(check);

// --- swiping a row ---------------------------------------------------------

await rowSwipeChecks(check);

// This block must stay last in the file. Cases appended after it run *after* the
// report, so the count is short and a failure among them exits zero — which is how
// eight new checks once ran and reported nothing.
if (failures > 0) {
  console.error(`\n${failures} of ${checks} checks failed.`);
  process.exit(1);
}
console.log(`ok   ${checks} checks passed`);

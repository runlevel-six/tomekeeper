// Tests for the list and the open article side by side in static/tome.js.
//
// Run by gestures.test.mjs, so that `task test:js` and CI are still one command. The
// page they run in is page.mjs.
import { open, response, rowHeight } from "./page.mjs";

const wide = 1200;
const narrow = 900;
const dwell = 1000; // longer than a row has to be looked at
const quiet = 5000; // longer than any pause the script waits for

const ids = (n) => Array.from({ length: n }, (_, i) => i + 1);

// What each set of one article's controls says: the row's, the article's and the bar's.
const states = (w, id) => ["", "reader-", "bar-"].map((place) =>
  w.document.getElementById(`${place}actions-${id}`)?.getAttribute("data-read")).join(" ");

export async function splitChecks(check) {
  // --- opening an article --------------------------------------------------

  {
    const w = open();
    check("a plain click is the page's", await w.click(w.link(3)), true);
    check("it asks for the article alone", w.requests[0].url, "/articles/3?from=unread&pane=1");
    check("as htmx would", w.requests[0].options.headers["HX-Request"], "true");
    check("the article is beside the list", w.shown + " " + w.listShows, "3 true");
    check("the article's own URL is pushed, from and all", w.pushes.join(), "push /articles/3?from=unread");
    check("the title is the article's, with the fresh total", w.document.title, "(17) Article 3 — Tomekeeper");
    check("reload means the article", w.$(".chrome .reload").href, "/articles/3?from=unread");
    check("its row is dimmed", w.row(3).classList.contains("is-read"), true);
    check("and selected", w.selected, "3");
    check("its row's controls say it is read", w.document.getElementById("actions-3").getAttribute("data-read"), "true");
    check("the row's controls are not left in the article", w.document.querySelectorAll(".article-slot [hx-swap-oob]").length, 0);
    check("htmx is given what was inserted", w.window.htmx.processed.includes(w.$(".article-slot")), true);
    const last = w.focused.at(-1);
    check("focus goes to the headline", last.el.tagName + " " + last.options.preventScroll, "H1 true");
    check("the document was never left", w.left.length, 0);

    const all = w.document.descendants().map((el) => el.id).filter(Boolean);
    check("no two elements share an id", all.length, new Set(all).size);
  }

  for (const [what, extra] of Object.entries({
    "a control click": { ctrlKey: true }, "a command click": { metaKey: true },
    "a shift click": { shiftKey: true }, "an alt click": { altKey: true }, "a middle click": { button: 1 },
  })) {
    const w = open();
    check(`${what} is the browser's`, await w.click(w.link(3), extra), false);
    check(`${what} asks for nothing`, w.requests.length + w.pushes.length, 0);
  }

  {
    const w = open();
    w.link(3).setAttribute("target", "_blank");
    check("a link to a new tab is the browser's", await w.click(w.link(3)), false);
  }

  for (const [what, options] of Object.entries({
    "below 66em": { width: narrow }, "without scripting in the media query": { scripting: false },
  })) {
    const w = open(options);
    check(`${what} a click is the browser's`, await w.click(w.link(3)), false);
    check(`${what} the link is followed`, w.left.join(), "/articles/3?from=unread");
    check(`${what} nothing is requested`, w.requests.length, 0);
    check(`${what} there is no button for the list`, w.button.hidden, true);
  }

  {
    const w = open({ page: "form" });
    check("a search with nothing found yet has no two halves", w.list, null);
    check("and j has nothing to move among", (await w.key("j"), w.selected), null);
    check("the script asks the stylesheet's query",
      open().asked.includes("(min-width: 66em) and (scripting: enabled)"), true);
  }

  {
    const w = open({ hold: true });
    await w.click(w.link(2));
    await w.click(w.link(5));
    w.requests[1].answer();
    await w.settle();
    w.requests[0].answer();
    await w.settle();
    check("of two articles only the last is shown", w.shown, "5");
    check("and only the last is pushed", w.pushes.join(), "push /articles/5?from=unread");
    check("the other was read all the same", w.row(2).classList.contains("is-read"), true);

    await w.click(w.link(6));
    await w.click(w.link(7));
    w.requests[2].answer({ status: 500 });
    await w.settle();
    check("a failure of one nobody is waiting for changes nothing", w.left.length, 0);
    w.requests[3].answer();
    await w.settle();
    check("in order, too, only the last is shown", w.shown, "7");
  }

  for (const [what, reply] of Object.entries({
    "an error": { status: 500 }, "not found": { status: 404 }, "a redirect": { redirected: true },
    "a page without the mark": { headers: {}, html: "<form><input></form>" },
    "the other half": { headers: { "Tome-Pane": "list" } }, "no network": { fails: true },
  })) {
    const w = open({ hold: true });
    await w.click(w.link(3));
    w.requests[0].answer(reply);
    await w.settle();
    check(`${what} is not inserted`, w.shown, null);
    check(`${what} goes to the article's own page`, w.left.join(), "/articles/3?from=unread");
    check(`${what} pushes nothing`, w.pushes.length, 0);
  }

  // --- back and forward ----------------------------------------------------

  {
    const w = open({ ids: ids(30) });
    w.scrollList(700);
    await w.click(w.link(9));
    check("a new article starts at its top", w.window.scrollY, 0);
    w.scrollPage(640);
    await w.click(w.link(10));
    check("so does the next", w.window.scrollY, 0);
    w.scrollPage(80);
    const pushed = w.pushes.length;

    await w.travel(-1);
    check("Back shows the article before", w.shown + " " + w.url, "9 /articles/9?from=unread");
    check("where it was left", w.window.scrollY, 640);
    check("and selects its row", w.selected, "9");
    await w.travel(-1);
    check("Back again shows the list with nothing open", w.shown, null);
    check("and says to choose one", w.$(".pane-empty").hidden, false);
    check("with the list where it was", w.list.scrollTop, 700);
    check("and the list's title", w.document.title.endsWith("Unread — Tomekeeper"), true);
    check("reload means the list", w.$(".chrome .reload").href, "/");
    await w.travel(2);
    check("Forward shows the last article", w.shown, "10");
    check("where that was left", w.window.scrollY, 80);
    check("none of it pushed anything", w.pushes.length, pushed);
    check("or left the document", w.left.length, 0);
  }

  {
    // Quickly, so that the first answer is still on its way.
    const w = open({ hold: true });
    await w.click(w.link(2));
    w.requests[0].answer();
    await w.settle();
    await w.click(w.link(4));
    await w.travel(-1);
    w.requests[1].answer();
    await w.settle();
    check("an article overtaken by Back is not shown", w.shown + " " + w.url, "null /");
  }

  {
    const w = open({ page: "article", id: 4 });
    await w.settle();
    await w.click(w.link(6));
    await w.travel(-1);
    check("Back returns to the article the document was served with", w.shown, "4");
  }

  // --- the list beside an article's own page -------------------------------

  {
    const w = open({ page: "article", id: 4 });
    await w.settle();
    check("the article's page asks for its list", w.requests.map((r) => r.url).join(), "/list?from=unread");
    check("and shows it", w.listShows + " " + w.selected, "true 4");
    check("htmx is given it", w.window.htmx.processed.includes(w.list), true);
    await w.resize(narrow);
    await w.resize(wide);
    check("it is asked for once", w.requests.length, 1);
  }

  {
    const w = open({ page: "article", id: 4, width: narrow });
    await w.advance(quiet);
    await w.key("l");
    check("the list is never asked for below 66em", w.requests.length, 0);
    await w.resize(wide);
    check("only once there is room for it", w.requests.length, 1);
  }

  {
    const w = open({ page: "article", id: 4, hold: true });
    await w.resize(narrow);
    await w.resize(wide);
    check("nor asked for again while it is on its way", w.requests.length, 1);
  }

  {
    const w = open({ page: "article", id: 99 });
    await w.settle();
    check("an article outside the loaded rows selects nothing", w.selected, null);
  }

  {
    const w = open({ page: "article", id: 4, hold: true });
    w.requests[0].answer({ status: 500 });
    await w.settle();
    check("without its list the article has the width", w.listShows, false);
    check("and stays open", w.shown + " " + w.left.length, "4 0");
    check("with a way to ask again", w.button.textContent, "Show list");
    await w.click(w.button);
    w.requests[1].answer();
    await w.settle();
    check("which asks again", w.listShows + " " + w.selected, "true 4");
  }

  {
    const history = [{ url: "/articles/20?from=unread", state: { tome: { key: "1", y: 0, list: 1700 } } }];
    const w = open({ page: "article", id: 20, ids: ids(30), history });
    await w.settle();
    check("coming back to an article's page finds the list where it was", w.list.scrollTop, 1700);
  }

  // --- hiding the list -----------------------------------------------------

  {
    const storage = new Map();
    const w = open({ storage });
    check("with nothing open there is no button", w.button.hidden, true);
    await w.key("l");
    check("and l hides nothing", w.listShows, true);

    await w.click(w.link(3));
    check("beside an article there is", w.button.hidden + " " + w.button.getAttribute("aria-expanded"), "false true");
    await w.click(w.button);
    check("the button hides the list", w.listShows + " " + w.button.getAttribute("aria-expanded"), "false false");
    check("and says what it would do now", w.button.textContent, "Show list");
    check("only that is stored", JSON.stringify([...storage]), '[["tome:list-hidden","1"]]');

    const next = open({ page: "article", id: 4, storage });
    await next.advance(quiet);
    check("hidden survives a reload", next.listShows, false);
    check("and the list is not asked for", next.requests.length, 0);
    await next.key("l");
    check("l shows it, and fetches it", next.listShows + " " + next.requests.length, "true 1");
    check("remembered too", storage.get("tome:list-hidden"), "0");

    storage.set("tome:list-hidden", "1");
    check("a list with nothing open always shows", open({ storage }).listShows, true);
  }

  {
    const w = open({ storage: null });
    await w.click(w.link(3));
    await w.key("l");
    check("without storage the list still hides", w.listShows, false);
    await w.key("l");
    check("and shows", w.listShows, true);
    await w.key("Escape");
    check("and the article closes", w.shown, null);
  }

  // --- keys ----------------------------------------------------------------

  {
    const w = open({ ids: ids(30) });
    await w.key("j");
    await w.key("j");
    check("j moves down the list", w.selected, "2");
    await w.key("k");
    check("k moves up", w.selected, "1");
    check("the arrows are the list's with nothing open", await w.key("ArrowDown", w.body), true);
    check("and move it", w.selected, "2");
    await w.key("o");
    check("o opens the selected article", w.shown, "2");
    await w.key("j");
    check("j moves the selection beside an article", w.selected + " " + w.shown, "3 2");
    await w.key("Enter");
    check("Enter opens it", w.shown, "3");

    check("the arrows are the article's from inside it", await w.key("ArrowDown"), false);
    check("and leave the selection", w.selected, "3");
    check("in the list they are the list's", await w.key("ArrowDown", w.link(3)), true);
    check("and move the selection", w.selected, "4");
    check("up too", await w.key("ArrowUp", w.link(3)), true);
    check("back again", w.selected, "3");

    await w.key("n");
    check("n opens the next article here", w.shown + " " + w.selected + " " + w.url, "4 4 /articles/4?from=unread");
    check("the list stays where the row is in view", w.list.scrollTop, 0);
    await w.key("n");
    await w.key("n");
    check("and scrolls no further than it must", w.list.scrollTop, 6 * rowHeight - 500);
    await w.key("p");
    check("p opens the previous one", w.shown + " " + w.selected, "5 5");
    check("none of them left the document", w.left.length, 0);

    await w.key("s");
    check("s stars the selected row", w.pressed.at(-1), "/articles/5/star");
    await w.key("j");
    await w.key("m");
    check("m acts on the selected row", w.pressed.at(-1), "/articles/6/read");
    await w.key("l");
    await w.key("m");
    check("and on the article when no row can be selected", w.pressed.at(-1), "/articles/5/read");

    w.scrollPage(300);
    check("u is the page's", await w.key("u"), true);
    check("it shows a hidden list first", w.listShows + " " + w.shown, "true 5");
    await w.key("l");
    await w.key("Escape");
    check("so does Escape", w.listShows + " " + w.shown, "true 5");
    const at = w.list.scrollTop;
    await w.key("Escape");
    check("then it closes the article", w.shown + " " + w.url, "null /");
    check("and keeps the list's place", w.list.scrollTop, at);
    await w.key("Enter", w.body);
    await w.key("u");
    check("u closes it as well", w.shown + " " + w.url, "null /");
  }

  {
    const w = open({ page: "article", id: 99 });
    await w.settle();
    await w.key("s");
    check("with no row selected s is the article's", w.pressed.at(-1), "/articles/99/star");
  }

  {
    const w = open();
    await w.click(w.link(3));
    w.drawer("open");
    check("Escape with the drawer open is the browser's", await w.key("Escape"), false);
    check("and closes nothing", w.shown, "3");
  }

  {
    const w = open();
    await w.click(w.link(3));
    const heading = w.document.activeElement;
    const before = [w.pushes.length, w.requests.length, w.pressed.length].join();
    check("? is the page's beside an article", await w.key("?", undefined, { shiftKey: true }), true);
    check("and opens the shortcuts", w.panelOpen, true);
    for (const name of ["j", "k", "o", "Enter", "n", "p", "u", "l", "s", "m", "r", "/", "ArrowDown", "Escape"]) {
      check(`with them open ${name} is the browser's`, await w.key(name), false);
    }
    check("the article stays open beside its list", w.shown + " " + w.listShows + " " + w.selected, "3 true 3");
    check("and nothing was asked for, pressed or left",
      [w.pushes.length, w.requests.length, w.pressed.length].join() + " " + w.left.length, before + " 0");
    w.setPanel("closed");
    check("focus is back in the article", w.document.activeElement, heading);

    await w.key("l");
    await w.key("?");
    await w.key("Escape");
    check("nor does Escape show a hidden list", w.listShows, false);
    w.setPanel("closed");
    await w.key("Escape");
    check("closed, Escape is the page's again", w.listShows + " " + w.shown, "true 3");
  }

  {
    // The browser gives focus back for the first popover only.
    const w = open();
    const button = w.$(".shortcuts-open");
    w.drawer("open");
    button.focus();
    w.setPanel("open");
    w.setPanel("closed");
    check("opened from the drawer, focus goes back to its button", w.document.activeElement, button);

    w.setPanel("open");
    w.document.activeElement = w.link(2);
    w.setPanel("closed");
    check("focus the reader has put elsewhere stays there", w.document.activeElement, w.link(2));
  }

  for (const [what, options] of Object.entries({
    "an article from nowhere": { page: "bare" },
    "an article below 66em": { page: "article", width: narrow },
    "an article with its list hidden": { page: "article", storage: new Map([["tome:list-hidden", "1"]]) },
  })) {
    const w = open(options);
    check(`${what}: Down scrolls`, await w.key("ArrowDown"), false);
    check(`${what}: Up scrolls`, await w.key("ArrowUp"), false);
  }

  // --- the state both sets of controls show --------------------------------

  {
    const w = open();
    await w.click(w.link(3));
    let missing = w.swap(response(3, "reader-", { read: false }), "reader-actions-3");
    check("marking unread from the article undims the row", w.row(3).classList.contains("is-read"), false);
    check("every set agrees", states(w, 3), "false false false");
    check("nothing was missing", missing.length, 0);
    w.swap(response(3, "", { read: true }), "actions-3");
    check("marking read from the row dims it", w.row(3).classList.contains("is-read"), true);
    check("and every set agrees again", states(w, 3), "true true true");
    w.swap(response(3, "bar-", { read: false, starred: true }), "bar-actions-3");
    check("a press in the bar reaches the others", states(w, 3), "false false false");
    check("whatever it changed", ["", "reader-", "bar-"].map((place) =>
      w.$(`#${place}actions-3 button`).getAttribute("aria-pressed")).join(" "), "true true true");
    // A scrolled batch, where nothing was pressed and every set is out of band.
    w.swap(response(3, "none", { read: true }).replace(/^.*?<\/span>/, ""));
    check("a scrolled batch reaches all of them", states(w, 3), "true true true");
    missing = w.swap(response(4, "", { read: true }), "actions-4");
    check("a set with no place on the page is dropped before htmx sees it", missing.length, 0);
    check("and the row is dimmed", w.row(4).classList.contains("is-read"), true);
  }

  // --- marking on scroll ---------------------------------------------------

  for (const [where, width] of [["the document", narrow], ["the list's own column", wide]]) {
    const w = open({ ids: ids(30), width });
    const scroll = (y) => (width === wide ? w.scrollList(y) : w.scrollPage(y));
    w.frame();
    await w.advance(dwell);
    scroll(250);
    await w.advance(quiet);
    check(`scrolling past marks read in ${where}`, w.marked, "1,2");
    scroll(1500);
    scroll(2500);
    await w.advance(quiet);
    check(`a flick in ${where} marks only what had been looked at`, w.marked, "1,2,3,4,5,6,7,8");
    scroll(2000);
    await w.advance(dwell);
    scroll(0);
    await w.advance(quiet);
    check(`leaving downwards in ${where} marks nothing`, w.marked, "1,2,3,4,5,6,7,8");
  }

  {
    const w = open({ page: "article", id: 4, ids: ids(30) });
    await w.settle();
    w.frame();
    await w.advance(dwell);
    w.scrollList(250);
    await w.advance(quiet);
    check("a list that arrived after the page marks too", w.marked, "1,2");
  }

  // Every way a list can go away or be laid out again, each with rows on screen for far
  // longer than it takes. The last says that the times really did start again: rows seen
  // only before the change are not carried over it.
  const upheavals = {
    "the hide button": (w) => w.click(w.button),
    "l": (w) => w.key("l"),
    "hiding and showing": async (w) => { await w.key("l"); w.frame(); await w.key("l"); },
    "narrowing past 66em": (w) => w.resize(narrow),
    "narrowing and widening": async (w) => { await w.resize(narrow); await w.resize(wide); },
    "turning a tablet": (w) => w.resize(1366, 1024),
    "turning a tablet past 66em": (w) => w.resize(768, 1024),
  };
  for (const [what, upheaval] of Object.entries(upheavals)) {
    const w = open({ ids: ids(30) });
    await w.click(w.link(5));
    w.frame();
    await w.advance(quiet);
    await upheaval(w);
    w.frame();
    if (w.listShows) w.scrollList(1500);
    await w.advance(quiet);
    check(`${what} marks nothing read`, w.marked, "");
  }
  for (const [what, sizes] of Object.entries({
    "widening past 66em with nothing open": [narrow, wide], "narrowing with nothing open": [wide, narrow],
    "turning a phone": [400, 800],
  })) {
    const w = open({ ids: ids(30), width: sizes[0] });
    w.frame();
    await w.advance(quiet);
    await w.resize(sizes[1]);
    await w.advance(quiet);
    check(`${what} marks nothing read`, w.marked, "");
  }

  {
    // Whatever takes a row off the page, it measures nothing, and nothing is not above
    // the top of the list.
    const w = open({ ids: ids(30) });
    w.frame();
    await w.advance(dwell);
    w.row(1).hidden = true;
    w.frame();
    await w.advance(quiet);
    check("a row that is no longer drawn has not been passed", w.marked, "");
  }

  {
    const w = open({ ids: ids(30) });
    w.frame();
    await w.advance(dwell);
    w.swap(response(1, "", { read: false }), "actions-1");
    w.scrollList(150);
    await w.advance(quiet);
    check("a row just marked unread is not marked by scrolling", w.marked, "");
  }

  // --- crossing the width --------------------------------------------------

  {
    const w = open({ ids: ids(30) });
    await w.click(w.link(5));
    w.scrollPage(900);
    await w.advance(200);
    await w.resize(narrow);
    check("below 66em the article is alone", w.displayed(w.$(".reader")) + " " + w.listShows, "true false");
    check("where it was being read", w.window.scrollY, 900);
    check("without an outline around its headline", w.document.activeElement.tagName, "BODY");
    await w.resize(wide);
    check("and beside its list again above it", w.listShows + " " + w.shown, "true 5");
  }

  {
    const w = open({ ids: ids(30) });
    w.scrollList(1230);
    await w.advance(200);
    await w.resize(narrow);
    check("with nothing open the list is there, at the same row", w.listShows + " " + w.window.scrollY, "true 1230");
    check("and the article's half is not", w.displayed(w.$(".article-pane")), false);
    w.scrollPage(410);
    await w.advance(200);
    await w.resize(wide);
    check("and the other way", w.list.scrollTop, 410);
  }

  // --- the bar under an article ----------------------------------------------

  {
    const w = open();
    const bars = () => w.document.querySelectorAll(".reader-bar");
    const whose = () => bars().map((bar) => bar.querySelector(".actions").getAttribute("data-article")).join();
    check("a list has no bar", bars().length, 0);
    await w.click(w.link(3));
    check("an article beside its list brings one", whose(), "3");
    check("which is not in the article", w.$(".reader .reader-bar"), null);
    check("and is not shown there", w.displayed(bars()[0]), false);
    await w.resize(narrow);
    check("narrowed, it is", w.displayed(bars()[0]), true);
    const all = w.document.descendants().map((el) => el.id).filter(Boolean);
    check("no two elements share an id", all.length, new Set(all).size);
    await w.resize(wide);
    await w.click(w.link(5));
    check("another article replaces it", whose(), "5");
    await w.key("u");
    check("closing the article removes it", bars().length, 0);

    await w.travel(-1);
    check("coming back to an article brings it back", whose(), "5");
    await w.resize(narrow);
    await w.travel(-2);
    check("and going back to the list on a narrow window removes it", bars().length, 0);
  }

  {
    const w = open({ page: "article", width: narrow });
    check("an article's own page has one", w.displayed(w.$(".reader-bar")), true);
    await w.click(w.$(".reader-bar a[rel='next']"));
    await w.click(w.$(".reader-bar a[rel='up']"));
    check("its links are followed by the browser", w.left.join(), "/articles/2?from=unread,/");
  }

  // --- gestures ------------------------------------------------------------

  const drag = (w, target, [x0, y0], [x1, y1]) => {
    w.touch("touchstart", x0, y0, target);
    w.touch("touchmove", x1, y1, target);
    w.touch("touchend", x1, y1, target);
  };

  {
    const w = open({ ids: ids(30) });
    await w.click(w.link(5));
    w.scrollPage(400);
    const prose = w.$(".reader p");
    drag(w, prose, [20, 200], [200, 205]);
    check("a swipe beside the list does nothing", w.shown + " " + w.left.length, "5 0");
    check("and does not move the article", w.$(".reader").hasAttribute("data-swiping"), false);
    await w.key("l");
    drag(w, prose, [20, 200], [200, 205]);
    await w.settle();
    check("with the list hidden it goes back to it", w.shown, null);
  }

  {
    const w = open({ page: "article", width: narrow, scrollY: 400 });
    drag(w, w.$(".reader p"), [20, 200], [200, 205]);
    check("below 66em a swipe goes back as before", w.left.join(), "/");
  }

  {
    const w = open({ ids: ids(30) });
    await w.click(w.link(5));
    const prose = w.$(".reader p");
    w.scrollPage(400);
    w.scrollList(0);
    drag(w, prose, [200, 100], [200, 250]);
    check("a pull in the middle of an article does not reload", w.left.length, 0);
    drag(w, w.link(1), [200, 100], [200, 250]);
    check("a pull from the top of the list does", w.left.join(), "/articles/5?from=unread");
    w.scrollPage(0);
    w.scrollList(300);
    drag(w, w.link(5), [200, 100], [200, 250]);
    check("a pull in the middle of the list does not", w.left.length, 1);
    drag(w, prose, [200, 100], [200, 250]);
    check("a pull from the top of the article does", w.left.length, 2);
  }

  {
    const w = open({ ids: ids(30) });
    await w.click(w.link(5));
    w.scrollPage(100000);
    drag(w, w.link(5), [200, 300], [200, 150]);
    check("a pull past the end needs the end of the list", w.left.length, 0);
    w.scrollList(30 * rowHeight - 500);
    drag(w, w.$(".reader p"), [200, 300], [200, 150]);
    check("and a touch in the list", w.left.length, 0);
    drag(w, w.link(30), [200, 300], [200, 150]);
    check("and with both it follows the link", w.left.join(), "/mark-read?from=unread");
  }

  // --- search results --------------------------------------------------------

  {
    const from = 'search-filtered:q="a: b" & c&unread=1';
    const listPath = "/search?q=%22a%3A+b%22&unread=1";
    const token = encodeURIComponent(from);
    const search = (more = {}) => open({ from, listPath, ids: ids(30), storage: new Map(), ...more });

    // What htmx, which runs first, has put there by itself.
    const session = new Map([["htmx-current-path-for-history", listPath]]);
    let w = search({ session });
    check("the address htmx notes is taken out again", session.size, 0);
    w.scrollList(200);
    check("a result opens in the pane", await w.click(w.link(4)), true);
    check("by its own URL, filters and all", w.url, `/articles/4?from=${token}`);
    check("beside the results", w.shown + " " + w.listShows, "4 true");
    check("its row is dimmed and selected", w.row(4).classList.contains("is-read") + " " + w.selected, "true 4");
    check("focus goes to the headline", w.focused.at(-1).el.tagName, "H1");

    // The selection is on another row, which has no buttons.
    await w.key("j");
    check("j moves along the results", w.selected + " " + w.shown, "5 4");
    await w.key("s");
    check("s stars the open article", w.pressed.at(-1), "/articles/4/star");
    await w.key("m");
    check("and m marks it", w.pressed.at(-1), "/articles/4/read");
    const pushed = w.pushes.length;
    check("n is not the page's", await w.key("n"), false);
    check("nor is p", await w.key("p"), false);
    check("and neither goes anywhere", w.shown + " " + w.pushes.length + " " + w.left.length, `4 ${pushed} 0`);
    await w.key("o");
    check("o opens the selected result", w.shown, "5");
    await w.key("k");
    await w.key("Enter");
    check("and so does Enter", w.shown, "4");

    await w.key("l");
    check("l hides the results", w.listShows, false);
    await w.key("u");
    check("u shows them first", w.listShows + " " + w.shown, "true 4");
    const at = w.list.scrollTop;
    await w.key("Escape");
    check("Escape closes the article onto the same search", w.shown + " " + w.url, "null " + listPath);
    check("with the results as they were", w.list.scrollTop + " " + w.row(4).classList.contains("is-read"), `${at} true`);
    check("the title is the search's", w.document.title.endsWith("Search — Tomekeeper"), true);
    check("reload means the search", w.$(".chrome .reload").href, listPath);
    check("focus is on the result", w.document.activeElement, w.link(4));
    await w.travel(-1);
    check("Back opens the article again", w.shown, "4");
    await w.travel(-3);
    check("and back past the first shows the same search", w.shown + " " + w.url, "null " + listPath);
    await w.travel(1);
    check("Forward opens the first result again", w.shown, "4");
    check("the document was never left", w.left.length, 0);
    check("nothing about the search is stored", [...w.storage].join(), "tome:list-hidden,0");
    check("nor kept in history", /[a-z]: b|unread/.test(JSON.stringify(w.entries.map((e) => e.state))), false);

    w = search();
    check("Enter in the form is the form's", await w.key("Enter", w.$(".go")), false);
    check("a link in it is followed", await w.click(w.$(".clear")), false);
    await w.key("s");
    check("with nothing open s has nothing to press", w.pressed.length, 0);

    w = search();
    await w.key("j");
    w.scrollList(1500);
    await w.advance(dwell);
    w.scrollList(2500);
    await w.advance(quiet);
    check("scrolling past results marks none", w.marked, "");
    w.scrollList(30 * rowHeight);
    drag(w, w.link(30), [200, 300], [200, 150]);
    check("and there is nothing at their end to pull", w.left.length, 0);

    // An article opened as a page of its own, from the results.
    w = search({ page: "article", id: 2 });
    await w.settle();
    check("an article's page asks for its search", w.requests.map((r) => r.url).join(), "/list?from=" + token);
    check("and shows it", w.listShows + " " + w.selected, "true 2");
    await w.click(w.$(".reader-nav a[rel='up']"));
    check("the way back closes it", w.shown + " " + w.url, "null " + listPath);
    check("without leaving", w.left.length, 0);

    w = search({ width: narrow });
    check("below 66em a result is the browser's", await w.click(w.link(4)), false);
    check("the link is followed", w.left.join(), `/articles/4?from=${token}`);
    check("nothing is requested", w.requests.length, 0);
    await w.key("j");
    check("and results are not rows to move among", w.selected, null);
  }

  // --- what is kept in the browser -----------------------------------------

  {
    const storage = new Map();
    const w = open({ storage });
    await w.click(w.link(3));
    await w.key("n");
    await w.key("l");
    await w.key("l");
    await w.key("u");
    await w.travel(-1);
    check("only whether the list is hidden is stored", [...storage.keys()].join(), "tome:list-hidden");
    const kept = JSON.stringify(w.entries.map((e) => e.state));
    check("history entries hold numbers and no content", /Article|<|Unread/.test(kept), false);
  }
}

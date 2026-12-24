// Tests for swiping a row of a list to star it or mark it read, in static/tome.js.
//
// Run by gestures.test.mjs, in the page that page.mjs makes. What these cannot say is
// anything about how a swipe looks or what a browser does with touch-action: only which
// button is pressed, what the row was told to show, and that nothing is left behind.
import { open, response, rowHeight } from "./page.mjs";

const wide = 1200;
const narrow = 900;

const words = (w, id) => w.row(id).querySelector(".row-swipe-says")?.children[1].textContent ?? null;
const armed = (w, id) => w.row(id).hasAttribute("data-row-armed");
const offset = (w, id) => w.row(id).style.props.get("--row-swipe") ?? null;

// Whether every row is where it was, with nothing uncovered.
const still = (w) => w.document.querySelectorAll(".row-swipe").length === 0 &&
  w.document.querySelectorAll("[data-row-swipe]").length === 0 &&
  w.document.querySelectorAll("[data-row-armed]").length === 0 &&
  w.document.querySelectorAll(".entry").every((row) => !row.style.props.has("--row-swipe"));

// swipe drags through each point in turn and lets go at the last. It reports whether
// the browser was kept from making a click of it.
function swipe(w, target, points) {
  w.touch("touchstart", ...points[0], target);
  points.slice(1).forEach(([x, y]) => w.touch("touchmove", x, y, target));
  return w.touch("touchend", ...points.at(-1), target);
}

const right = [[200, 150], [260, 152], [320, 154]];
const left = [[320, 150], [260, 152], [200, 154]];

// answer redraws the controls as the server would after the last thing sent.
function answer(w, state) {
  const [, id, what, on] = /^\/articles\/(\d+)\/(\w+) (\w+)$/.exec(w.sent.at(-1));
  state[{ star: "starred", read: "read" }[what]] = on === "true";
  w.swap(response(Number(id), "", state), "actions-" + id);
}

export async function rowSwipeChecks(check) {
  // --- what a swipe does ---------------------------------------------------

  for (const [what, path, action] of [["right", right, "star"], ["left", left, "read"]]) {
    const w = open({ width: narrow });
    const state = {};
    await w.key("j");
    await w.key("j");
    check("another row is selected", w.selected, "2");
    const kept = swipe(w, w.link(5), path);
    check(`a swipe ${what} presses that row's ${action} button once`, w.sent.join(), `/articles/5/${action} true`);
    check(`a swipe ${what} leaves the selection alone`, w.selected, "2");
    check(`a swipe ${what} is not also a click`, kept, true);
    check(`a swipe ${what} opens nothing and goes nowhere`, w.left.length + w.pushes.length, 0);
    check(`a swipe ${what} leaves the row in place before any answer`, still(w) && !!w.row(5), true);
    answer(w, state);
    swipe(w, w.link(5), path);
    check(`a second swipe ${what} undoes it`, w.sent.join(), `/articles/5/${action} true,/articles/5/${action} false`);
    check(`and the row is still there`, still(w) && !!w.row(5), true);
  }

  for (const [state, path, want] of [
    [{ starred: false }, right, "Star"], [{ starred: true }, right, "Remove star"],
    [{ read: false }, left, "Mark read"], [{ read: true }, left, "Mark unread"],
  ]) {
    const w = open({ width: narrow });
    w.swap(response(3, "", state), "actions-3");
    w.touch("touchstart", ...path[0], w.link(3));
    w.touch("touchmove", ...path[1], w.link(3));
    check(`${JSON.stringify(state)} uncovers the words for it`, words(w, 3), want);
    check(`${want} comes with a glyph`, w.row(3).querySelector(".row-swipe .glyph").textContent.length, 1);
    check(`${want} is not armed yet`, armed(w, 3), false);
    w.touch("touchmove", ...path[2], w.link(3));
    check(`${want} is still what it says when armed`, words(w, 3) + " " + armed(w, 3), want + " true");
  }

  {
    const w = open({ width: narrow });
    const at = (x) => w.touch("touchmove", x, 150, w.link(3));
    w.touch("touchstart", 200, 150, w.link(3));
    at(289);
    check("one pixel short is not far enough", armed(w, 3), false);
    check("until then the row is where the finger is", offset(w, 3), "89px");
    at(290);
    check("90 is", armed(w, 3), true);
    at(700);
    check("after that the row goes only a little further", offset(w, 3), "106px");
    at(260);
    check("dragging back disarms it", armed(w, 3) + " " + offset(w, 3), "false 60px");
    at(100);
    check("dragging past where it began does not turn it into the other swipe",
      `${words(w, 3)} ${offset(w, 3)}`, "Star 0px");
    w.touch("touchend", 100, 150, w.link(3));
    check("and letting go then does nothing", w.sent.length + " " + still(w), "0 true");
  }

  {
    // The words are a promise. An answer that arrives with the finger still down can
    // make the button do the opposite of what they said.
    const w = open({ width: narrow });
    w.touch("touchstart", 200, 150, w.link(3));
    w.touch("touchmove", 320, 150, w.link(3));
    w.swap(response(3, "", { starred: true }), "actions-3");
    w.touch("touchend", 320, 150, w.link(3));
    check("a swipe never does other than it said", w.sent.length + " " + still(w), "0 true");
  }

  {
    // The finger is on a button that is replaced under it, so the document hears no more.
    const w = open({ width: narrow });
    const button = w.$("#actions-3 button");
    w.touch("touchstart", 200, 150, button);
    w.touch("touchmove", 320, 150, button);
    w.swap(response(3, "", { read: true }), "actions-3");
    w.touch("touchend", 320, 150, button);
    check("a swipe from a button that was redrawn meanwhile still ends", still(w), true);
    check("and presses the button there is now", w.sent.join(), "/articles/3/star true");
  }

  // --- what is not a swipe -------------------------------------------------

  for (const [what, act] of Object.entries({
    "a short swipe": (w, t) => swipe(w, t, [[200, 150], [280, 152]]),
    "a cancelled touch": (w, t) => {
      w.touch("touchstart", 200, 150, t);
      w.touch("touchmove", 320, 150, t);
      w.touch("touchcancel", 320, 150, t);
      w.touch("touchend", 320, 150, t);
    },
    "two fingers": (w, t) => {
      w.touch("touchstart", 200, 150, t, [[250, 200]]);
      w.touch("touchmove", 320, 150, t, [[370, 200]]);
      w.touch("touchmove", 320, 150, t);
      w.touch("touchend", 320, 150, t);
    },
    "a second finger on the way": (w, t) => {
      w.touch("touchstart", 200, 150, t);
      w.touch("touchmove", 320, 150, t);
      w.touch("touchstart", 320, 150, t, [[250, 200]]);
      check("a second finger puts the row back at once", still(w), true);
      w.touch("touchmove", 340, 150, t);
      w.touch("touchend", 340, 150, t);
    },
    "a vertical drag that turns sideways": (w, t) => swipe(w, t, [[200, 150], [204, 180], [400, 185]]),
    "a diagonal": (w, t) => swipe(w, t, [[200, 150], [300, 250]]),
    "a touch at the left edge": (w, t) => swipe(w, t, [[23, 150], [200, 150]]),
    "a touch at the right edge": (w, t) => swipe(w, t, [[narrow - 23, 150], [600, 150]]),
    "a turn of the device": (w, t) => {
      w.touch("touchstart", 200, 150, t);
      w.touch("touchmove", 320, 150, t);
      w.resize(500, 900);
      check("a turn puts the row back at once", still(w), true);
      w.touch("touchend", 320, 150, t);
    },
    "a touch with the drawer open": (w, t) => { w.drawer("open"); swipe(w, t, right); },
    "a touch with the shortcuts open": (w, t) => { w.setPanel("open"); swipe(w, t, right); },
  })) {
    const w = open({ width: narrow, scrollY: 100 });
    act(w, w.link(3));
    check(`${what} presses nothing`, w.sent.length, 0);
    check(`${what} goes nowhere`, w.left.length, 0);
    check(`${what} leaves every row in place`, still(w), true);
  }

  {
    const w = open({ width: narrow });
    check("a tap is left to be a click", swipe(w, w.link(3), [[200, 150], [204, 153]]), false);
    check("just inside the edges is a swipe", (swipe(w, w.link(3), [[24, 150], [200, 150]]), w.sent.length), 1);
    w.touch("touchstart", 200, 150, w.$(".chrome"));
    w.touch("touchmove", 320, 150, w.$(".chrome"));
    w.touch("touchend", 320, 150, w.$(".chrome"));
    check("a swipe off the rows does nothing", w.sent.length, 1);
  }

  // --- one gesture to a touch ----------------------------------------------

  {
    // From the top of a list so short that it is also its end, which is where every
    // gesture is listening, and on to where each would act if it were its own touch.
    const w = open({ width: narrow, ids: [1, 2, 3] });
    const t = w.link(2);
    swipe(w, t, [[200, 150], [240, 155], [260, 400]]);
    check("a swipe that turns downwards does not reload", w.left.length, 0);
    swipe(w, t, [[200, 350], [240, 345], [260, 100]]);
    check("a swipe that turns upwards does not mark the list", w.left.length, 0);
    check("nor press anything short of the distance", w.sent.length, 0);
    check("neither control is left half pulled",
      w.$(".chrome").hasAttribute("data-pulling") || w.$(".stream-end").hasAttribute("data-pulling"), false);

    // Given up, it is still not theirs.
    w.touch("touchstart", 200, 350, t);
    w.touch("touchmove", 240, 345, t);
    w.touch("touchstart", 240, 345, t, [[300, 300]]);
    w.touch("touchmove", 240, 100, t);
    w.touch("touchend", 240, 100, t);
    check("a swipe given up is not handed to a pull", w.left.length, 0);

    swipe(w, t, [[200, 150], [202, 300]]);
    check("and the next touch is anybody's: a pull reloads", w.left.join(), "/");
    swipe(w, t, [[200, 350], [202, 200]]);
    check("or marks the list", w.left.join(), "/,/mark-read?from=unread");
    check("without a row swiped", w.sent.length, 0);
  }

  {
    const w = open({ page: "article", width: narrow, scrollY: 400 });
    const t = w.$(".reader p");
    swipe(w, t, left);
    check("a swipe left in an article does nothing", w.left.length + w.sent.length, 0);
    swipe(w, t, right);
    check("a swipe right in an article goes back", w.left.join(), "/");
    check("and presses nothing", w.sent.length, 0);
  }

  // --- the list beside an article ------------------------------------------

  {
    const w = open({ width: wide });
    await w.click(w.link(3));
    w.frame();
    await w.advance(1000);
    swipe(w, w.link(5), right);
    swipe(w, w.link(6), left);
    w.frame();
    await w.advance(5000);
    check("beside an article a swipe acts on its own row", w.sent.join(), "/articles/5/star true,/articles/6/read true");
    check("the article stays open", w.shown + " " + w.left.length + " " + w.pushes.length, "3 0 1");
    check("and in place", w.$(".reader").hasAttribute("data-swiping"), false);
    check("nothing is marked read by it", w.marked, "");

    w.touch("touchstart", 200, 150, w.link(5));
    w.touch("touchmove", 320, 150, w.link(5));
    await w.key("l", w.body);
    check("hiding the list puts the row back", still(w), true);
    w.touch("touchend", 320, 150, w.link(5));
    check("and nothing is pressed in it", w.sent.length, 2);
  }

  // --- marking on scroll ---------------------------------------------------

  {
    const w = open({ width: narrow, ids: Array.from({ length: 30 }, (_, i) => i + 1) });
    const state = { read: true };
    w.swap(response(1, "", state), "actions-1");
    swipe(w, w.link(1), left);
    answer(w, state);
    check("swiped to unread", w.sent.join() + " " + w.row(1).classList.contains("is-read"), "/articles/1/read false false");
    w.frame();
    await w.advance(1000);
    w.scrollPage(2 * rowHeight);
    await w.advance(5000);
    check("scrolling past it leaves it alone, and not its neighbor", w.marked, "2");
  }

  {
    // Passed, and brought back and swiped before the page had reported it.
    const w = open({ width: narrow, ids: Array.from({ length: 30 }, (_, i) => i + 1) });
    w.frame();
    await w.advance(1000);
    w.scrollPage(rowHeight);
    w.scrollPage(0);
    const state = {};
    swipe(w, w.link(1), left);
    answer(w, state);
    swipe(w, w.link(1), left);
    answer(w, state);
    await w.advance(5000);
    check("a report not yet sent does not undo a swipe", w.marked, "");
  }
}

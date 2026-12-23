// Keyboard navigation. The interface brief asks for it from day one, because this is a reading
// tool and reaching for a mouse to advance one article is the friction that makes
// a reader stop using it.
//
// Hand-written and small, for the same reason the CSS is: there is no build step,
// nothing here needs a framework, and a page that works without JavaScript should
// not be made to depend on it. Everything below is an accelerator for something
// that is already a link or a form.
//
//   j / ↓   next entry
//   k / ↑   previous entry
//   o / ⏎   open the selected entry
//   n       next article (in the reader)
//   p       previous article (in the reader)
//   u / esc back to the list the article was opened from
//   r       reload this page
//   s       star or unstar
//   m       mark read or unread
//   /       jump to search
//   g then u / a / s / f / c   go to unread, everything, starred, feeds, categories
(function () {
  "use strict";

  var selected = -1;

  // Mirrors the unread count onto the installed app's icon.
  //
  // This is the only thing here that is not an accelerator for a control already
  // on the page — there is no way to draw on an app icon in markup. Guarded
  // because setAppBadge exists on some platforms and not others, and clearing at
  // zero matters as much as setting: a badge that stays at 12 after everything is
  // read is worse than no badge, because it is a lie the reader cannot dismiss.
  function badge() {
    if (!navigator.setAppBadge) return;

    var count = parseInt(document.body.getAttribute("data-unread") || "0", 10);
    if (isNaN(count) || count <= 0) {
      if (navigator.clearAppBadge) navigator.clearAppBadge().catch(function () {});
      return;
    }
    navigator.setAppBadge(count).catch(function () {});
  }

  // applyUnread puts one authoritative count everywhere it is shown.
  //
  // Five places: the document title, the nav badge, the sidebar's, the tab bar's, and
  // the app icon. All were rendered at page load and then left to drift while somebody
  // read — and a badge fixed on its own would have disagreed with the numbers beside
  // it, which reads as a broken count rather than as a stale page.
  //
  // The number comes from the server, in the HX-Trigger header on a scrolled-mark
  // response or with the sidebar's counts, so this is not client-side arithmetic that
  // can drift from the truth.
  //
  // Only .badge.count means the total. The sidebar's per-feed and per-category
  // numbers are .sidebar-count, precisely so that this cannot write over them.
  function applyUnread(count) {
    if (typeof count !== "number" || count < 0) return;

    document.body.setAttribute("data-unread", String(count));

    // The visible badges. Hidden rather than shown as zero: a "0" beside a section
    // name is noise.
    var badges = ".chrome .badge.count, .sidebar .badge.count, .tabbar .badge.count";
    document.querySelectorAll(badges).forEach(function (el) {
      if (count > 0) {
        el.textContent = String(count);
        el.hidden = false;
      } else {
        el.hidden = true;
      }
    });

    // The title carries it as a prefix, which is what an installed app shows in a
    // task switcher. Rewritten rather than rebuilt, so the page's own title — which
    // this script does not know — survives.
    document.title = document.title.replace(/^\(\d+\)\s*/, "");
    if (count > 0) document.title = "(" + count + ") " + document.title;

    badge();
  }

  document.body.addEventListener("tome:unread", function (event) {
    if (event.detail) applyUnread(event.detail.count);
  });

  // Re-asserted when the app comes back to the foreground. The platform may have
  // cleared the icon while it was away, and nothing else would put it back until the
  // next navigation.
  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState === "visible") badge();
  });

  badge();

  // The sidebar: which folders are open, and how much is unread in each.
  //
  // Everything here is an addition to something that already works. The links, the
  // folders and the drawer are markup, and with no script the reader is missing two
  // things: numbers beside the names, and folders that stay open between pages.
  var sidebar = (function () {
    var nav = document.querySelector(".sidebar");
    var isOpen = false;

    // contains asks whether something happened in the sidebar.
    function contains(node) {
      return !!(node && node.closest && node.closest(".sidebar"));
    }

    // From the toggle event rather than by asking the element, because the event
    // arrives after the change: when Escape closes the drawer, this still says open
    // to the key press that did it, whichever of the two the browser does first.
    function drawerOpen() { return isOpen; }

    if (!nav) return { contains: contains, drawerOpen: drawerOpen };

    // The same width the stylesheet makes the sidebar permanent at.
    var wide = window.matchMedia ? window.matchMedia("(min-width: 87.5em)") : null;

    // The unread counts, asked for only while there is a sidebar to put them in.
    //
    // They are aggregates over the whole archive, so a page on a phone, or one whose
    // drawer stays shut, never asks. A burst of articles marked read is one request
    // and not one each: calls within the pause are folded together, and so is
    // anything that arrives while an answer is on its way.
    var pauseMs = 400;
    var timer = null;
    var asking = false;
    var again = false;

    function showing() {
      return isOpen || !!(wide && wide.matches);
    }

    // write puts one set of counts beside the links they belong to. No answer hides
    // them all: a missing number says nothing, and an old one says something untrue.
    function write(attribute, counts) {
      nav.querySelectorAll("[" + attribute + "]").forEach(function (el) {
        var count = counts ? counts[el.getAttribute(attribute)] : 0;
        el.textContent = count > 0 ? String(count) : "";
        el.hidden = !(count > 0);
      });
    }

    function apply(counts) {
      write("data-count-feed", counts && counts.feeds);
      write("data-count-category", counts && counts.categories);
      // The total from the same moment, so that Unread at the top of the sidebar
      // does not disagree with the feeds underneath it.
      if (counts) applyUnread(counts.total);
    }

    function ask() {
      if (timer) {
        window.clearTimeout(timer);
        timer = null;
      }
      if (!showing()) return;
      if (asking) {
        again = true;
        return;
      }
      asking = true;

      // Accept says what this is, which is what gets a session that has ended an
      // error rather than a redirect to the sign-in page.
      fetch("/unread-counts", { headers: { Accept: "application/json" } })
        .then(function (response) {
          if (!response.ok) throw new Error("unread counts: " + response.status);
          return response.json();
        })
        .then(apply)
        .catch(function () { apply(null); })
        .then(function () {
          asking = false;
          if (again) {
            again = false;
            askSoon();
          }
        });
    }

    function askSoon() {
      if (timer || !showing()) return;
      timer = window.setTimeout(ask, pauseMs);
    }

    nav.addEventListener("toggle", function (event) {
      isOpen = event.newState === "open";
      if (isOpen) ask();
    });

    // The drawer exists only between these two widths. A window dragged wider, or a
    // tablet turned on its side, leaves that range with the drawer still open: as a
    // column it could not sit beside the page, and on a phone's width it would be
    // open and invisible.
    if (wide) {
      var phone = window.matchMedia("(max-width: 34rem)");
      [wide, phone].forEach(function (width) {
        width.addEventListener("change", function () {
          if (width.matches && isOpen) nav.hidePopover();
          if (wide.matches) ask();
        });
      });
    }

    document.body.addEventListener("tome:unread", askSoon);
    document.addEventListener("visibilitychange", function () {
      if (document.visibilityState === "visible") askSoon();
    });

    // Which folders are open, remembered in this browser.
    //
    // Ids and never names: what somebody calls their folders is not something to
    // leave behind on a shared machine. Every access is guarded, because storage can
    // be switched off or full, and the only cost of that should be the remembering.
    var key = "tome:open-categories";

    function remembered() {
      try {
        var ids = JSON.parse(window.localStorage.getItem(key) || "[]");
        return Array.isArray(ids) ? ids.map(String) : [];
      } catch (e) {
        return [];
      }
    }

    function remember(id, open) {
      // Read again rather than kept, so two tabs do not undo each other.
      var ids = remembered().filter(function (other) { return other !== id; });
      if (open) ids.push(id);
      try {
        window.localStorage.setItem(key, JSON.stringify(ids));
      } catch (e) { /* not remembered, and nothing else is lost */ }
    }

    var openIds = remembered();
    nav.querySelectorAll("details[data-category]").forEach(function (details) {
      var id = details.getAttribute("data-category");
      // Only ever opens. The server has already opened the folder the reader is in,
      // and having closed it once elsewhere is no reason to hide where they are.
      if (openIds.indexOf(id) >= 0) details.open = true;

      // The press rather than the toggle event, which also fires for a folder that
      // was opened by the server or by the line above. Only a choice is remembered.
      // The press comes before the change it makes, hence the negation.
      details.querySelector("summary").addEventListener("click", function () {
        remember(id, !details.open);
      });
    });

    ask();

    return { contains: contains, drawerOpen: drawerOpen };
  })();

  // Whether a touch is the sidebar's and so no gesture of the page's: one that began
  // there, or any while the drawer lies over the page. A touch keeps the target it
  // began on, so this answers the same all the way through a drag.
  function sidebarTouch(event) {
    return sidebar.drawerOpen() || sidebar.contains(event.target);
  }

  // Follows a link the page has already drawn, so a keyboard shortcut can never
  // navigate somewhere the reader had no visible way to reach.
  function follow(selector) {
    var link = document.querySelector(selector);
    if (link) {
      link.click();
      return true;
    }
    return false;
  }

  function entries() {
    return Array.prototype.slice.call(document.querySelectorAll(".entry"));
  }

  function select(index) {
    var all = entries();
    if (all.length === 0) return;

    // Clamp rather than wrap. Wrapping from the last entry to the first is
    // disorienting when you cannot see both ends of the list.
    if (index < 0) index = 0;
    if (index >= all.length) index = all.length - 1;

    all.forEach(function (el) {
      el.classList.remove("is-selected");
    });

    var el = all[index];
    el.classList.add("is-selected");
    selected = index;

    // Keep the selection visible without yanking the page around when it already
    // is: nearest scrolls only as far as it must.
    el.scrollIntoView({ block: "nearest" });
  }

  function current() {
    var all = entries();
    if (selected < 0 || selected >= all.length) return null;
    return all[selected];
  }

  function open() {
    var el = current();
    if (!el) return;
    var link = el.querySelector("h2 a, h1 a");
    if (link) link.click();
  }

  // Clicks the toggle inside the selected entry, or the one on an article page.
  // Going through the button rather than issuing a request means htmx swaps the
  // control exactly as it would on a click, and the page needs no separate code
  // path for keyboard-driven changes.
  function press(which) {
    var scope = current() || document.querySelector(".reader");
    if (!scope) return;

    var forms = scope.querySelectorAll("form[action*='/" + which + "']");
    if (forms.length === 0) return;

    var button = forms[0].querySelector("button");
    if (button) button.click();
  }

  // Marking articles read as they are scrolled past.
  //
  // Inert unless the reader asked for it: the list carries data-mark-on-scroll only
  // when their preference and the list itself both allow it, which the server has
  // already resolved. Three properties, in the order they matter.
  //
  // **A row has to have been looked at.** It must be on screen for the best part of
  // a second before leaving upwards counts. A flick from the top of a page to the
  // bottom therefore marks nothing, and it does so for a structural reason rather
  // than a hopeful one: IntersectionObserver coalesces a fast scroll into a single
  // report per row, so the rows flung past never accumulate any visible time.
  //
  // **Leaving upwards, not merely leaving.** Scrolling back down past something you
  // had scrolled up to re-read must not mark it, so the exit is checked against the
  // top edge of the viewport.
  //
  // **One request for many rows.** A reader clearing a morning's backlog would
  // otherwise open fifty connections, one per row, each waiting on the last. These
  // accumulate and go in batches, with a beacon on the way out so that the last few
  // are not lost to a closed tab.
  //
  // What may actually be marked is the server's decision — starred and saved
  // articles are refused there, and the preference is re-read on every request — so
  // nothing here needs to know those rules or be trusted to apply them.
  var scrollMark = (function () {
    var list = document.querySelector(".stream[data-mark-on-scroll]");
    if (!list || !window.IntersectionObserver) return null;

    // Long enough that a row scrolled past on the way somewhere else is not
    // "read", short enough that a reader skimming headlines is not fighting it.
    var dwellMs = 900;
    // A pause in scrolling means the reader has stopped, which is the moment to
    // report what they have finished with.
    var quietMs = 1200;
    // Or sooner, if enough rows have gone by that waiting risks losing them.
    var flushAt = 25;
    // The server refuses more than 200 in one request.
    var maxBatch = 200;

    var seen = new Map();      // element -> when it first became visible
    var claimed = new Set();   // ids this page has already sent or queued
    var pending = [];
    var timer = null;
    var on = true;

    var observer = new IntersectionObserver(function (records) {
      records.forEach(function (record) {
        if (record.isIntersecting) {
          if (!seen.has(record.target)) seen.set(record.target, performance.now());
          return;
        }

        var since = seen.get(record.target);
        if (since === undefined) return;                       // never on screen
        if (performance.now() - since < dwellMs) return;        // glanced past
        // boundingClientRect is the geometry at the moment of the report, so this
        // asks the question that matters: did it leave over the top?
        if (record.boundingClientRect.bottom > 0) return;       // left downwards

        passed(record.target);
      });
    });

    // passed reports one row as finished with. Also called by the keyboard, where
    // moving the selection down past an entry means the same thing.
    function passed(entry) {
      if (!on || !entry) return;

      var id = entry.getAttribute("data-article");
      if (!id || claimed.has(id)) return;
      // A row already read needs nothing, and asking would spend a request to be
      // told so.
      if (entry.classList.contains("is-read")) return;

      claimed.add(id);
      pending.push(id);
      observer.unobserve(entry);

      // Dimmed here rather than waiting for the response, because the reader is
      // still scrolling and the row is the feedback. Only the class: the controls
      // inside the row are redrawn by the server's own fragment, so the button
      // cannot end up saying something the database disagrees with.
      entry.classList.add("is-read");

      if (pending.length >= flushAt) {
        send(false);
        return;
      }
      if (timer) window.clearTimeout(timer);
      timer = window.setTimeout(function () { send(false); }, quietMs);
    }

    // send posts a batch. leaving uses a beacon, which survives the page going
    // away but cannot bring back the redrawn controls — there is no page left to
    // put them on.
    function send(leaving) {
      if (timer) {
        window.clearTimeout(timer);
        timer = null;
      }
      if (!on || pending.length === 0) return;

      var batch = pending.splice(0, maxBatch);
      var ids = batch.join(",");

      if (leaving && navigator.sendBeacon) {
        navigator.sendBeacon("/mark-read/scrolled", new URLSearchParams({ ids: ids }));
        return;
      }

      // Through htmx so the response's out-of-band fragments are applied: each one
      // is the same control the row would have rendered on a reload, which is why
      // this does not redraw any buttons itself.
      if (window.htmx) {
        window.htmx
          .ajax("POST", "/mark-read/scrolled", { source: list, swap: "none", values: { ids: ids } })
          .catch(stop);
        return;
      }

      fetch("/mark-read/scrolled", {
        method: "POST",
        headers: { "Content-Type": "application/x-www-form-urlencoded" },
        body: new URLSearchParams({ ids: ids }),
        keepalive: true
      }).then(function (response) {
        if (!response.ok) stop();
      }).catch(stop);
    }

    // stop gives up for the life of this page. The expected cause is the reader
    // turning the preference off in another tab, which the server answers with a
    // refusal; retrying that on every scroll would be a request per row forever.
    function stop() {
      on = false;
      pending.length = 0;
      observer.disconnect();
    }

    // watch picks up rows, including the ones infinite scroll appends later.
    function watch() {
      if (!on) return;
      entries().forEach(function (entry) {
        if (entry.hasAttribute("data-watched")) return;
        entry.setAttribute("data-watched", "");
        if (entry.classList.contains("is-read")) return;
        observer.observe(entry);
      });
    }

    watch();
    document.body.addEventListener("htmx:afterSettle", watch);

    // Both events, because neither is reliable alone: pagehide is what fires on a
    // navigation, and visibilitychange is what fires when a phone's browser is
    // backgrounded and may never come back.
    window.addEventListener("pagehide", function () { send(true); });
    document.addEventListener("visibilitychange", function () {
      if (document.visibilityState === "hidden") send(true);
    });

    return { passed: passed };
  })();

  function typing(el) {
    if (!el) return false;
    var tag = el.tagName;
    return tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || el.isContentEditable;
  }

  var awaitingGo = false;

  document.addEventListener("keydown", function (event) {
    // Never steal a key from a text field, and never from a shortcut the browser
    // or the operating system owns.
    if (typing(event.target)) return;
    if (event.ctrlKey || event.metaKey || event.altKey) return;

    if (awaitingGo) {
      awaitingGo = false;
      var destinations = {
        u: "/", a: "/all", s: "/starred", f: "/feeds", c: "/categories"
      };
      var to = destinations[event.key];
      if (to) {
        event.preventDefault();
        window.location.href = to;
      }
      return;
    }

    // Enter on a control in the sidebar, or on the button that opens it, is for that
    // control. Below, it opens the selected entry and stops the browser acting on it.
    if (event.key === "Enter" && event.target && event.target.closest &&
        event.target.closest(".sidebar, .sidebar-open")) return;

    // With the drawer open, Escape closes the drawer, which the browser does by
    // itself. It must not also leave the article behind it.
    if (event.key === "Escape" && sidebar.drawerOpen()) return;

    switch (event.key) {
      case "j":
      case "ArrowDown":
        event.preventDefault();
        // The entry being left behind, reported only if the selection actually
        // moved: at the end of the list j is clamped, and pressing it against the
        // bottom must not keep marking the row it cannot leave.
        var leaving = current();
        select(selected + 1);
        if (scrollMark && leaving && current() !== leaving) scrollMark.passed(leaving);
        break;
      case "k":
      case "ArrowUp":
        event.preventDefault();
        select(selected - 1);
        break;
      case "o":
      case "Enter":
        event.preventDefault();
        open();
        break;
      case "s":
        event.preventDefault();
        press("star");
        break;
      case "m":
        event.preventDefault();
        press("read");
        break;

      // Moving along the list from inside an article, and getting back out of
      // one. These are the keys that matter most in the reader, because it is
      // the one view with nowhere else to go.
      case "n":
        if (follow(".reader-nav a[rel='next']")) event.preventDefault();
        break;
      case "p":
        if (follow(".reader-nav a[rel='prev']")) event.preventDefault();
        break;
      case "u":
      case "Escape":
        if (follow(".reader-nav a[rel='up']")) event.preventDefault();
        break;

      // Reload, because an installed app has no reload button. The control is on
      // the page, and this presses it.
      case "r":
        if (follow(".chrome .reload")) event.preventDefault();
        break;

      case "g":
        awaitingGo = true;
        break;
      case "/":
        event.preventDefault();
        window.location.href = "/search";
        break;
      default:
        break;
    }
  });

  // A click moves the selection there, so switching between mouse and keyboard
  // mid-list does not send the next j back to the top.
  document.addEventListener("click", function (event) {
    var entry = event.target.closest ? event.target.closest(".entry") : null;
    if (!entry) return;
    var index = entries().indexOf(entry);
    if (index >= 0) select(index);
  });

  // Pull past the bottom of a list to mark it read.
  //
  // An accelerator for the link the server already rendered at the end of the
  // list, exactly like every other thing in this file: with no JavaScript the
  // reader taps it instead, and the same two-step confirmation follows either way.
  // Nothing here writes anything — it follows an href.
  //
  // Only past the true bottom, which on a list that appends rows as they are
  // revealed is the only moment a pull means "I have finished" rather than "give me
  // more". That is also why the element the gesture attaches to is rendered by the
  // last page rather than sitting in the document: before then there is no bottom.
  (function () {
    // How far past the bottom counts. Big enough not to fire on the tail of a
    // flick, small enough to reach one-handed. A guess, like the dwell time above
    // it; change the number, not the structure.
    var threshold = 90;

    var pulling = null;
    var startY = 0;
    var distance = 0;

    function endOfList() {
      return document.querySelector(".stream-end[data-pull-to-mark]");
    }

    // atBottom asks the document, not the element: the gesture is about having run
    // out of list, and a short list can be at its end without ever scrolling.
    function atBottom() {
      var doc = document.documentElement;
      var scrolled = window.scrollY + window.innerHeight;
      return scrolled >= doc.scrollHeight - 2;
    }

    function reset() {
      if (!pulling) return;
      pulling.removeAttribute("data-pulling");
      pulling.removeAttribute("data-pull-armed");
      pulling.style.removeProperty("--pull");
      pulling = null;
      distance = 0;
    }

    document.addEventListener("touchstart", function (event) {
      if (event.touches.length !== 1) return;
      startY = event.touches[0].clientY;
      distance = 0;
    }, { passive: true });

    document.addEventListener("touchmove", function (event) {
      if (event.touches.length !== 1) return;
      if (sidebarTouch(event)) return;

      var end = endOfList();
      if (!end || !atBottom()) {
        reset();
        return;
      }

      // Dragging upwards moves content up, which is what asking for more of a list
      // looks like — and at the bottom there is no more.
      distance = startY - event.touches[0].clientY;
      if (distance <= 0) {
        reset();
        return;
      }

      pulling = end;
      end.setAttribute("data-pulling", "");
      // Capped at 1 so the transform stops growing once the gesture is complete;
      // the styling reads it as a fraction of the way there.
      var fraction = distance / threshold;
      end.style.setProperty("--pull", String(fraction > 1 ? 1 : fraction));
      if (distance >= threshold) {
        end.setAttribute("data-pull-armed", "");
      } else {
        end.removeAttribute("data-pull-armed");
      }
    }, { passive: true });

    document.addEventListener("touchend", function () {
      var armed = pulling && distance >= threshold;
      var link = armed ? pulling.querySelector("a.mark-read") : null;
      reset();
      // Following the link rather than posting: the confirmation page is what
      // makes an accidental pull cost nothing.
      if (link) window.location.href = link.href;
    });

    document.addEventListener("touchcancel", reset);
  })();

  // Swipe left-to-right to go back to the list.
  //
  // Follows the same link the keyboard's `u` does, for the same reason the pull
  // gesture follows an href: there is one way back, and a gesture is an accelerator
  // for it rather than a second implementation of it. `?from=` is what makes that
  // link know where "back" is at all.
  //
  // Left-to-right only, and back rather than previous, because that is the
  // direction every phone already uses for this. A gesture that means something
  // else in one app than in the rest of the device is a gesture people stop
  // trusting.
  //
  // Unlike the pull, the article itself follows the finger. The pull had a control
  // on screen to highlight; here the nav is at the top and the bottom of the
  // article, so an armed highlight would be off screen at exactly the moment the
  // gesture is worth having — which leaves movement as the only feedback there is.
  (function () {
    // The same distance the pull commits at, deliberately: two gestures in one
    // interface should not disagree about how far is far.
    var threshold = 90;

    var tracking = false;
    var startX = 0;
    var startY = 0;
    var article = null;

    function backLink() {
      return document.querySelector(".reader-nav a[rel='up']");
    }

    // A touch that begins inside something scrollable sideways belongs to that
    // thing. Archived bodies carry wide code blocks and tables on purpose, and
    // stealing the first sideways drag inside one would make them unreadable.
    function insideSidewaysScroller(node) {
      for (var el = node; el && el !== document.body; el = el.parentElement) {
        if (el.scrollWidth <= el.clientWidth + 1) continue;
        var overflow = window.getComputedStyle(el).overflowX;
        if (overflow === "auto" || overflow === "scroll") return true;
      }
      return false;
    }

    function release() {
      if (article) {
        article.removeAttribute("data-swiping");
        article.style.removeProperty("--swipe");
        article = null;
      }
      tracking = false;
    }

    document.addEventListener("touchstart", function (event) {
      release();
      if (event.touches.length !== 1) return;
      if (sidebarTouch(event)) return;
      if (!backLink()) return;
      if (insideSidewaysScroller(event.target)) return;

      article = document.querySelector("article.reader");
      if (!article) return;

      tracking = true;
      startX = event.touches[0].clientX;
      startY = event.touches[0].clientY;
    }, { passive: true });

    document.addEventListener("touchmove", function (event) {
      if (!tracking) return;
      if (event.touches.length !== 1) {
        release();
        return;
      }

      var dx = event.touches[0].clientX - startX;
      var dy = event.touches[0].clientY - startY;

      // Given up on the way rather than judged at the end: a drag that turns into
      // a vertical scroll must not be able to finish as a navigation, and reading
      // is mostly vertical scrolling.
      if (Math.abs(dy) > Math.abs(dx)) {
        release();
        return;
      }
      if (dx <= 0) {
        // Right-to-left means nothing here. Moving the article the wrong way would
        // promise a gesture that does not exist.
        if (article) {
          article.removeAttribute("data-swiping");
          article.style.removeProperty("--swipe");
        }
        return;
      }

      article.setAttribute("data-swiping", "");
      var fraction = dx / threshold;
      article.style.setProperty("--swipe", String(fraction > 1 ? 1 : fraction));
    }, { passive: true });

    document.addEventListener("touchend", function (event) {
      if (!tracking) {
        release();
        return;
      }
      var touch = event.changedTouches && event.changedTouches[0];
      var dx = touch ? touch.clientX - startX : 0;
      var dy = touch ? Math.abs(touch.clientY - startY) : 0;
      release();

      if (dx < threshold) return;
      if (dx < dy) return;
      follow(".reader-nav a[rel='up']");
    });

    document.addEventListener("touchcancel", release);
  })();

  // Pull down from the top to reload.
  //
  // Follows `.chrome .reload`, which is the link `r` presses and the only way to ask
  // for newer articles in a standalone window — the comment on that control in
  // base.html says as much: installed on a phone there is no address bar, no reload
  // button, and no pull-to-refresh. This is the gesture that comment was waiting for.
  //
  // It reloads the page. It does not poll the feeds; that control is on the Feeds
  // page and labeled, because it costs every subscribed site a request. A gesture
  // this easy to perform must not be the one that does that.
  //
  // The reload control is in the header, so at the top of the page — which is the
  // only place this gesture starts — it is on screen. That makes this the same shape
  // as the pull at the end of a list: highlight the control, because there is one to
  // highlight. The page follows the finger as well, which the swipe established.
  (function () {
    // The same distance the other two commit at.
    var threshold = 90;

    var tracking = false;
    var startY = 0;
    var startX = 0;
    var distance = 0;

    function control() {
      return document.querySelector(".chrome .reload");
    }

    function atTop() {
      return window.scrollY <= 0;
    }

    function release() {
      var el = document.querySelector(".chrome");
      if (el) {
        el.removeAttribute("data-pulling");
        el.removeAttribute("data-pull-armed");
        el.style.removeProperty("--pull");
      }
      tracking = false;
      distance = 0;
    }

    document.addEventListener("touchstart", function (event) {
      release();
      if (event.touches.length !== 1) return;
      if (sidebarTouch(event)) return;
      if (!atTop() || !control()) return;

      tracking = true;
      startY = event.touches[0].clientY;
      startX = event.touches[0].clientX;
    }, { passive: true });

    document.addEventListener("touchmove", function (event) {
      if (!tracking) return;
      if (event.touches.length !== 1) {
        release();
        return;
      }

      var dy = event.touches[0].clientY - startY;
      var dx = event.touches[0].clientX - startX;

      // Sideways wins if it is sideways: the swipe-back gesture starts from the same
      // touch, and two gestures that both fire is worse than either not firing.
      if (Math.abs(dx) > Math.abs(dy)) {
        release();
        return;
      }
      // Upwards is ordinary scrolling.
      if (dy <= 0) {
        release();
        return;
      }
      // No mid-drag check that we are still at the top: touchstart refuses to begin
      // away from it, and a downward drag cannot leave it. One was written here and
      // removed when neutering it changed nothing — a clause no test can reach is
      // either dead or protecting a state that does not occur.

      distance = dy;
      var chrome = document.querySelector(".chrome");
      if (!chrome) return;
      chrome.setAttribute("data-pulling", "");
      var fraction = distance / threshold;
      chrome.style.setProperty("--pull", String(fraction > 1 ? 1 : fraction));
      if (distance >= threshold) {
        chrome.setAttribute("data-pull-armed", "");
      } else {
        chrome.removeAttribute("data-pull-armed");
      }
    }, { passive: true });

    document.addEventListener("touchend", function () {
      var armed = tracking && distance >= threshold;
      release();
      if (armed) follow(".chrome .reload");
    });

    document.addEventListener("touchcancel", release);
  })();
})();

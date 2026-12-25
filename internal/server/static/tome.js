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
//   l       hide or show the list beside an article
//   r       reload this page
//   s       star or unstar
//   m       mark read or unread
//   /       jump to search
//   ?       show every shortcut; while that is open, no other key does anything
//   g then u / a / s / f / c   go to unread, everything, starred, feeds, categories
(function () {
  "use strict";

  // htmx notes the address of every page it loads on in the browser's session storage,
  // for a history of its own that is not used here. The address of a search is what the
  // reader typed, and an article opened from one carries it too, so the note goes.
  try {
    window.sessionStorage.removeItem("htmx-current-path-for-history");
  } catch (e) { /* without storage there is no note */ }

  var selected = -1;

  // What a list is made of: the articles of a list, or the results of a search.
  var rowSelector = ".entry, .result";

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

  // The panel that lists the shortcuts. It is markup, and its buttons open and close it
  // without this. What the script adds is the ? key, and leaving everything else on the
  // page alone while the panel is over it.
  var shortcuts = (function () {
    var panel = document.querySelector(".shortcuts");
    var isOpen = false;

    function contains(node) {
      return !!(node && node.closest && node.closest(".shortcuts"));
    }

    // No panel on the page, or a browser without popovers.
    if (!panel || !panel.showPopover) {
      var no = function () { return false; };
      return { contains: contains, isOpen: no, show: no };
    }

    // Where focus was when the panel opened. The browser puts it back there itself,
    // except when the panel was opened from the sidebar's drawer: it does that only for
    // the first of two popovers, and the reader would be left at the top of the page.
    var opener = null;

    // Open from before it is, so that a key pressed at once is already the panel's.
    // Closed only when the toggle event says so, which is after the key press that
    // closed it: see drawerOpen.
    panel.addEventListener("beforetoggle", function (event) {
      if (event.newState !== "open") return;
      opener = document.activeElement;
      isOpen = true;
    });
    panel.addEventListener("toggle", function (event) {
      isOpen = event.newState === "open";
      if (isOpen) return;
      // Closed by a press on some other control, focus is that control's. Otherwise it
      // is nowhere, or is still said to be in the panel that has just gone.
      var at = document.activeElement;
      if (opener && (!at || at === document.body || contains(at))) opener.focus({ preventScroll: true });
      opener = null;
    });

    return {
      contains: contains,
      isOpen: function () { return isOpen; },
      show: function () {
        // Named as the source, focus in the open drawer keeps the drawer open behind
        // the panel, as its button does.
        panel.showPopover({ source: document.activeElement || undefined });
        return true;
      }
    };
  })();

  // Whether a touch belongs to something lying over the page or beside it, and so is no
  // gesture of the page's: one that began in the sidebar or the shortcuts, or any while
  // the drawer or the shortcuts are open. A touch keeps the target it began on, so this
  // answers the same all the way through a drag.
  function overlayTouch(event) {
    return sidebar.drawerOpen() || sidebar.contains(event.target) ||
      shortcuts.isOpen() || shortcuts.contains(event.target);
  }

  // The list and the open article, side by side.
  //
  // An accelerator like everything else here. Each article link is a link to a page,
  // and with no script, or on a narrower screen, it is followed as one. Where there is
  // room for both, the script asks for the article alone, puts it beside the list, and
  // gives the browser the same address the link had.
  //
  // One element holds each half, and `open` says whether there is an article. The
  // stylesheet draws both halves at the width below; everywhere else the hidden
  // attribute, which is kept right at every width, leaves the one that matters.
  var split = (function () {
    var listPane = document.querySelector(".list-pane");
    var articlePane = document.querySelector(".article-pane");

    // Nothing to show side by side: a search form with no results yet, the settings, an
    // article from a bare link.
    if (!listPane || !articlePane) {
      var no = function () { return false; };
      return {
        on: no, isOpen: no, beside: no, inList: no, start: function () {},
        listRendered: function () { return true; },
        scroller: function () { return null; }
      };
    }

    // The whole of the stylesheet's condition and not only its width, so that the two
    // cannot disagree about whether there are two columns.
    var wide = window.matchMedia
      ? window.matchMedia("(min-width: 66em) and (scripting: enabled)") : null;

    var slot = articlePane.querySelector(".article-slot");
    var button = articlePane.querySelector(".list-toggle");
    var from = listPane.getAttribute("data-from");
    var listPath = listPane.getAttribute("data-path");

    var open = !!slot.querySelector(".reader");
    var loaded = !!listRoot();
    var loading = false;
    var failed = false;

    function on() { return !!(wide && wide.matches); }

    // The list in its half of the page, or null before it has come. A search is its form
    // and its results.
    function listRoot() { return listPane.querySelector(".stream, .search"); }

    function here() { return window.location.pathname + window.location.search; }

    function inList(node) {
      return !!(node && node.closest && node.closest(".list-pane"));
    }

    // Whether the list is on screen, in either of its places.
    function listRendered() {
      return on() ? !(open && (hidden || failed)) : !open;
    }

    // Whether the reader hid the list, remembered in this browser. Guarded like the
    // sidebar's folders: without storage it is remembered for as long as the page is.
    var key = "tome:list-hidden";
    var hidden = (function () {
      try {
        return window.localStorage.getItem(key) === "1";
      } catch (e) {
        return false;
      }
    })();

    function setHidden(value) {
      note();
      hidden = value;
      // Asking for the list again is also how one that could not be fetched is retried.
      if (!value) failed = false;
      try {
        window.localStorage.setItem(key, value ? "1" : "0");
      } catch (e) { /* not remembered, and nothing else is lost */ }
      draw();
      restore();
    }

    // draw makes the page match the state above. Everything that changes the state
    // ends here, so that no combination of the two halves is drawn in two ways.
    function draw() {
      var away = open && (hidden || failed);
      listPane.hidden = open;
      articlePane.hidden = !open;
      articlePane.querySelector(".pane-empty").hidden = open;
      if (away) {
        document.body.setAttribute("data-list-hidden", "");
      } else {
        document.body.removeAttribute("data-list-hidden");
      }

      // Only a page with two columns has anything to hide, and with nothing open the
      // list is all there is.
      button.hidden = !(on() && open);
      button.setAttribute("aria-expanded", away ? "false" : "true");
      button.textContent = away ? "Show list" : "Hide list";

      // Nothing can be left half moved in a list that has gone.
      if (!listRendered()) rowSwipe.cancel();
      if (on() && !away) fetchList();
      scrollMark.follow();
    }

    // --- where the reader was ---
    //
    // Hiding the list or crossing the width reflows both halves, and a position in
    // pixels means nothing afterwards. What was at the top of each is remembered
    // instead, and put back there. It is noted as the reader scrolls, because by the
    // time the browser reports a new width the old layout is gone.

    var listPlace = null;
    var articlePlace = null;
    var noteTimer = null;

    function listTop() { return on() ? listPane.getBoundingClientRect().top : 0; }

    function note() {
      if (noteTimer) {
        window.clearTimeout(noteTimer);
        noteTimer = null;
      }

      if (listRendered() && loaded) {
        listPlace = null;
        var top = listTop();
        if ((on() ? listPane.scrollTop : window.scrollY) > 0) {
          rows().some(function (row) {
            var box = row.getBoundingClientRect();
            if (box.bottom <= top) return false;
            listPlace = { row: row, offset: box.top - top };
            return true;
          });
        }
      }

      if (open) {
        articlePlace = { y: window.scrollY };
        if (window.scrollY > 0 && document.elementFromPoint) {
          // Whatever is a little below the top edge, and how far through it that is:
          // a paragraph is taller in a narrower column.
          var box = slot.getBoundingClientRect();
          var el = document.elementFromPoint(box.left + box.width / 2, 40);
          if (el && el !== slot && slot.contains(el)) {
            var at = el.getBoundingClientRect();
            articlePlace.el = el;
            articlePlace.through = (40 - at.top) / (at.height || 1);
          }
        }
      }
    }

    function noteSoon() {
      if (noteTimer) window.clearTimeout(noteTimer);
      noteTimer = window.setTimeout(function () {
        noteTimer = null;
        note();
        if (on() && !arriving) stamp();
      }, 100);
    }

    function restore() {
      if (listRendered() && loaded) {
        var by = listPlace
          ? listPlace.row.getBoundingClientRect().top - listTop() - listPlace.offset
          : null;
        if (on()) {
          listPane.scrollTop = by === null ? 0 : listPane.scrollTop + by;
        } else {
          window.scrollTo(0, by === null ? 0 : window.scrollY + by);
        }
      }
      if (open && articlePlace) {
        var y = articlePlace.y;
        if (articlePlace.el && slot.contains(articlePlace.el)) {
          var at = articlePlace.el.getBoundingClientRect();
          y = window.scrollY + at.top + at.height * articlePlace.through - 40;
        }
        window.scrollTo(0, y);
      }
    }

    // --- history ---
    //
    // The browser's own, with the article's own address, and nothing kept in it but
    // where the reader had scrolled to. htmx can do this too, by writing pages of a
    // private archive into the browser's storage, which is why it is not asked to.

    var shown = here();
    // The page this document was served as, when that was the list. It can have an
    // address other than the list's own: saving a page answers at /save.
    var served = open ? null : shown;
    var positions = {};
    var arriving = null;
    var ours = false;
    var entry = remembered();
    var entryKey = entry ? entry.key : freshKey();

    function remembered() {
      return (window.history.state && window.history.state.tome) || null;
    }

    function freshKey() { return String(Math.random()).slice(2); }

    // stamp writes the reader's place onto the entry they are at.
    function stamp() {
      window.history.replaceState({
        tome: {
          key: entryKey,
          y: arriving ? arriving.y : window.scrollY,
          list: listPane.scrollTop
        }
      }, "");
    }

    // From the first article opened here, positions are put back by this script: the
    // browser would do it at once, before the article it belongs to has arrived.
    function takeOver() {
      ours = true;
      window.history.scrollRestoration = "manual";
    }

    function push(page) {
      stamp();
      takeOver();
      arriving = null;
      entryKey = freshKey();
      window.history.pushState({ tome: { key: entryKey } }, "", page);
      shown = here();
    }

    function retitle(el) {
      if (!el) return;
      document.title = el.getAttribute("data-title");
      // Puts the unread count back in front of it.
      applyUnread(parseInt(document.body.getAttribute("data-unread") || "0", 10));
    }

    // Reload means what is on screen now, and not what this document was served as.
    function reloadsHere() {
      var link = document.querySelector(".chrome .reload");
      if (link) link.setAttribute("href", here());
    }

    // --- fetching ---

    // ask fetches half a page. Anything but that half is an error, including a 200:
    // when the session has ended the answer is the sign-in page.
    function ask(url, half) {
      return fetch(url, { headers: { "HX-Request": "true" } }).then(function (response) {
        if (!response.ok || response.redirected ||
            response.headers.get("Tome-Pane") !== half) {
          throw new Error(url + ": " + response.status);
        }
        return response.text().then(function (html) {
          return { response: response, content: parsed(html) };
        });
      });
    }

    function process(el) {
      if (window.htmx) window.htmx.process(el);
    }

    // The list is asked for once, when there is first a place on screen for it: never
    // on a narrow screen, and not while the reader has it hidden.
    function fetchList() {
      if (loaded || loading || failed) return;
      loading = true;

      ask("/list?from=" + encodeURIComponent(from), "list").then(function (got) {
        listPane.replaceChildren(got.content);
        process(listPane);
        loaded = true;
        // Coming back to an article's own page: the list as it was left.
        if (entry && entry.key === entryKey && entry.list) listPane.scrollTop = entry.list;
        if (!open) retitle(listRoot());
        selectOpen();
        scrollMark.reset();
      }).catch(function () {
        if (loaded) return;
        failed = true;
        if (!open) {
          // Nothing open and no list is an empty page. The list has one of its own.
          window.location.href = listPath;
          return;
        }
        note();
        draw();
        restore();
      }).then(function () { loading = false; });
    }

    // Only the last article asked for is shown. The earlier ones may still arrive, and
    // still say something true: the server marked them read.
    var latest = 0;

    function load(page, pushes, y) {
      var turn = ++latest;
      var url = new URL(page, window.location.href);
      url.searchParams.set("pane", "1");

      ask(url.pathname + url.search, "article").then(function (got) {
        var reader = got.content.querySelector(".reader");
        if (!reader) throw new Error(page + ": no article");
        applyRowControls(got.content);
        if (turn !== latest) return;

        note();
        if (pushes) push(page);
        slot.replaceChildren(got.content);
        process(slot);
        open = true;
        articlePlace = null;
        draw();

        retitle(reader);
        reloadsHere();
        announce(got.response);
        selectOpen();
        window.scrollTo(0, y);
        arriving = null;

        // Read out by a screen reader, and where the arrow keys scroll from.
        var heading = reader.querySelector("h1");
        if (heading) {
          heading.setAttribute("tabindex", "-1");
          heading.focus({ preventScroll: true });
        }
      }).catch(function () {
        // The article's own page has whatever there is to say about it.
        if (turn === latest) window.location.href = page;
      });
    }

    // The controls of the row, which came with the article because opening it marked it
    // read. Taken out of what is about to be inserted whether or not there is a row.
    function applyRowControls(content) {
      dimRows(content);
      content.querySelectorAll("[hx-swap-oob]").forEach(function (el) {
        var old = document.getElementById(el.id);
        el.remove();
        el.removeAttribute("hx-swap-oob");
        if (!old) return;
        old.replaceWith(el);
        process(el);
      });
    }

    // The unread total, as the event htmx would have made of the same header.
    function announce(response) {
      var detail;
      try {
        detail = JSON.parse(response.headers.get("HX-Trigger"))["tome:unread"];
      } catch (e) {
        return;
      }
      if (detail) document.body.dispatchEvent(new CustomEvent("tome:unread", { detail: detail }));
    }

    function selectOpen() {
      var reader = slot.querySelector(".reader");
      if (!reader) return;
      var id = reader.getAttribute("data-article");
      selectRow(rows().filter(function (row) {
        return row.getAttribute("data-article") === id;
      })[0]);
    }

    // clear leaves the list with nothing open.
    function clear() {
      latest++;
      note();
      open = false;
      articlePlace = null;
      slot.replaceChildren();
      draw();
      restore();
      arriving = null;
      if (on()) window.scrollTo(0, 0);

      retitle(listRoot());
      reloadsHere();

      // Focus was in the article that has gone.
      var row = current();
      var link = row && row.querySelector("h2 a");
      if (link) link.focus({ preventScroll: true });
    }

    function close() {
      push(listPath);
      clear();
    }

    // back is what u and Escape do: first the list, if it is out of sight, and then
    // out of the article. Reports false when the link to the list has to be followed.
    function back() {
      if (failed) return false;
      if (hidden) {
        setHidden(false);
      } else {
        close();
      }
      return true;
    }

    // Whether an address is an article in this page's own list.
    function isArticle(page) {
      var url = new URL(page, window.location.href);
      return /^\/articles\/\d+$/.test(url.pathname) && url.searchParams.get("from") === from;
    }

    function onPopState(event) {
      var state = (event.state && event.state.tome) || null;
      var page = here();
      entryKey = state ? state.key : freshKey();
      var y = entryKey in positions ? positions[entryKey] : state && state.y;

      if (page === shown) {
        // A link within the article, to a footnote or back from one.
        if (state && typeof y === "number") window.scrollTo(0, y);
        if (!state) window.history.replaceState({ tome: { key: entryKey } }, "");
        return;
      }

      shown = page;
      arriving = { y: y || 0 };
      if (isArticle(page)) {
        load(page, false, arriving.y);
      } else if ((page === served || page === listPath) && (loaded || on())) {
        clear();
      } else {
        window.location.reload();
      }
    }

    // A plain click on a link to an article, or on the way back to the list. Anything
    // held down with it, and any other button, asks the browser for something else.
    function onClick(event) {
      if (!on() || event.defaultPrevented || event.button) return;
      if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;

      var link = event.target.closest ? event.target.closest("a[href]") : null;
      if (!link || (link.target && link.target !== "_self")) return;
      var page = link.getAttribute("href");

      if (link.closest(rowSelector) || link.closest(".reader-nav")) {
        if (isArticle(page)) {
          event.preventDefault();
          load(page, page !== here(), 0);
        } else if (link.getAttribute("rel") === "up" && (loaded || loading)) {
          event.preventDefault();
          close();
        }
      }
    }

    // The width was crossed, one way or the other.
    function onCross() {
      if (noteTimer) {
        window.clearTimeout(noteTimer);
        noteTimer = null;
      }
      draw();
      restore();
      scrollMark.reset();

      // Focus put on the headline has no outline beside a list, and would grow one on
      // a page that never had it.
      var heading = slot.querySelector("h1[tabindex]");
      if (heading && !on()) heading.blur();
    }

    function start() {
      button.addEventListener("click", function () { setHidden(listRendered()); });
      document.addEventListener("click", onClick);
      window.addEventListener("popstate", onPopState);
      if (wide) wide.addEventListener("change", onCross);

      window.addEventListener("scroll", function () {
        if (!arriving) positions[entryKey] = window.scrollY;
        noteSoon();
      }, { passive: true });
      listPane.addEventListener("scroll", noteSoon, { passive: true });

      // Leaving for another document hands the position back to the browser, which
      // knows better than this when a page is ready to be scrolled. Coming back can
      // mean this same document, still as it was.
      window.addEventListener("pagehide", function () {
        if (ours) window.history.scrollRestoration = "auto";
      });
      window.addEventListener("pageshow", function (event) {
        if (ours && event.persisted) takeOver();
      });

      draw();
      if (entry && on()) {
        if (loaded && entry.list) listPane.scrollTop = entry.list;
        if (entry.y && window.history.scrollRestoration === "manual") window.scrollTo(0, entry.y);
      }
    }

    return {
      on: on,
      isOpen: function () { return open; },
      listRendered: listRendered,
      inList: inList,
      // Both on screen at once.
      beside: function () { return on() && open && listRendered(); },
      // The element the list scrolls in, or null while that is the document.
      scroller: function () { return on() ? listPane : null; },
      toggle: function () { setHidden(listRendered()); },
      back: back,
      start: start
    };
  })();

  // The controls in a response say whether their article is read, and its row in the
  // list is dimmed to match whichever set was pressed.
  function dimRows(content) {
    content.querySelectorAll(".actions[data-read]").forEach(function (el) {
      var id = el.getAttribute("data-article");
      var read = el.getAttribute("data-read") === "true";
      rows().forEach(function (row) {
        if (row.getAttribute("data-article") !== id) return;
        if (read) {
          row.classList.add("is-read");
        } else {
          row.classList.remove("is-read");
        }
      });
      if (!read) scrollMark.spare(id);
    });
  }

  function parsed(html) {
    var template = document.createElement("template");
    template.innerHTML = html;
    return template.content;
  }

  // A response that changes an article carries its controls for every place that can show
  // them: its row, the article itself, and the bar at the foot of the window. Usually
  // some of those are not on the page. htmx reports each of them as an error, so they
  // are taken out before htmx sees them.
  document.body.addEventListener("htmx:beforeSwap", function (event) {
    var detail = event.detail;
    if (!detail || !detail.shouldSwap) return;
    if (String(detail.serverResponse).indexOf("hx-swap-oob") < 0) return;

    var content = parsed(detail.serverResponse);
    dimRows(content);
    var kept = "";
    Array.prototype.slice.call(content.children).forEach(function (el) {
      if (!el.hasAttribute("hx-swap-oob") || document.getElementById(el.id)) kept += el.outerHTML;
    });
    detail.serverResponse = kept;
  });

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

  // Every row of the list, whether or not the list is on screen.
  function rows() {
    return Array.prototype.slice.call(document.querySelectorAll(rowSelector));
  }

  // The rows there are to move among: none, while the list is out of sight. Search
  // results are links to follow until they stand beside an article, and rows only there.
  function entries() {
    if (!split.listRendered()) return [];
    return split.on() ? rows() : rows().filter(function (row) { return row.classList.contains("entry"); });
  }

  // selectRow marks one row, or none: an article can be open that the list has not
  // loaded, and leaving the last one marked would say something untrue.
  function selectRow(row) {
    rows().forEach(function (el, index) {
      el.classList.remove("is-selected");
      if (el === row) selected = index;
    });
    if (!row) {
      selected = -1;
      return;
    }
    row.classList.add("is-selected");

    // Keep the selection visible without yanking the page around when it already
    // is: nearest scrolls only as far as it must.
    row.scrollIntoView({ block: "nearest" });
  }

  function select(index) {
    var all = entries();
    if (all.length === 0) return;

    // Clamp rather than wrap. Wrapping from the last entry to the first is
    // disorienting when you cannot see both ends of the list.
    if (index < 0) index = 0;
    if (index >= all.length) index = all.length - 1;

    selectRow(all[index]);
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

  // The button of one of the toggles in a row or an article, or null.
  function toggleIn(scope, which) {
    return scope.querySelector("form[action*='/" + which + "'] button");
  }

  // Clicks the toggle inside the selected entry, or the open article's when no entry
  // is selected or the one that is has no buttons, which is so of a search result.
  // Going through the button rather than issuing a request means htmx swaps the
  // control exactly as it would on a click, and the page needs no separate code
  // path for keyboard-driven changes.
  function press(which) {
    var row = current();
    var reader = document.querySelector(".reader");
    var button = (row && toggleIn(row, which)) || (reader && toggleIn(reader, which));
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
  // top edge of whatever the list scrolls in: the window, or a column of its own
  // beside an article.
  //
  // **Scrolling, and nothing else.** Hiding the list takes every row off the screen at
  // once, and turning a tablet moves them all, and neither means the reader got to the
  // end of anything. A row that is not drawn is never counted as passed, and the time
  // each row has been on screen starts again whenever the list is hidden, shown, given
  // another scroller or laid out at another width.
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
    if (!window.IntersectionObserver) {
      var nothing = function () {};
      return { passed: nothing, spare: nothing, reset: nothing, follow: nothing };
    }

    // Looked for each time, because a list can arrive after the page did.
    function list() {
      return document.querySelector(".stream[data-mark-on-scroll]");
    }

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

    var observer = null;
    var watching = null;       // the scroller being watched, or false for none

    function observed(records, from) {
      // Reports made before the last reset are about a layout that has gone.
      if (from !== observer) return;
      records.forEach(function (record) {
        if (record.isIntersecting) {
          if (!seen.has(record.target)) seen.set(record.target, performance.now());
          return;
        }

        var since = seen.get(record.target);
        if (since === undefined) return;                       // never on screen
        if (performance.now() - since < dwellMs) return;        // glanced past

        // boundingClientRect is the geometry at the moment of the report, so this
        // asks the question that matters: did it leave over the top? A row that is not
        // drawn at all reports zeros, which would otherwise look like exactly that.
        var box = record.boundingClientRect;
        if (box.width === 0 && box.height === 0) {              // hidden, not passed
          seen.delete(record.target);
          return;
        }
        var top = record.rootBounds ? record.rootBounds.top : 0;
        if (box.bottom > top) return;                           // left downwards

        passed(record.target);
      });
    }

    // reset forgets how long each row has been on screen and starts watching again,
    // in whichever scroller the list is in now.
    function reset() {
      if (!on) return;
      if (observer) observer.disconnect();
      observer = null;
      seen.clear();
      watching = split.listRendered() ? split.scroller() : false;
      if (watching === false || !list()) return;
      observer = new IntersectionObserver(observed, { root: watching });
      watch();
    }

    // follow is reset, but only if the list has moved.
    function follow() {
      if (watching !== (split.listRendered() ? split.scroller() : false)) reset();
    }

    // spare leaves one article out of this from here on. For one the reader has just
    // marked unread: that was a decision, and scrolling is not. Not even scrolling that
    // came before it and has not been reported yet.
    function spare(id) {
      claimed.add(id);
      var at = pending.indexOf(id);
      if (at >= 0) pending.splice(at, 1);
    }

    // passed reports one row as finished with. Also called by the keyboard, where
    // moving the selection down past an entry means the same thing.
    function passed(entry) {
      if (!on || !entry || !list()) return;

      var id = entry.getAttribute("data-article");
      if (!id || claimed.has(id)) return;
      // A row already read needs nothing, and asking would spend a request to be
      // told so.
      if (entry.classList.contains("is-read")) return;

      claimed.add(id);
      pending.push(id);
      if (observer) observer.unobserve(entry);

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
          .ajax("POST", "/mark-read/scrolled", { source: list(), swap: "none", values: { ids: ids } })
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
      if (observer) observer.disconnect();
    }

    // watch picks up rows, including the ones infinite scroll appends later.
    function watch() {
      if (!on || !observer) return;
      entries().forEach(function (entry) {
        if (entry.classList.contains("is-read")) return;
        if (claimed.has(entry.getAttribute("data-article"))) return;
        observer.observe(entry);    // a second time is no change
      });
    }

    document.body.addEventListener("htmx:afterSettle", watch);

    // A new width is a new layout, whichever side of the split it falls on. A new
    // height alone is a phone's browser putting its address bar away.
    var width = window.innerWidth;
    window.addEventListener("resize", function () {
      if (window.innerWidth === width) return;
      width = window.innerWidth;
      reset();
    });

    // Both events, because neither is reliable alone: pagehide is what fires on a
    // navigation, and visibilitychange is what fires when a phone's browser is
    // backgrounded and may never come back.
    window.addEventListener("pagehide", function () { send(true); });
    document.addEventListener("visibilitychange", function () {
      if (document.visibilityState === "hidden") send(true);
    });

    return { passed: passed, spare: spare, reset: reset, follow: follow };
  })();

  // Swipe a row of a list right to star it, or left to mark it read. Again undoes it.
  //
  // Presses the row's own button, for the reason press() does: one way to write, and the
  // response redraws the controls. So what the swipe will do is whatever that button
  // would, and the words the row uncovers are taken from the button's state each time
  // they are drawn. The row it belongs to is the one under the finger, whichever one the
  // keyboard has selected, and the selection stays where it was.
  //
  // Decided once, at the first movement big enough to have a direction. Mostly down is a
  // scroll, and stays one however it goes on; anything else is a swipe, and keeps the
  // side it started towards. The stylesheet has already told the browser that sideways
  // in a row is not its business, so there is no scrolling here to be stopped.
  //
  // The other gestures listen to the same touch, and ask claimed() before they act on
  // it. A swiped touch stays claimed until the next one begins, so that letting go of it
  // half way hands it to nobody.
  var rowSwipe = (function () {
    // The same distance the other gestures commit at. A quarter of the list beside an
    // article, and not much more of the narrowest phone, so neither needs less.
    var threshold = 90;
    // How much further than that a row goes, and at what fraction of the finger's pace.
    var give = 16;
    var drag = 0.2;
    // Movement below this has no direction yet. A finger is never quite still.
    var slop = 10;
    // The edges of the window are the device's own way back.
    var edge = 24;

    // What each side means, for a button that is not pressed and for one that is. The
    // glyph is the one the button will have afterwards.
    var says = {
      star: { off: ["★", "Star"], on: ["☆", "Remove star"] },
      read: { off: ["◉", "Mark read"], on: ["◯", "Mark unread"] }
    };

    var touch = null;     // the one being followed, until the finger lifts
    var claimed = false;  // whether the last touch was a swipe, even one given up
    var pressing = false;

    var reveal = document.createElement("div");
    reveal.setAttribute("class", "row-swipe");
    // Only somebody swiping needs it. The button says the same to everybody else.
    reveal.setAttribute("aria-hidden", "true");
    var words = document.createElement("div");
    words.setAttribute("class", "row-swipe-says");
    var glyph = document.createElement("span");
    glyph.setAttribute("class", "glyph");
    var label = document.createElement("span");
    words.append(glyph);
    words.append(label);
    reveal.append(words);

    function pressed(button) {
      return button.getAttribute("aria-pressed") === "true" ? "on" : "off";
    }

    // restore puts the row back. The stylesheet decides whether that is seen to happen.
    function restore() {
      touch.armed = false;
      touch.row.removeAttribute("data-row-swipe");
      touch.row.removeAttribute("data-row-armed");
      touch.row.style.removeProperty("--row-swipe");
      reveal.remove();
    }

    // cancel gives up on the touch, which is still down and can do nothing more.
    function cancel() {
      if (!touch) return;
      restore();
      touch.over = true;
    }

    function forget() {
      if (!touch) return;
      restore();
      touch.target.removeEventListener("touchmove", onMove);
      touch.target.removeEventListener("touchend", onEnd);
      touch.target.removeEventListener("touchcancel", forget);
      touch = null;
    }

    function draw(distance) {
      var button = toggleIn(touch.row, touch.which);
      if (!button) {
        cancel();
        return;
      }
      var past = distance - threshold;
      if (past > 0) distance = threshold + Math.min(past * drag, give);

      touch.state = pressed(button);
      touch.armed = past >= 0;
      glyph.textContent = says[touch.which][touch.state][0];
      label.textContent = says[touch.which][touch.state][1];
      if (reveal.parentNode !== touch.row) touch.row.append(reveal);

      touch.row.setAttribute("data-row-swipe", touch.which);
      touch.row.style.setProperty("--row-swipe", distance + "px");
      if (touch.armed) {
        touch.row.setAttribute("data-row-armed", "");
      } else {
        touch.row.removeAttribute("data-row-armed");
      }
    }

    function onMove(event) {
      if (touch.over) return;
      if (event.touches.length !== 1) {
        cancel();
        return;
      }

      var dx = event.touches[0].clientX - touch.x;
      var dy = event.touches[0].clientY - touch.y;

      if (!touch.which) {
        if (Math.max(Math.abs(dx), Math.abs(dy)) < slop) return;
        var which = dx > 0 ? "star" : "read";
        if (Math.abs(dy) >= Math.abs(dx) || !toggleIn(touch.row, which)) {
          touch.over = true;
          return;
        }
        touch.which = which;
        claimed = true;
      }
      draw(Math.max(0, touch.which === "star" ? dx : -dx));
    }

    function onEnd(event) {
      // The browser may still make a click of it, on whatever the finger began on.
      if (claimed && event.cancelable) event.preventDefault();

      var button = touch.armed ? toggleIn(touch.row, touch.which) : null;
      // Redrawn since the words were: what was promised is no longer what it does.
      if (button && pressed(button) !== touch.state) button = null;
      forget();

      if (!button) return;
      pressing = true;
      button.click();
      pressing = false;
    }

    document.addEventListener("touchstart", function (event) {
      if (event.touches.length !== 1) {
        cancel();
        return;
      }
      forget();
      claimed = false;
      if (overlayTouch(event)) return;

      var target = event.target;
      var row = target.closest ? target.closest(".entry") : null;
      if (!row) return;
      var x = event.touches[0].clientX;
      if (x < edge || x > window.innerWidth - edge) return;

      touch = {
        target: target, row: row, x: x, y: event.touches[0].clientY,
        which: null, state: null, armed: false, over: false
      };
      // On what was touched and not on the document: a response can redraw the button
      // the finger is on, and from then on that is the only place the touch is heard.
      // It also means that the claim is made before the other gestures hear of a move.
      target.addEventListener("touchmove", onMove, { passive: true });
      target.addEventListener("touchend", onEnd);
      target.addEventListener("touchcancel", forget);
    }, { passive: true });

    // Turning the device moves everything the finger was on.
    window.addEventListener("resize", cancel);

    return {
      cancel: cancel,
      claimed: function () { return claimed; },
      pressing: function () { return pressing; }
    };
  })();

  // After all of them, because each asks another about the list.
  scrollMark.reset();
  split.start();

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

    // With the shortcuts open every key is the browser's: Escape closes them, Enter
    // presses their button, the arrows scroll them. None of it may reach the page
    // behind, and neither may a g pressed before they opened.
    if (shortcuts.isOpen()) {
      awaitingGo = false;
      return;
    }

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

    // Enter on a control in the sidebar, on a button that opens it or the shortcuts, or
    // among an article's tags or a search's filters, is for that control. Below, it opens
    // the selected entry and stops the browser acting on it.
    if (event.key === "Enter" && event.target && event.target.closest &&
        event.target.closest(".sidebar, .sidebar-open, .shortcuts-open, .article-tags, .search-form")) return;

    // The same beside an article, where there are controls on both sides and focus is
    // often on one. A headline in the list is left out: Enter there opens it.
    if (event.key === "Enter" && split.on() && event.target && event.target.closest) {
      var control = event.target.closest("a, button, summary");
      if (control && !(control.tagName === "A" && control.closest(rowSelector) && current())) return;
    }

    // The arrows are the list's when it has something to move among and the reader is
    // in it. Otherwise they scroll, which the browser does.
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      if (entries().length === 0) return;
      if (split.isOpen() && !split.inList(event.target)) return;
    }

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
        if (leaving && current() !== leaving) scrollMark.passed(leaving);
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
        // Beside its list the article is closed rather than left.
        if (split.on() && split.isOpen() && split.back()) {
          event.preventDefault();
          break;
        }
        if (follow(".reader-nav a[rel='up']")) event.preventDefault();
        break;

      case "l":
        if (split.on() && split.isOpen()) {
          event.preventDefault();
          split.toggle();
        }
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

      // The character and not the key it is on, which is a different one from layout to
      // layout. Shift is how most of them type it, so Shift is not looked at.
      case "?":
        if (shortcuts.show()) event.preventDefault();
        break;
      default:
        break;
    }
  });

  // A click moves the selection there, so switching between mouse and keyboard
  // mid-list does not send the next j back to the top. A swipe is not one: moving the
  // selection can scroll the list, and the row is meant to stay where it was.
  document.addEventListener("click", function (event) {
    if (rowSwipe.pressing()) return;
    var entry = event.target.closest ? event.target.closest(rowSelector) : null;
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
      if (!split.listRendered()) return null;
      return document.querySelector(".stream-end[data-pull-to-mark]");
    }

    // atBottom asks the scroller, not the element: the gesture is about having run
    // out of list, and a short list can be at its end without ever scrolling.
    function atBottom() {
      var pane = split.scroller();
      if (pane) return pane.scrollTop + pane.clientHeight >= pane.scrollHeight - 2;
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
      if (overlayTouch(event)) return;
      if (rowSwipe.claimed()) {
        reset();
        return;
      }
      // The end of the article beside the list is not the end of the list.
      if (split.on() && !split.inList(event.target)) return;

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
      if (overlayTouch(event)) return;
      // Back to a list that is already on screen is not somewhere to go.
      if (split.beside()) return;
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

      if (rowSwipe.claimed()) {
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
    // The same distance the others commit at.
    var threshold = 90;

    var tracking = false;
    var startY = 0;
    var startX = 0;
    var distance = 0;

    function control() {
      return document.querySelector(".chrome .reload");
    }

    // Of whichever the touch began in: beside an article the list scrolls by itself,
    // and dragging it down while the article is at its top is ordinary scrolling.
    function atTop(event) {
      if (split.on() && split.inList(event.target)) return split.scroller().scrollTop <= 0;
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
      if (overlayTouch(event)) return;
      if (!atTop(event) || !control()) return;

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

      if (rowSwipe.claimed()) {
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

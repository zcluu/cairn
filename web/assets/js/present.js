/* ==========================================================================
   present.js —— 放映页
   --------------------------------------------------------------------------
   把整份 deck 铺成可翻页的文档流，键盘翻页、总览、讲稿。
   当前页写进 /api/remote，手机端翻页也会通过 SSE 推过来，两边始终一致。
   ========================================================================== */

(function () {
  "use strict";

  var U = RD.util;
  var $ = U.$;
  var esc = U.esc;
  var api = RD.api.req;
  var post = RD.api.post;

  var els = {
    viewer: $("[data-viewer]"),
    name: $("[data-name]"),
    meta: $("[data-meta]"),
    body: $("[data-body]"),
    empty: $("[data-empty]"),
    count: $("[data-count]"),
    prev: $('[data-pager="prev"]'),
    next: $('[data-pager="next"]'),
    progress: $("[data-progress]"),
    cue: $("[data-cue]"),
    notesBar: $("[data-notes-bar]"),
    notesText: $("[data-notes-text]"),
    overview: $("[data-overview-panel]"),
    overviewGrid: $("[data-overview-grid]"),
    overviewTitle: $("[data-overview-title]"),
    toast: $("[data-toast]")
  };

  var state = {
    id: new URLSearchParams(location.search).get("id") || "",
    deck: null,
    slides: [],
    cur: 0,
    notesOn: false,
    overviewBuilt: false
  };

  // 防快速翻页来回跳：唯一来源标识 + 发布串行队列 + 本机静默窗。
  // 移植自 PPTShow：连续翻页只发最后一页；自己发的同步不跟随；
  // 本机刚翻过页时先不跟远端，等手停下来。
  var clientID = "p" + Date.now().toString(36) + Math.random().toString(36).slice(2, 8);
  var pubWant = 0;
  var pubBusy = false;
  var localAt = 0;

  var toastTimer = 0;

  function toast(msg, isErr) {
    if (!els.toast) return;
    els.toast.textContent = msg;
    els.toast.classList.toggle("is-err", !!isErr);
    els.toast.classList.add("is-on");
    window.clearTimeout(toastTimer);
    toastTimer = window.setTimeout(function () {
      els.toast.classList.remove("is-on");
    }, 2000);
  }

  function pad(n) {
    return (n < 10 ? "0" : "") + n;
  }

  /* ------------------------------------------------------------ 加载 */

  function start() {
    if (!state.id) {
      location.replace(RD.href("/decks"));
      return;
    }

    api("/api/decks/" + state.id + "/doc")
      .then(function (d) {
        state.deck = d;
        render(d);
      })
      .catch(function (err) {
        els.empty.hidden = false;
        els.empty.textContent = err.message || "加载失败";
      });
  }

  function render(d) {
    var pages = d.pages || [];
    if (!pages.length) {
      els.empty.hidden = false;
      els.empty.textContent = "这份演示还没有页";
      return;
    }

    document.title = d.name + " · 放映";
    els.name.textContent = d.name;

    els.body.innerHTML = pages.map(function (p, i) {
      return p.html.replace("<section", '<section data-i="' + i + '"');
    }).join("");

    if (d.styles) {
      var tag = document.createElement("style");
      tag.textContent = d.styles;
      document.head.appendChild(tag);
    }

    state.slides = Array.prototype.slice.call(els.body.querySelectorAll(".slide"));
    state.slides.forEach(function (s, i) {
      if (!s.getAttribute("data-i")) s.setAttribute("data-i", String(i));
      if (!s.hasAttribute("data-notes")) return;
    });

    // 讲稿跟着页走，后端已经单独给了 notes 列
    state.notes = pages.map(function (p) { return p.notes || ""; });

    var hidden = state.slides.filter(function (_, i) { return isHidden(i); }).length;
    els.meta.textContent = pages.length + " 页" + (hidden ? " · " + hidden + " 页隐藏" : "");

    els.empty.hidden = true;
    els.body.addEventListener("scroll", checkCue, { passive: true });

    var first = step(-1, 1);
    goto(first < 0 ? 0 : first, { silent: true });
    claimDeck();
    connect();
  }

  /* ------------------------------------------------------------ 隐藏页 */

  // 隐藏页编辑时照常存在，放映翻页时跳过；总览里点它仍可手动跳过去
  function isHidden(i) {
    var s = state.slides[i];
    return !!(s && s.getAttribute("data-hidden"));
  }

  function step(from, dir) {
    for (var i = from + dir; i >= 0 && i < state.slides.length; i += dir) {
      if (!isHidden(i)) return i;
    }
    return -1;
  }

  // 打开就把遥控指到这份 deck，手机端立刻跟过来
  function claimDeck() {
    post("/api/remote", { action: "open", deck_id: state.id, page: state.cur + 1, from: clientID })
      .catch(function () {});
  }

  /* ------------------------------------------------------------ 翻页 */

  // 连续翻页只发最后一次：不排队的话旧请求会乱序到达，服务端最后停在中间页。
  function publish() {
    pubWant = state.cur + 1;
    if (!pubBusy) flushPublish();
  }

  function flushPublish() {
    if (!pubWant) return;
    var page = pubWant;
    pubWant = 0;
    pubBusy = true;
    post("/api/remote", { action: "goto", page: page, from: clientID })
      .then(function () { pubDone(); }, function () { pubDone(); });
  }

  function pubDone() {
    pubBusy = false;
    if (pubWant) flushPublish();
  }

  function goto(i, opts) {
    opts = opts || {};
    var n = state.slides.length;
    if (!n) return;

    state.cur = Math.max(0, Math.min(n - 1, i));
    var slide = state.slides[state.cur];

    state.slides.forEach(function (s, k) {
      s.classList.toggle("is-current", k === state.cur);
    });

    els.body.scrollTop = 0;

    els.count.textContent = (state.cur + 1) + " / " + n;
    els.prev.disabled = step(state.cur, -1) < 0;
    els.next.disabled = step(state.cur, 1) < 0;
    els.progress.style.width = ((state.cur + 1) / n * 100) + "%";

    renderNotes();
    markThumb();
    checkCue();

    if (!opts.silent) {
      localAt = Date.now(); // 本机翻页时刻，SSE 同步时用它开静默窗
      publish();
    }
  }

  function next() {
    var to = step(state.cur, 1);
    if (to >= 0) goto(to);
  }

  function prev() {
    var to = step(state.cur, -1);
    if (to >= 0) goto(to);
  }

  // 一页装不下时给个提示，免得以为下面还有一页
  function checkCue() {
    var s = state.slides[state.cur];
    if (!s) return;
    var over = s.offsetHeight > els.body.clientHeight + 4;
    var atBottom = els.body.scrollTop + els.body.clientHeight >= s.offsetHeight - 8;
    els.cue.classList.toggle("is-visible", over && !atBottom);
  }

  function renderNotes() {
    if (!state.notesOn) return;
    els.notesText.textContent = (state.notes && state.notes[state.cur]) || "";
  }

  /* ------------------------------------------------------------ 总览 */

  function buildOverview() {
    if (state.overviewBuilt) return;
    state.overviewBuilt = true;

    els.overviewGrid.innerHTML = state.slides.map(function (slide, i) {
      var h = slide.querySelector("h1, h2, h3");
      var label = h ? String(h.textContent || "").trim().slice(0, 30) : "";
      var hidden = slide.getAttribute("data-hidden");
      return '<button type="button" class="thumb' + (hidden ? " is-hidden" : "") +
        '" data-thumb="' + i + '">' +
        '<div class="thumb-frame"><div class="thumb-canvas">' + slide.outerHTML + "</div></div>" +
        '<span class="thumb-no">' + pad(i + 1) + "</span>" +
        '<span class="thumb-title">' + esc(label) + (hidden ? " · 隐藏" : "") + "</span></button>";
    }).join("");

    // 缩略图里的 id 会和外层重复，去掉
    Array.prototype.forEach.call(els.overviewGrid.querySelectorAll("[id]"), function (el) {
      el.removeAttribute("id");
    });
  }

  function relayoutThumbs() {
    Array.prototype.forEach.call(els.overviewGrid.querySelectorAll(".thumb-canvas"), function (canvas) {
      var frame = canvas.parentNode;
      var slide = canvas.firstElementChild;
      if (!slide) return;

      var width = frame.clientWidth;
      var height = frame.clientHeight;
      if (!width || !height) return;

      var scale = width / 1280;
      var visual = slide.offsetHeight * scale;
      var offset = visual < height ? Math.round((height - visual) / 2) : 0;
      canvas.style.transform = "translateY(" + offset + "px) scale(" + scale + ")";
    });
  }

  function openOverview() {
    els.overview.hidden = false;
    buildOverview();
    relayoutThumbs();
    markThumb();
    var cur = els.overviewGrid.querySelector(".thumb.is-current");
    if (cur && cur.scrollIntoView) cur.scrollIntoView({ block: "nearest" });
  }

  function closeOverview() {
    els.overview.hidden = true;
  }

  function markThumb() {
    Array.prototype.forEach.call(els.overviewGrid.querySelectorAll(".thumb"), function (el) {
      el.classList.toggle("is-current", Number(el.getAttribute("data-thumb")) === state.cur);
    });
  }

  /* ------------------------------------------------------------ 同步 */

  function connect() {
    if (typeof EventSource === "undefined") return;

    RD.api.init().then(function () {
      var es = new EventSource(RD.api.file("/api/events/stream"));
      es.addEventListener("change", function () {
        api("/api/remote").then(function (r) {
          if (!r || r.deck_id !== state.id) return;
          if (r.page - 1 === state.cur) return;
          // 自己刚推上去的页：忽略，别被自己的旧响应拉回去。
          if (r.from && r.from === clientID) return;
          // 本机刚翻过页：先不跟远端，等手停下来再同步（不推进页码，稍后还会收到）
          if (Date.now() - localAt < 500) return;
          goto(r.page - 1, { silent: true });
        }).catch(function () {});
      });
      es.onerror = function () {
        es.close();
        window.setTimeout(connect, 3000);
      };
    });
  }

  /* ------------------------------------------------------------ 事件 */

  els.prev.addEventListener("click", prev);
  els.next.addEventListener("click", next);

  els.count.addEventListener("click", function () {
    if (els.count.querySelector("input")) return;

    var n = state.slides.length;
    els.count.textContent = "";
    var inp = document.createElement("input");
    inp.className = "jump-input";
    inp.type = "number";
    inp.min = "1";
    inp.max = String(n);
    inp.value = String(state.cur + 1);
    els.count.appendChild(inp);
    inp.focus();
    inp.select();

    function done(ok) {
      var v = parseInt(inp.value, 10);
      els.count.textContent = (state.cur + 1) + " / " + n;
      if (ok && !isNaN(v)) goto(v - 1);
    }

    inp.addEventListener("keydown", function (e) {
      if (e.key === "Enter") { e.preventDefault(); done(true); }
      if (e.key === "Escape") { e.preventDefault(); done(false); }
    });
    inp.addEventListener("blur", function () { done(true); });
  });

  $("[data-overview]").addEventListener("click", openOverview);
  $("[data-overview-close]").addEventListener("click", closeOverview);

  els.overview.addEventListener("click", function (e) {
    if (e.target === els.overview) closeOverview();
  });

  els.overviewGrid.addEventListener("click", function (e) {
    var t = e.target.closest ? e.target.closest("[data-thumb]") : null;
    if (!t) return;
    goto(Number(t.getAttribute("data-thumb")));
    closeOverview();
  });

  $("[data-notes-toggle]").addEventListener("click", function () {
    state.notesOn = !state.notesOn;
    els.notesBar.hidden = !state.notesOn;
    this.classList.toggle("is-on", state.notesOn);
    renderNotes();
  });

  $("[data-full]").addEventListener("click", function () {
    // 桌面壳里没有 Fullscreen API，走窗口自己的全屏
    if (window.__TAURI__ && window.__TAURI__.window) {
      var win = window.__TAURI__.window.getCurrentWindow();
      win.isFullscreen().then(function (on) {
        return win.setFullscreen(!on);
      }).catch(function () {});
      return;
    }
    if (document.fullscreenElement) {
      document.exitFullscreen();
    } else if (document.documentElement.requestFullscreen) {
      document.documentElement.requestFullscreen();
    }
  });

  $("[data-exit]").addEventListener("click", function (e) {
    if (document.referrer && document.referrer.indexOf(location.origin) === 0) {
      e.preventDefault();
      history.back();
    }
  });

  window.addEventListener("resize", relayoutThumbs);

  document.addEventListener("keydown", function (e) {
    if (e.target && /input|textarea|select/i.test(e.target.tagName)) return;

    var key = e.key;
    var n = state.slides.length;

    if (key === "ArrowRight" || key === "ArrowDown" || key === "PageDown" || key === " ") {
      e.preventDefault();
      next();
    } else if (key === "ArrowLeft" || key === "ArrowUp" || key === "PageUp") {
      e.preventDefault();
      prev();
    } else if (key === "Home") {
      e.preventDefault();
      var first = step(-1, 1);
      goto(first < 0 ? 0 : first);
    } else if (key === "End") {
      e.preventDefault();
      var last = step(n, -1);
      goto(last < 0 ? n - 1 : last);
    } else if (key === "o" || key === "O") {
      e.preventDefault();
      els.overview.hidden ? openOverview() : closeOverview();
    } else if (key === "n" || key === "N") {
      e.preventDefault();
      $("[data-notes-toggle]").click();
    } else if (key === "f" || key === "F") {
      e.preventDefault();
      $("[data-full]").click();
    } else if (key === "Escape") {
      if (!els.overview.hidden) closeOverview();
      else if (state.notesOn) $("[data-notes-toggle]").click();
    }
  });

  start();
})();

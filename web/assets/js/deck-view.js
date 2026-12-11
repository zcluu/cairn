/* ==========================================================================
   deck-view.js —— 放映页(present) 与分享页(share) 共用的视图内核
   --------------------------------------------------------------------------
   共用：DOM 取值、隐藏页过滤、铺页、翻页、总览缩略图、跳页输入、键盘导航。
   各自独有：present 的远端同步/讲稿/心跳，share 的密钥门禁。
   本文件不依赖 RD.util / RD.api，share 页可以单独引入。
   ========================================================================== */

(function () {
  "use strict";
  window.RD = window.RD || {};

  function esc(s) {
    return String(s == null ? "" : s).replace(/[&<>"]/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c];
    });
  }

  function pad(n) {
    return (n < 10 ? "0" : "") + n;
  }

  // 只看 section 起始标签上的 data-hidden，正文里出现同样的字不算
  function pageHidden(html) {
    var end = html.indexOf(">");
    return end > 0 && html.slice(0, end).indexOf("data-hidden") >= 0;
  }

  function plainFullscreen() {
    if (document.fullscreenElement) {
      document.exitFullscreen();
    } else if (document.documentElement.requestFullscreen) {
      document.documentElement.requestFullscreen();
    }
  }

  function elements($) {
    return {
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
      overview: $("[data-overview-panel]"),
      overviewGrid: $("[data-overview-grid]")
    };
  }

  /* cfg:
       onGoto(cur, opts)  翻页后回调（present 用来发远端同步）
       notes              是否渲染讲稿
       fullscreen         自定义全屏实现（present 要兼容 Tauri）
  */
  function create(els, cfg) {
    cfg = cfg || {};
    var state = {
      slides: [],
      cur: 0,
      notes: [],
      notesOn: false,
      overviewBuilt: false
    };

    function renderNotes() {
      if (!cfg.notes || !state.notesOn) return;
      els.notesText.textContent = state.notes[state.cur] || "";
    }

    function toggleNotes() {
      state.notesOn = !state.notesOn;
      els.notesBar.hidden = !state.notesOn;
      renderNotes();
      return state.notesOn;
    }

    function checkCue() {
      var s = state.slides[state.cur];
      if (!s) return;
      var over = s.offsetHeight > els.body.clientHeight + 4;
      var atBottom = els.body.scrollTop + els.body.clientHeight >= s.offsetHeight - 8;
      els.cue.classList.toggle("is-visible", over && !atBottom);
    }

    function markThumb() {
      Array.prototype.forEach.call(els.overviewGrid.querySelectorAll(".thumb"), function (el) {
        el.classList.toggle("is-current", Number(el.getAttribute("data-thumb")) === state.cur);
      });
    }

    function goto(i, opts) {
      opts = opts || {};
      var n = state.slides.length;
      if (!n) return;
      state.cur = Math.max(0, Math.min(n - 1, i));
      state.slides.forEach(function (s, k) {
        s.classList.toggle("is-current", k === state.cur);
      });
      els.body.scrollTop = 0;
      els.count.textContent = (state.cur + 1) + " / " + n;
      els.prev.disabled = state.cur === 0;
      els.next.disabled = state.cur === n - 1;
      els.progress.style.width = ((state.cur + 1) / n * 100) + "%";
      renderNotes();
      markThumb();
      checkCue();
      if (cfg.onGoto) cfg.onGoto(state.cur, opts);
    }

    function next() {
      if (state.cur >= state.slides.length - 1) return;
      goto(state.cur + 1);
    }

    function prev() {
      if (state.cur <= 0) return;
      goto(state.cur - 1);
    }

    function buildOverview() {
      if (state.overviewBuilt) return;
      state.overviewBuilt = true;
      els.overviewGrid.innerHTML = state.slides.map(function (slide, i) {
        var h = slide.querySelector("h1, h2, h3");
        var label = h ? String(h.textContent || "").trim().slice(0, 30) : "";
        return '<button type="button" class="thumb" data-thumb="' + i + '">' +
          '<div class="thumb-frame"><div class="thumb-canvas">' + slide.outerHTML + "</div></div>" +
          '<span class="thumb-no">' + pad(i + 1) + "</span>" +
          '<span class="thumb-title">' + esc(label) + "</span></button>";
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

    function toggleOverview() {
      if (els.overview.hidden) openOverview();
      else closeOverview();
    }

    function toggleFullscreen() {
      if (cfg.fullscreen) cfg.fullscreen();
      else plainFullscreen();
    }

    /* 把 doc 铺进 DOM；返回可见页，空则返回 [] */
    function load(doc) {
      var pages = (doc.pages || []).filter(function (p) { return !pageHidden(p.html); });
      if (!pages.length) return [];

      document.title = doc.name + " · 放映";
      els.name.textContent = doc.name;
      els.meta.textContent = pages.length + " 页";
      els.body.innerHTML = pages.map(function (p, i) {
        return p.html.replace("<section", '<section data-i="' + i + '"');
      }).join("");

      if (doc.styles) {
        var tag = document.createElement("style");
        tag.textContent = doc.styles;
        document.head.appendChild(tag);
      }

      state.slides = Array.prototype.slice.call(els.body.querySelectorAll(".slide"));
      state.slides.forEach(function (s, i) {
        if (!s.getAttribute("data-i")) s.setAttribute("data-i", String(i));
      });
      state.notes = pages.map(function (p) { return p.notes || ""; });
      state.overviewBuilt = false;
      els.body.addEventListener("scroll", checkCue, { passive: true });
      return pages;
    }

    /* 页码输入、总览按钮、全屏、缩放：两边完全一致 */
    function bind($) {
      if (els.prev) els.prev.addEventListener("click", prev);
      if (els.next) els.next.addEventListener("click", next);

      if (els.count) {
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
      }

      var ovBtn = $("[data-overview]");
      var ovClose = $("[data-overview-close]");
      if (ovBtn) ovBtn.addEventListener("click", openOverview);
      if (ovClose) ovClose.addEventListener("click", closeOverview);
      if (els.overview) {
        els.overview.addEventListener("click", function (e) {
          if (e.target === els.overview) closeOverview();
        });
      }
      if (els.overviewGrid) {
        els.overviewGrid.addEventListener("click", function (e) {
          var t = e.target.closest ? e.target.closest("[data-thumb]") : null;
          if (!t) return;
          goto(Number(t.getAttribute("data-thumb")));
          closeOverview();
        });
      }

      var fullBtn = $("[data-full]");
      if (fullBtn) fullBtn.addEventListener("click", toggleFullscreen);
      window.addEventListener("resize", relayoutThumbs);
    }

    /* 键盘翻页。present 带讲稿键；share 由调用方先判 gate。 */
    function keyNav(e, opts) {
      if (e.target && /input|textarea|select/i.test(e.target.tagName)) return;
      opts = opts || {};
      var key = e.key, n = state.slides.length;
      if (key === "ArrowRight" || key === "ArrowDown" || key === "PageDown" || key === " ") {
        e.preventDefault();
        next();
      } else if (key === "ArrowLeft" || key === "ArrowUp" || key === "PageUp") {
        e.preventDefault();
        prev();
      } else if (key === "Home") {
        e.preventDefault();
        goto(0);
      } else if (key === "End") {
        e.preventDefault();
        goto(n - 1);
      } else if (key === "o" || key === "O") {
        e.preventDefault();
        toggleOverview();
      } else if (opts.notes && (key === "n" || key === "N")) {
        e.preventDefault();
        toggleNotes();
      } else if (key === "f" || key === "F") {
        e.preventDefault();
        toggleFullscreen();
      } else if (key === "Escape") {
        if (!els.overview.hidden) closeOverview();
        else if (opts.notes && state.notesOn) toggleNotes();
      }
    }

    return {
      state: state,
      els: els,
      load: load,
      goto: goto,
      next: next,
      prev: prev,
      checkCue: checkCue,
      renderNotes: renderNotes,
      toggleNotes: toggleNotes,
      markThumb: markThumb,
      openOverview: openOverview,
      closeOverview: closeOverview,
      relayoutThumbs: relayoutThumbs,
      toggleFullscreen: toggleFullscreen,
      bind: bind,
      keyNav: keyNav
    };
  }

  RD.deckView = {
    esc: esc,
    pad: pad,
    pageHidden: pageHidden,
    plainFullscreen: plainFullscreen,
    elements: elements,
    create: create
  };
})();

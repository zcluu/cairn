/* ==========================================================================
   share.js —— 公开分享页
   --------------------------------------------------------------------------
   链接形如 /share/<deck>?key=123456。
   没带密钥就先显示输入框；密钥通过后只渲染放映本身：
   没有遥控、没有讲稿、不写 /api/remote，也不会把这份 deck 标成「演示中」。
   ========================================================================== */

(function () {
  "use strict";

  var $ = function (sel) { return document.querySelector(sel); };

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
    overview: $("[data-overview-panel]"),
    overviewGrid: $("[data-overview-grid]"),
    gate: $("[data-gate]"),
    card: $(".share-card"),
    form: $("[data-form]"),
    title: $("[data-gate-title]"),
    sub: $("[data-gate-sub]"),
    input: $("[data-key]"),
    submit: $("[data-submit]"),
    err: $("[data-err]")
  };

  var deckID = (location.pathname.split("/").filter(Boolean)[1] || "");
  var state = {
    deck: null,
    slides: [],
    cur: 0,
    overviewBuilt: false
  };

  function esc(s) {
    return String(s == null ? "" : s).replace(/[&<>"]/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c];
    });
  }

  function pad(n) {
    return (n < 10 ? "0" : "") + n;
  }

  /* ------------------------------------------------------------ 密钥 */

  function storageKey() {
    return "cairn-share-" + deckID;
  }

  function storedKey() {
    try { return sessionStorage.getItem(storageKey()) || ""; } catch (e) { return ""; }
  }

  function saveKey(key) {
    try { sessionStorage.setItem(storageKey(), key); } catch (e) {}
  }

  function clearKey() {
    try { sessionStorage.removeItem(storageKey()); } catch (e) {}
  }

  function gateError(msg) {
    els.err.textContent = msg || "";
    if (!msg) return;
    els.input.classList.remove("is-err");
    // 重新触发动画
    void els.input.offsetWidth;
    els.input.classList.add("is-err");
    els.input.focus();
    els.input.select();
  }

  function showGate(msg, locked) {
    els.gate.hidden = false;
    els.viewer.hidden = true;
    els.card.classList.toggle("is-locked", !!locked);
    els.input.disabled = !!locked;
    els.submit.disabled = !!locked;
    els.submit.textContent = "打开";
    els.title.textContent = locked ? "无法打开分享" : "输入分享密钥";
    els.sub.textContent = locked
      ? "请联系分享者重新生成链接"
      : "这份演示需要 6 位密钥才能打开";
    els.err.textContent = msg || "";
    if (!locked) {
      els.input.focus();
      els.input.select();
    }
  }

  function load(key) {
    els.card.classList.remove("is-locked");
    els.submit.disabled = true;
    els.submit.textContent = "打开中…";
    els.err.textContent = "";

    fetch("/api/share/" + encodeURIComponent(deckID) + "/doc?key=" + encodeURIComponent(key), {
      credentials: "omit",
      cache: "no-store",
      headers: { Accept: "application/json" }
    }).then(function (res) {
      return res.json().catch(function () { return null; }).then(function (data) {
        if (res.ok && data) return data;
        var err = new Error((data && data.error) || "加载失败（" + res.status + "）");
        err.status = res.status;
        throw err;
      });
    }).then(function (doc) {
      saveKey(key);
      // 密钥用完就从地址栏擦掉，避免被历史记录/截图带走；刷新靠 sessionStorage
      try {
        if (new URLSearchParams(location.search).get("key")) {
          history.replaceState(null, "", location.pathname);
        }
      } catch (e) {}
      render(doc);
    }).catch(function (err) {
      els.submit.disabled = false;
      els.submit.textContent = "打开";
      if (err.status === 410) {
        clearKey();
        return showGate("分享已过期", true);
      }
      if (err.status === 404) {
        clearKey();
        return showGate("分享不存在或已关闭", true);
      }
      if (err.status === 429) {
        return showGate("尝试次数过多，请稍后再试", true);
      }
      if (err.status === 401) {
        clearKey();
        return showGate(key ? "密钥不对，请重新输入" : "请输入分享密钥", false);
      }
      showGate(err.message || "加载失败", false);
    });
  }

  /* ------------------------------------------------------------ 渲染 */

  function pageHidden(html) {
    var end = html.indexOf(">");
    return end > 0 && html.slice(0, end).indexOf("data-hidden") >= 0;
  }

  function render(d) {
    // 服务端已经过滤过隐藏页，这里再兜一层，防止缓存或旧数据带进来
    var pages = (d.pages || []).filter(function (p) { return !pageHidden(p.html); });
    if (!pages.length) {
      els.gate.hidden = true;
      els.viewer.hidden = false;
      els.empty.hidden = false;
      els.empty.textContent = "这份演示还没有可放映的页";
      return;
    }

    document.title = d.name + " · 放映";
    els.name.textContent = d.name;
    els.meta.textContent = pages.length + " 页";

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
    });

    els.gate.hidden = true;
    els.viewer.hidden = false;
    els.empty.hidden = true;
    els.body.addEventListener("scroll", checkCue, { passive: true });

    goto(0, { silent: true });
  }

  /* ------------------------------------------------------------ 翻页 */

  function goto(i) {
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

    markThumb();
    checkCue();
  }

  function next() {
    if (state.cur >= state.slides.length - 1) return;
    goto(state.cur + 1);
  }

  function prev() {
    if (state.cur <= 0) return;
    goto(state.cur - 1);
  }

  function checkCue() {
    var s = state.slides[state.cur];
    if (!s) return;
    var over = s.offsetHeight > els.body.clientHeight + 4;
    var atBottom = els.body.scrollTop + els.body.clientHeight >= s.offsetHeight - 8;
    els.cue.classList.toggle("is-visible", over && !atBottom);
  }

  /* ------------------------------------------------------------ 总览 */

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

  /* ------------------------------------------------------------ 事件 */

  els.form.addEventListener("submit", function (e) {
    e.preventDefault();
    var v = (els.input.value || "").replace(/\D/g, "").slice(0, 6);
    els.input.value = v;
    if (v.length !== 6) {
      gateError("请输入 6 位数字密钥");
      return;
    }
    load(v);
  });

  els.input.addEventListener("input", function () {
    this.value = (this.value || "").replace(/\D/g, "").slice(0, 6);
    this.classList.remove("is-err");
    els.err.textContent = "";
  });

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

  $("[data-full]").addEventListener("click", function () {
    if (document.fullscreenElement) {
      document.exitFullscreen();
    } else if (document.documentElement.requestFullscreen) {
      document.documentElement.requestFullscreen();
    }
  });

  window.addEventListener("resize", relayoutThumbs);

  document.addEventListener("keydown", function (e) {
    if (e.target && /input|textarea|select/i.test(e.target.tagName)) return;
    if (els.viewer.hidden) return;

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
      goto(0);
    } else if (key === "End") {
      e.preventDefault();
      goto(n - 1);
    } else if (key === "o" || key === "O") {
      e.preventDefault();
      els.overview.hidden ? openOverview() : closeOverview();
    } else if (key === "f" || key === "F") {
      e.preventDefault();
      $("[data-full]").click();
    } else if (key === "Escape") {
      if (!els.overview.hidden) closeOverview();
    }
  });

  /* ------------------------------------------------------------ 启动 */

  if (!deckID) {
    showGate("分享链接不完整", true);
    return;
  }

  var q = "";
  try { q = new URLSearchParams(location.search).get("key") || ""; } catch (e) {}
  var initial = q.trim() || storedKey();
  if (initial) {
    load(initial);
  } else {
    showGate("", false);
  }
})();

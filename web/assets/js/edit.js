/* ==========================================================================
   edit.js —— 页编辑器
   --------------------------------------------------------------------------
   一页一个 <section class="slide">，页面在 iframe 里渲染，
   直接点文字就能改；改完把 section 的 outerHTML 收回来，整份存盘。
   编辑逻辑与外壳解耦，换皮不用动这里。
   ========================================================================== */

(function () {
  "use strict";

  var U = RD.util;
  var $ = U.$;
  var $$ = U.$$;
  var esc = U.esc;
  var api = RD.api.req;
  var post = RD.api.post;

  /* ------------------------------------------------------------ toast */

  var toastEl = $("[data-toast]");
  var toastTimer = 0;

  function toast(msg, isErr) {
    if (!toastEl) return;
    toastEl.textContent = msg;
    toastEl.classList.toggle("is-err", !!isErr);
    toastEl.classList.add("is-on");
    window.clearTimeout(toastTimer);
    toastTimer = window.setTimeout(function () {
      toastEl.classList.remove("is-on");
    }, 2200);
  }

  var els = {
    title: $("[data-title]"),
    date: $("[data-date]"),
    state: $("[data-state]"),
    count: $("[data-count]"),
    list: $("[data-list]"),
    frame: $("[data-frame]"),
    canvas: $("[data-canvas]"),
    tools: $("[data-tools]"),
    prop: $("[data-prop]"),
    propLabel: $("[data-prop-label]"),
    size: $("[data-size]"),
    bold: $("[data-bold]"),
    struct: $("[data-struct]"),
    structLabel: $("[data-struct-label]"),
    structActs: $("[data-struct-acts]"),
    notes: $("[data-notes]"),
    hide: $('[data-act="hide"]'),
    styles: $("[data-styles]"),
    styleSec: $("[data-style-sec]"),
    preview: $("[data-preview]"),
    image: $("[data-image]"),
    outline: $("[data-outline]"),
    skModal: $("[data-sk-modal]"),
    skGrid: $("[data-sk-grid]")
  };

  var state = {
    id: "",
    title: "",
    date: "",
    note: "",
    styles: "",
    slides: [],
    cur: 0,
    dirty: false,
    ready: false,
    rail: "list"
  };

  var fdoc = null;
  var sec = null;
  var target = null;
  var savedRange = null;
  var hover = null;
  var toolsBlock = null;
  var hideTimer = 0;
  var growTimer = 0;
  var snapTimer = 0;

  var hist = [];
  var hIdx = -1;

  state.id = new URLSearchParams(location.search).get("id") || "";

  /* ------------------------------------------------------------ 工具 */

  function pad(n) {
    return (n < 10 ? "0" : "") + n;
  }

  function today() {
    return new Intl.DateTimeFormat("en-CA", {
      timeZone: "Asia/Shanghai",
      year: "numeric",
      month: "2-digit",
      day: "2-digit"
    }).format(new Date());
  }

  function parseSection(html) {
    var box = document.createElement("div");
    box.innerHTML = html;
    var el = box.firstElementChild;
    return el && el.tagName === "SECTION" ? el : null;
  }

  function slideTitle(html) {
    var el = parseSection(html);
    if (!el) return "空白页";

    var head = el.querySelector("h1, h2, h3");
    var text = head ? head.textContent : el.textContent;
    text = String(text || "").replace(/\s+/g, " ").trim();

    if (text.length > 24) text = text.slice(0, 24) + "…";
    return text || "空白页";
  }

  function layoutTag(html) {
    if (/class="[^"]*\bsplit\b/.test(html)) return "分栏";
    if (/class="[^"]*\btable\b/.test(html)) return "表格";
    if (/class="[^"]*\bsteps\b/.test(html)) return "步骤";
    if (/class="[^"]*\btimeline\b/.test(html)) return "时间线";
    if (/class="[^"]*\bmetric\b/.test(html)) return "指标";
    if (/<img\b/i.test(html)) return "图片";
    if (/class="[^"]*\bcard\b/.test(html)) return "卡片";
    if (/class="[^"]*\bquote\b/.test(html)) return "引用";
    if (/class="[^"]*\bcode\b/.test(html)) return "代码";
    return "文本";
  }

  function sectionNotes(html) {
    var el = parseSection(html);
    return el ? el.getAttribute("data-notes") || "" : "";
  }

  // 隐藏标记直接挂在 section 上，跟讲稿一样不用另存一份状态
  function slideHidden(html) {
    var el = parseSection(html);
    return !!(el && el.getAttribute("data-hidden"));
  }

  // 讲稿存在 notes 列里，但编辑器内部统一走 section 的 data-notes 属性，
  // 这样复制 / 拖拽 / 撤销都不用额外同步一份数组。
  function withNotes(html, notes) {
    var el = parseSection(html);
    if (!el) return html;
    if (notes) el.setAttribute("data-notes", notes);
    else el.removeAttribute("data-notes");
    return el.outerHTML;
  }

  /* ------------------------------------------------------------ 加载 */

  function start() {
    load();
  }

  function load() {
    if (!state.id) {
      seed();
      return Promise.resolve();
    }

    return api("/api/decks/" + state.id + "/doc")
      .then(function (d) {
        state.title = d.name || "";
        state.date = d.date || "";
        state.note = d.note || "";
        state.styles = d.styles || "";
        state.slides = (d.pages || []).map(function (p) { return withNotes(p.html, p.notes); });
        state.cur = 0;

        els.title.value = state.title;
        els.date.value = state.date;
        els.preview.href = "/present?id=" + state.id;
        els.preview.hidden = false;

        if (state.styles) {
          els.styles.value = state.styles;
          els.styleSec.hidden = false;
        }

        state.ready = true;
        hist = [];
        hIdx = -1;
        pushHist(true);

        renderRail();
        openSlide(0);
        setDirty(false);
      })
      .catch(function (err) {
        toast(err.message || "加载失败", true);
      });
  }

  function seed() {
    state.title = "未命名演示文稿";
    state.date = today();
    state.slides = [
      '<section class="slide">\n<h1>标题</h1>\n<p>正文。</p>\n</section>'
    ];
    state.cur = 0;
    state.ready = true;

    els.title.value = state.title;
    els.date.value = state.date;
    els.preview.hidden = true;

    hist = [];
    hIdx = -1;
    pushHist(true);

    renderRail();
    openSlide(0);
    setDirty(false);
    showSkeletons();
  }

  /* ------------------------------------------------------------ 画布 */

  var EDIT_CSS = [
    "html{overflow:hidden}",
    "html,body{margin:0;padding:0;background:var(--surface)}",
    "body{font-family:var(--sans);font-size:15px;line-height:1.72;color:var(--body)}",
    ".slide{max-width:none;margin:0;padding:44px 56px 60px;min-height:520px;outline:none}",
    ".slide:focus{outline:none}",
    "a{cursor:default}",
    "::selection{background:rgba(59,91,219,.16)}",
    "[data-blk-hover]{outline:1px dashed rgba(59,91,219,.5);outline-offset:8px;border-radius:2px}"
  ].join("");

  function frameDoc(html) {
    var theme = document.documentElement.dataset.theme || "default";
    var custom = String(state.styles || "").replace(/<\/style/gi, "<\\/style");

    return "<!DOCTYPE html><html lang=\"zh-CN\" data-theme=\"" + theme + "\"><head>" +
      "<meta charset=\"utf-8\">" +
      "<link rel=\"stylesheet\" href=\"/assets/css/tokens.css\">" +
      "<link rel=\"stylesheet\" href=\"/assets/css/deck.css\">" +
      "<style id=\"deck-custom\">" + custom + "</style>" +
      "<style>" + EDIT_CSS + "</style>" +
      "</head><body>" + html + "</body></html>";
  }

  function openSlide(i, noSync) {
    if (!noSync && sec && state.ready) state.slides[state.cur] = serialize(sec);

    state.cur = Math.max(0, Math.min(state.slides.length - 1, i));
    writeFrame(state.slides[state.cur]);

    els.notes.value = sectionNotes(state.slides[state.cur] || "");
    renderRail();
    updateHideBtn();
    els.canvas.scrollTop = 0;
  }

  function writeFrame(html) {
    var doc = els.frame.contentDocument;
    doc.open();
    doc.write(frameDoc(html));
    doc.close();

    fdoc = doc;
    sec = doc.querySelector(".slide") || doc.body;
    sec.setAttribute("contenteditable", "true");
    sec.setAttribute("spellcheck", "false");
    clearTarget();

    bindFrame();
    growSoon();
  }

  function bindFrame() {
    fdoc.addEventListener("input", onInput);
    fdoc.addEventListener("keydown", onKey);
    fdoc.addEventListener("paste", onPaste);
    fdoc.addEventListener("dragover", function (e) { e.preventDefault(); });
    fdoc.addEventListener("drop", onDrop);
    fdoc.addEventListener("mouseover", onHover);
    fdoc.addEventListener("selectionchange", function () {
      if (!fdoc.hasFocus()) return;
      var sel = fdoc.getSelection();
      var node = sel && sel.anchorNode;
      updateTarget(node && (node.nodeType === 1 ? node : node.parentElement), sel);
    });
    fdoc.addEventListener("click", function (e) {
      updateTarget(e.target, fdoc.getSelection());
      var a = e.target.closest ? e.target.closest("a") : null;
      if (a) e.preventDefault();
    });
    fdoc.addEventListener("load", growSoon, true);
  }

  function grow() {
    if (!fdoc || !fdoc.documentElement) return;

    var h = Math.max(
      fdoc.documentElement.scrollHeight,
      fdoc.body ? fdoc.body.scrollHeight : 0
    );

    els.frame.style.height = (Math.max(520, h) + 2) + "px";
  }

  function growSoon() {
    window.clearTimeout(growTimer);
    growTimer = window.setTimeout(grow, 40);
  }

  function serialize(el) {
    var copy = el.cloneNode(true);
    copy.removeAttribute("contenteditable");
    copy.removeAttribute("spellcheck");
    copy.removeAttribute("data-blk-hover");
    Array.prototype.forEach.call(copy.querySelectorAll("[data-blk-hover]"), function (n) {
      n.removeAttribute("data-blk-hover");
    });
    return copy.outerHTML;
  }

  function sync() {
    if (!sec) return;
    state.slides[state.cur] = serialize(sec);
  }

  /* ------------------------------------------------------------ 改动 */

  function onInput() {
    sync();
    markDirty();
    scheduleSnap();
    growSoon();
    updateRailTitle();
  }

  function markDirty() {
    if (!state.dirty) setDirty(true);
  }

  function setDirty(v) {
    state.dirty = v;
    els.state.textContent = v ? "未保存" : "已保存";
    els.state.classList.toggle("is-dirty", v);
  }

  /* ------------------------------------------------------------ 历史 */

  function scheduleSnap() {
    window.clearTimeout(snapTimer);
    snapTimer = window.setTimeout(function () { pushHist(false); }, 700);
  }

  function pushHist(force) {
    var body = JSON.stringify(state.slides);

    if (!force && hIdx >= 0 && hist[hIdx] && hist[hIdx].body === body) return;

    hist = hist.slice(0, hIdx + 1);
    hist.push({ body: body, cur: state.cur });
    if (hist.length > 60) hist.shift();
    hIdx = hist.length - 1;
    updateUndo();
  }

  function updateUndo() {
    var u = $('[data-act="undo"]');
    var r = $('[data-act="redo"]');
    if (u) u.disabled = hIdx <= 0;
    if (r) r.disabled = hIdx >= hist.length - 1;
  }

  function applySnap() {
    var snap = hist[hIdx];
    if (!snap) return;

    sec = null;
    state.slides = JSON.parse(snap.body);
    state.cur = Math.min(snap.cur, state.slides.length - 1);

    openSlide(state.cur);
    markDirty();
  }

  function undo() {
    if (hIdx <= 0) return;
    hIdx--;
    applySnap();
    updateUndo();
  }

  function redo() {
    if (hIdx >= hist.length - 1) return;
    hIdx++;
    applySnap();
    updateUndo();
  }

  /* ------------------------------------------------------------ 页列表 */

  function renderRail() {
    els.count.textContent = state.slides.length;

    els.list.innerHTML = state.slides.map(function (html, i) {
      var hidden = slideHidden(html);
      return '<button type="button" class="sl-item' + (i === state.cur ? " is-on" : "") +
        (hidden ? " is-hidden" : "") +
        '" data-i="' + i + '" draggable="true">' +
        '<span class="sl-no">' + pad(i + 1) + "</span>" +
        '<span class="sl-main">' +
        '<span class="sl-title">' + esc(slideTitle(html)) + "</span>" +
        '<span class="sl-tag">' + esc(layoutTag(html)) + (hidden ? " · 已隐藏" : "") + "</span>" +
        "</span></button>";
    }).join("");

    renderOutline();
  }

  // 大纲：每页的标题层级 + 字数，扫一眼就能看出结构
  function renderOutline() {
    els.outline.innerHTML = state.slides.map(function (html, i) {
      var el = parseSection(html);
      var heads = el ? Array.prototype.slice.call(el.querySelectorAll("h1, h2, h3, h4")) : [];
      var notes = el ? el.getAttribute("data-notes") || "" : "";
      var text = el ? String(el.textContent || "").replace(/\s+/g, " ").trim() : "";
      var hidden = slideHidden(html);
      var rows = heads.slice(0, 4).map(function (h) {
        var t = String(h.textContent || "").trim();
        if (!t) return "";
        return '<span class="ol-h ol-' + h.tagName.toLowerCase() + '">' + esc(t) + "</span>";
      }).join("");

      if (!rows) rows = '<span class="ol-h ol-empty">空白页</span>';

      return '<button type="button" class="ol-item' + (i === state.cur ? " is-on" : "") +
        (hidden ? " is-hidden" : "") +
        '" data-i="' + i + '">' +
        '<span class="ol-no">' + pad(i + 1) + "</span>" +
        '<span class="ol-body">' + rows +
        '<span class="ol-meta">' + text.length + " 字" +
        (notes ? " · 有讲稿" : "") + (hidden ? " · 已隐藏" : "") + "</span>" +
        "</span></button>";
    }).join("");
  }

  function updateRailTitle() {
    var item = els.list.querySelector('[data-i="' + state.cur + '"]');
    if (!item) return;

    var html = state.slides[state.cur] || "";
    item.querySelector(".sl-title").textContent = slideTitle(html);
    item.querySelector(".sl-tag").textContent =
      layoutTag(html) + (slideHidden(html) ? " · 已隐藏" : "");
  }

  function addSlide() {
    sync();
    state.slides.splice(state.cur + 1, 0,
      '<section class="slide">\n<h2>新的一页</h2>\n<p>正文。</p>\n</section>');
    openSlide(state.cur + 1, true);
    markDirty();
    pushHist(true);
    focusEnd(sec);
  }

  function dupSlide() {
    sync();
    state.slides.splice(state.cur + 1, 0, state.slides[state.cur]);
    openSlide(state.cur + 1, true);
    markDirty();
    pushHist(true);
  }

  function delSlide() {
    if (state.slides.length <= 1) {
      toast("至少保留一页", true);
      return;
    }
    state.slides.splice(state.cur, 1);
    sec = null;
    openSlide(Math.min(state.cur, state.slides.length - 1), true);
    markDirty();
    pushHist(true);
  }

  // 隐藏只影响放映：编辑时照常显示，放映翻页会跳过
  function toggleHide() {
    if (!sec) return;

    if (sec.getAttribute("data-hidden")) sec.removeAttribute("data-hidden");
    else sec.setAttribute("data-hidden", "1");

    sync();
    markDirty();
    pushHist(true);
    renderRail();
    updateHideBtn();
  }

  function updateHideBtn() {
    if (!els.hide) return;
    var on = !!(sec && sec.getAttribute("data-hidden"));
    els.hide.textContent = on ? "取消隐藏" : "隐藏本页";
    els.hide.classList.toggle("is-on", on);
  }

  function moveSlide(dir) {
    var to = state.cur + dir;
    if (to < 0 || to >= state.slides.length) return;

    sync();
    var cur = state.slides[state.cur];
    state.slides[state.cur] = state.slides[to];
    state.slides[to] = cur;

    sec = null;
    openSlide(to, true);
    markDirty();
    pushHist(true);
  }

  /* ------------------------------------------------------------ 拖拽排序 */

  var dragFrom = -1;

  function clearDrop() {
    Array.prototype.forEach.call(
      els.list.querySelectorAll(".is-drop-before, .is-drop-after"),
      function (el) { el.classList.remove("is-drop-before", "is-drop-after"); }
    );
  }

  function reorder(from, to) {
    if (from === to || from === to - 1) return;

    sync();
    var moved = state.slides.splice(from, 1)[0];
    if (to > from) to--;
    state.slides.splice(to, 0, moved);

    sec = null;
    openSlide(to, true);
    markDirty();
    pushHist(true);
  }

  /* ------------------------------------------------------------ 骨架 */

  var skList = [];

  function showSkeletons() {
    els.skModal.hidden = false;

    api("/api/deck-skeletons").then(function (d) {
      skList = d.skeletons || [];
      els.skGrid.innerHTML = skList.map(function (sk, i) {
        return '<button type="button" class="sk-item" data-sk="' + i + '">' +
          "<b>" + esc(sk.name) + "</b>" +
          "<span>" + esc(sk.desc) + "</span>" +
          "<i>" + sk.pages.length + " 页</i></button>";
      }).join("");
    }).catch(function () {
      els.skGrid.innerHTML = '<p class="sk-err">骨架加载失败</p>';
    });
  }

  function closeSkeletons() {
    els.skModal.hidden = true;
  }

  function applySkeleton(sk) {
    state.slides = (sk.pages || []).slice();
    state.title = sk.name;
    els.title.value = sk.name;
    state.cur = 0;

    sec = null;
    openSlide(0, true);
    markDirty();
    pushHist(true);
    closeSkeletons();
    toast("填内容就行");
  }

  /* ------------------------------------------------------------ 块 */

  function blockOf(el) {
    if (!el || !sec) return null;

    var node = el;
    while (node && node.parentNode !== sec) node = node.parentNode;
    if (!node || node === sec || node.parentNode !== sec) return null;

    if (el !== node && (node.classList.contains("split") || node.classList.contains("grid"))) {
      var inner = el;
      while (inner && inner.parentNode !== node) inner = inner.parentNode;
      if (inner) return inner;
    }
    return node;
  }

  function caretBlock() {
    var sel = fdoc.getSelection();
    if (!sel || !sel.rangeCount) return null;

    var node = sel.anchorNode;
    if (!node || !sec.contains(node)) return null;

    return blockOf(node.nodeType === 1 ? node : node.parentNode);
  }

  function onHover(e) {
    var block = blockOf(e.target);
    if (!block) return;

    if (block === hover) {
      placeTools();
      return;
    }

    if (hover) hover.removeAttribute("data-blk-hover");
    hover = block;
    toolsBlock = block;
    hover.setAttribute("data-blk-hover", "");

    els.tools.hidden = false;
    placeTools();
    cancelHide();
  }

  function placeTools() {
    if (!toolsBlock || els.tools.hidden) return;

    var r = toolsBlock.getBoundingClientRect();
    var f = els.frame.getBoundingClientRect();
    var w = els.tools.offsetWidth || 112;

    var left = f.left + r.right - w;
    var top = Math.max(f.top + 4, f.top + r.top - 34);

    els.tools.style.left = Math.max(6, Math.min(window.innerWidth - w - 6, left)) + "px";
    els.tools.style.top = Math.max(6, top) + "px";
  }

  function scheduleHide() {
    window.clearTimeout(hideTimer);
    hideTimer = window.setTimeout(function () {
      els.tools.hidden = true;
      if (hover) hover.removeAttribute("data-blk-hover");
      hover = null;
      toolsBlock = null;
    }, 320);
  }

  function cancelHide() {
    window.clearTimeout(hideTimer);
  }

  function focusEnd(el) {
    if (!el) return;

    var range = fdoc.createRange();
    range.selectNodeContents(el);
    range.collapse(false);

    var sel = fdoc.getSelection();
    sel.removeAllRanges();
    sel.addRange(range);
    el.scrollIntoView({ block: "nearest" });
  }

  /* ------------------------------------------------------------ 目标 */

  var TEXT_TAGS = { H1: 1, H2: 1, H3: 1, H4: 1, P: 1, LI: 1, TH: 1, TD: 1, FIGCAPTION: 1, CODE: 1, FOOTER: 1 };
  var TEXT_CLASSES = ["metric-value", "callout-title", "takeaway", "badge", "quote"];
  var BOX_SEL = ".grid, .steps, .timeline, .table-wrap, ul, ol";

  function elOf(node) {
    return node && (node.nodeType === 1 ? node : node.parentElement);
  }

  function textElOf(node) {
    var el = elOf(node);
    while (el && el !== sec) {
      if (el.nodeType === 1 && !el.hasAttribute("data-blk-hover") &&
          (TEXT_TAGS[el.tagName] || TEXT_CLASSES.some(function (c) { return el.classList.contains(c); }))) {
        return el;
      }
      el = el.parentElement;
    }
    return null;
  }

  function clearTarget() {
    target = null;
    savedRange = null;
    els.prop.hidden = true;
    els.struct.hidden = true;
  }

  function cellLabel(cell) {
    var table = cell.closest("table");
    var row = cell.parentElement;
    var prefix = row.parentElement === table.tHead ? "表头" : "第 " + (row.rowIndex + 1) + " 行";
    return prefix + " · 第 " + (cell.cellIndex + 1) + " 列";
  }

  function updateTarget(node, sel) {
    if (!node || !sec || !sec.contains(node)) { clearTarget(); return; }

    var range = sel && !sel.isCollapsed && sel.rangeCount && sec.contains(sel.anchorNode)
      ? sel.getRangeAt(0).cloneRange() : null;
    savedRange = range;

    var cell = node.closest("th, td");
    if (cell && !cell.closest("table")) cell = null;
    var kind = "", el = null;

    if (range) {
      el = textElOf(range.commonAncestorContainer) || cell;
      if (el) kind = "range";
    }
    if (!kind && cell) { kind = "cell"; el = cell; }
    if (!kind) {
      el = textElOf(node);
      if (el) kind = "el";
    }
    if (!kind) {
      var fig = elOf(node).closest("figure, img");
      if (fig) { kind = "img"; el = fig.closest("figure") || fig; }
    }
    if (!kind) {
      var box = elOf(node).closest(BOX_SEL);
      if (box) { kind = "box"; el = box; }
    }
    if (!kind) { clearTarget(); return; }

    target = { kind: kind, node: el, cell: cell };
    renderPanels();
  }

  function targetLabel() {
    var t = target;
    if (!t) return "";
    if (t.kind === "range") return t.cell ? cellLabel(t.cell) : "选中文字";
    if (t.kind === "cell") return cellLabel(t.cell);
    if (t.kind === "img") return "图片";
    if (t.kind === "box") {
      var c = t.node.classList;
      if (c.contains("grid")) return "卡片组";
      if (c.contains("steps")) return "步骤";
      if (c.contains("timeline")) return "时间线";
      if (c.contains("table-wrap")) return "表格";
      return "要点";
    }
    var tag = t.node.tagName;
    if (/^H[1-4]$/.test(tag)) return "标题";
    if (tag === "LI") return "要点";
    if (tag === "FIGCAPTION") return "图注";
    if (tag === "TH" || tag === "TD") return cellLabel(t.node);
    return "正文";
  }

  function weightOf(el) {
    var v = parseFloat(el.style.fontWeight);
    if (!v) v = parseFloat(fdoc.defaultView.getComputedStyle(el).fontWeight);
    return v || 400;
  }

  function structLabel(t) {
    if (t.cell || (t.kind === "box" && t.node.classList.contains("table-wrap"))) return "表格";
    if (t.kind === "img") return "图片";
    var c = t.node.classList;
    if (c.contains("grid")) return "卡片组";
    if (c.contains("steps")) return "步骤";
    if (c.contains("timeline")) return "时间线";
    return "要点";
  }

  function renderPanels() {
    var t = target;
    els.prop.hidden = !t || (t.kind !== "range" && t.kind !== "el" && t.kind !== "cell");
    els.struct.hidden = !t || !structDef(t);
    if (!t) return;

    if (!els.prop.hidden) {
      var el = t.cell || t.node;
      els.propLabel.textContent = targetLabel();
      els.size.value = el.style.fontSize || "";
      els.bold.classList.toggle("is-on", weightOf(el) >= 600);
    }
    if (!els.struct.hidden) {
      els.structLabel.textContent = structLabel(t);
      els.structActs.innerHTML = structDef(t).map(function (a) {
        return '<button type="button" class="btn is-mini' + (a.danger ? " is-danger" : "") +
          '" data-sa="' + a.key + '">' + a.label + "</button>";
      }).join("");
    }
  }

  /* ------------------------------------------------------------ 文字 */

  function commit() {
    sync();
    markDirty();
    pushHist(false);
    growSoon();
    updateRailTitle();
  }

  function restoreRange() {
    if (!savedRange || !sec || !sec.contains(savedRange.commonAncestorContainer)) return false;
    var sel = fdoc.getSelection();
    sel.removeAllRanges();
    sel.addRange(savedRange);
    return true;
  }

  function styleEl(el, prop, val) {
    if (prop === "default") {
      el.style.removeProperty("font-size");
      el.style.removeProperty("font-weight");
    } else {
      el.style.setProperty(prop, val);
    }
    if (!el.style.length) el.removeAttribute("style");
  }

  function unwrap(el) {
    var p = el.parentNode;
    if (!p) return;
    while (el.firstChild) p.insertBefore(el.firstChild, el);
    el.remove();
  }

  function normalizeStyles(root) {
    Array.prototype.slice.call(root.querySelectorAll("span[style]")).forEach(function (s) {
      var css = (s.getAttribute("style") || "").trim();
      if (!css || (!s.children.length && !s.textContent.trim())) unwrap(s);
    });
    Array.prototype.slice.call(root.querySelectorAll("span[style]")).forEach(function (s) {
      var next = s.nextElementSibling;
      if (next && next.tagName === "SPAN" && next.getAttribute("style") === s.getAttribute("style")) {
        while (next.firstChild) s.appendChild(next.firstChild);
        next.remove();
      }
    });
  }

  function splitPerBlock(range) {
    var s = range.startContainer, e = range.endContainer;
    var sb = blockOf(elOf(s)), eb = blockOf(elOf(e));
    if (!sb || sb === eb) return [range];
    var all = Array.prototype.slice.call(sec.children);
    var i0 = all.indexOf(sb), i1 = all.indexOf(eb);
    if (i0 < 0 || i1 <= i0) return [range];
    var out = [];
    for (var i = i0; i <= i1; i++) {
      var r = fdoc.createRange();
      r.setStart(i === i0 ? s : all[i], i === i0 ? range.startOffset : 0);
      r.setEnd(i === i1 ? e : all[i], i === i1 ? range.endOffset : all[i].childNodes.length);
      out.push(r);
    }
    return out;
  }

  function wrapRange(range, prop, val) {
    if (prop === "font-weight") {
      var host = elOf(range.startContainer);
      val = weightOf(host) >= 600 ? "400" : "700";
    }
    var frag = range.extractContents();
    var span = fdoc.createElement("span");
    var old = frag.querySelector && frag.querySelector("[style]");
    if (old && old.style) {
      var other = prop === "font-size" ? "fontWeight" : "fontSize";
      if (old.style[other]) span.style[other] = old.style[other];
    }
    if (prop !== "default") styleEl(span, prop, val);
    span.appendChild(frag);
    range.insertNode(span);
  }

  function applyFont(prop, val) {
    if (!target) return;
    var t = target;
    var saved = savedRange;
    if (prop === "font-size" && val === "default") prop = "default";
    var hadRange = restoreRange();
    var el = t.cell || t.node;

    if (prop === "font-weight" && t.kind !== "range") {
      val = weightOf(el) >= 600 ? "400" : "700";
    }

    if (t.kind === "range" && hadRange) {
      if (prop === "default") {
        var host = textElOf(saved.startContainer);
        var span = host && host.querySelector("span[style]");
        if (span) styleEl(span, "default");
      } else {
        splitPerBlock(saved).forEach(function (r) { wrapRange(r, prop, val); });
      }
    } else {
      styleEl(el, prop, val);
    }

    normalizeStyles(sec);
    commit();
    target = t;
    renderPanels();
  }

  /* ------------------------------------------------------------ 结构 */

  var TABLE_ACTS = [
    { key: "row+", label: "加行" }, { key: "row-", label: "删行" },
    { key: "col+", label: "加列" }, { key: "col-", label: "删列" },
    { key: "table-", label: "删表", danger: true }
  ];
  var ITEM_ACTS = [{ key: "item+", label: "加项" }, { key: "item-", label: "删项", danger: true }];
  var IMG_ACTS = [{ key: "img+", label: "换图" }, { key: "img-", label: "删图", danger: true }];

  function structDef(t) {
    if (t.cell) return TABLE_ACTS;
    if (t.kind === "img") return IMG_ACTS;
    if (t.kind !== "box") return null;
    var el = t.node;
    if (el.classList.contains("table-wrap")) return TABLE_ACTS;
    if (el.tagName === "UL" || el.tagName === "OL" || el.classList.contains("grid") ||
        el.classList.contains("steps") || el.classList.contains("timeline")) return ITEM_ACTS;
    return null;
  }

  function activeCell(t) {
    if (t.cell && sec.contains(t.cell)) return t.cell;
    if (t.kind === "box" && t.node.classList.contains("table-wrap")) {
      return t.node.querySelector("tbody td, thead th");
    }
    return null;
  }

  function hasMerged(table) {
    return Array.prototype.slice.call(table.rows).some(function (r) {
      return Array.prototype.slice.call(r.cells).some(function (c) {
        return c.colSpan !== 1 || c.rowSpan !== 1;
      });
    });
  }

  function removeTable(table) {
    var wrap = table.parentElement;
    if (wrap && wrap.classList.contains("table-wrap") && wrap.children.length === 1 &&
        Array.prototype.slice.call(wrap.childNodes).every(function (n) {
          return n === table || !n.textContent.trim();
        })) {
      wrap.remove();
    } else {
      table.remove();
    }
  }

  function isItem(node, list) {
    if (list.tagName === "UL" || list.tagName === "OL") return node.tagName === "LI";
    if (list.classList.contains("grid")) return node.classList.contains("card") || node.classList.contains("metric");
    if (list.classList.contains("steps")) return node.classList.contains("step");
    if (list.classList.contains("timeline")) return node.classList.contains("timeline-item");
    return false;
  }

  function activeItem(t) {
    var n = t.node;
    while (n && n !== sec) {
      var p = n.parentElement;
      if (p && isItem(n, p)) return n;
      n = p;
    }
    return null;
  }

  function clearInline(el) {
    el.removeAttribute("style");
    Array.prototype.forEach.call(el.querySelectorAll("[style]"), function (n) { n.removeAttribute("style"); });
  }

  function renumberSteps(list) {
    Array.prototype.slice.call(list.querySelectorAll(".step")).forEach(function (s, i) {
      var no = s.querySelector(".no");
      if (no) no.textContent = (i + 1 < 10 ? "0" : "") + (i + 1);
    });
  }

  var pendingImage = null;

  function runStruct(key) {
    if (!target) return;
    var t = target;
    var el = t.node;

    if (key === "img+") {
      pendingImage = el;
      els.image.click();
      return;
    }
    if (key === "img-") {
      el.remove();
      clearTarget();
      commit();
      return;
    }

    var cell = activeCell(t);
    if (key === "row+" || key === "row-" || key === "col+" || key === "col-" || key === "table-") {
      if (!cell) { toast("先点一个单元格", true); return; }
      var table = cell.closest("table");
      if (key === "table-") {
        removeTable(table);
        clearTarget();
        commit();
        return;
      }
      if (hasMerged(table)) { toast("含合并单元格，只能删表", true); return; }
      var row = cell.parentElement;
      var head = row.parentElement === table.tHead;

      if (key === "row-") {
        if (table.rows.length <= 1) { toast("至少留一行", true); return; }
        var group = row.parentElement;
        row.remove();
        if (group !== table && !group.rows.length) group.remove();
      } else if (key === "row+") {
        var nr = fdoc.createElement("tr");
        Array.prototype.forEach.call(row.cells, function () {
          var nc = fdoc.createElement(head ? "th" : "td");
          nc.textContent = "—";
          nr.appendChild(nc);
        });
        row.parentNode.insertBefore(nr, row.nextSibling);
      } else if (key === "col-") {
        var col = cell.cellIndex;
        if (table.rows[0] && table.rows[0].cells.length <= 1) { toast("至少留一列", true); return; }
        Array.prototype.slice.call(table.rows).forEach(function (r) {
          if (r.cells[col]) r.deleteCell(col);
        });
      } else if (key === "col+") {
        var at = cell.cellIndex + 1;
        Array.prototype.slice.call(table.rows).forEach(function (r) {
          var nc = fdoc.createElement(r.parentElement === table.tHead ? "th" : "td");
          nc.textContent = "—";
          r.insertBefore(nc, r.cells[at] || null);
        });
      }
      sec.focus({ preventScroll: true });
      commit();
      var next = sec.contains(cell)
        ? cell
        : (table.parentElement && table.parentElement.classList.contains("table-wrap")
            ? table.parentElement.querySelector("tbody td, thead th") : null);
      if (next && sec.contains(next)) updateTarget(next, fdoc.getSelection());
      else clearTarget();
      return;
    }

    if (key === "item+" || key === "item-") {
      var items = Array.prototype.slice.call(el.children).filter(function (c) { return isItem(c, el); });
      if (key === "item-") {
        var item = activeItem(t);
        if (!item) item = items[items.length - 1];
        if (!item || items.length <= 1) { toast("至少留一项", true); return; }
        item.remove();
        if (el.classList.contains("steps")) renumberSteps(el);
      } else {
        var last = items[items.length - 1];
        if (!last) return;
        var clone = last.cloneNode(true);
        clearInline(clone);
        last.after(clone);
        if (el.classList.contains("steps")) renumberSteps(el);
      }
      commit();
      if (sec.contains(el)) updateTarget(el, fdoc.getSelection());
      else clearTarget();
    }
  }

  /* ------------------------------------------------------------ 插入 */

  var TPL = {
    h2: "<h2>小标题</h2>",
    p: "<p>正文内容。</p>",
    ul: "<ul><li>要点一</li><li>要点二</li><li>要点三</li></ul>",
    split: '<div class="split"><div><h3>左栏</h3><p>左栏内容。</p></div><div><h3>右栏</h3><p>右栏内容。</p></div></div>',
    cards: '<div class="grid">' +
      '<div class="card"><h3>卡片一</h3><p>说明。</p></div>' +
      '<div class="card"><h3>卡片二</h3><p>说明。</p></div>' +
      '<div class="card"><h3>卡片三</h3><p>说明。</p></div>' +
      "</div>",
    metrics: '<div class="grid">' +
      '<div class="metric"><p class="metric-label">指标</p><p class="metric-value">00</p><p class="metric-note">说明</p></div>' +
      '<div class="metric"><p class="metric-label">指标</p><p class="metric-value">00</p><p class="metric-note">说明</p></div>' +
      '<div class="metric"><p class="metric-label">指标</p><p class="metric-value">00</p><p class="metric-note">说明</p></div>' +
      "</div>",
    steps: '<div class="steps">' +
      '<div class="step"><span class="no">01</span><h3>第一步</h3><p>说明。</p></div>' +
      '<div class="step"><span class="no">02</span><h3>第二步</h3><p>说明。</p></div>' +
      '<div class="step"><span class="no">03</span><h3>第三步</h3><p>说明。</p></div>' +
      "</div>",
    timeline: '<ul class="timeline">' +
      '<li class="timeline-item"><span class="timeline-date">第一阶段</span><h4>做了什么</h4><p>说明。</p></li>' +
      '<li class="timeline-item"><span class="timeline-date">第二阶段</span><h4>做了什么</h4><p>说明。</p></li>' +
      "</ul>",
    table: '<div class="table-wrap"><table class="table">' +
      "<thead><tr><th>项目</th><th>结果</th></tr></thead>" +
      "<tbody><tr><td>—</td><td>—</td></tr><tr><td>—</td><td>—</td></tr></tbody>" +
      "</table></div>",
    quote: '<blockquote class="quote"><p>引用一句话。</p><footer>—— 出处</footer></blockquote>',
    callout: '<div class="callout"><p class="callout-title">提示</p><p>内容。</p></div>',
    takeaway: '<p class="takeaway">结论一句话。</p>',
    code: '<div class="code"><div class="code-head"><span class="dots"><i></i><i></i><i></i></span><span>文件名</span></div><pre><code>code</code></pre></div>'
  };

  function insert(html) {
    if (!sec) return;

    var anchor = caretBlock() || hover || sec.lastElementChild;
    var box = fdoc.createElement("div");
    box.innerHTML = html;

    var nodes = Array.prototype.slice.call(box.childNodes);
    var parent = anchor && anchor.parentNode ? anchor.parentNode : sec;
    var ref = anchor && anchor.parentNode ? anchor.nextSibling : null;

    nodes.forEach(function (n) { parent.insertBefore(n, ref); });

    sync();
    markDirty();
    pushHist(true);
    growSoon();
    updateRailTitle();

    var first = nodes.filter(function (n) { return n.nodeType === 1; })[0];
    if (first) focusEnd(first);
  }

  function insertImage(file) {
    if (!file) {
      pendingImage = null;
      return;
    }
    if (file.size > 4 << 20) {
      toast("图片太大，4MB 以内", true);
      pendingImage = null;
      return;
    }

    var reader = new FileReader();
    reader.onload = function () {
      if (pendingImage) {
        var img = pendingImage.querySelector("img");
        if (img && sec.contains(pendingImage)) img.src = reader.result;
        pendingImage = null;
        clearTarget();
        commit();
        return;
      }
      insert('<figure class="figure"><img src="' + reader.result + '" alt=""><figcaption>图注</figcaption></figure>');
    };
    reader.readAsDataURL(file);
  }

  /* ------------------------------------------------------------ 粘贴 */

  function onPaste(e) {
    var data = e.clipboardData;
    if (!data) return;

    var items = data.items || [];
    for (var i = 0; i < items.length; i++) {
      if (items[i].type && items[i].type.indexOf("image/") === 0) {
        e.preventDefault();
        insertImage(items[i].getAsFile());
        return;
      }
    }

    e.preventDefault();
    var text = data.getData("text/plain");
    fdoc.execCommand("insertText", false, text);
  }

  function onDrop(e) {
    e.preventDefault();

    var files = e.dataTransfer && e.dataTransfer.files;
    if (files && files.length && files[0].type.indexOf("image/") === 0) {
      insertImage(files[0]);
    }
  }

  /* ------------------------------------------------------------ 快捷键 */

  function onKey(e) {
    var mod = e.ctrlKey || e.metaKey;
    var key = (e.key || "").toLowerCase();

    if (mod && key === "s") {
      e.preventDefault();
      save();
      return;
    }
    if (mod && key === "z") {
      e.preventDefault();
      if (e.shiftKey) redo(); else undo();
      return;
    }
    if (mod && key === "y") {
      e.preventDefault();
      redo();
      return;
    }
    if (key === "escape") {
      var sel = fdoc.getSelection();
      if (sel) sel.removeAllRanges();
    }
  }

  /* ------------------------------------------------------------ 保存 */

  function payload() {
    return {
      name: (els.title.value || "").trim() || "未命名演示文稿",
      date: els.date.value,
      note: state.note,
      styles: els.styles.value,
      pages: state.slides.map(function (html, i) {
        return { ord: i + 1, html: html, notes: sectionNotes(html) };
      })
    };
  }

  function save() {
    if (!state.ready) return Promise.resolve();

    sync();

    var body = payload();
    if (!body.date) {
      toast("先选汇报日期", true);
      els.date.focus();
      return Promise.resolve();
    }

    state.title = body.name;
    state.styles = body.styles;
    els.title.value = body.name;
    els.state.textContent = "保存中…";
    els.state.classList.remove("is-dirty");

    var req = state.id
      ? api("/api/decks/" + state.id + "/doc", {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body)
        })
      : post("/api/decks/doc", body);

    return req.then(function (d) {
      if (!state.id) {
        state.id = d.id;
        window.history.replaceState(null, "", "/edit?id=" + d.id);
        els.preview.href = "/present?id=" + d.id;
        els.preview.hidden = false;
      }
      setDirty(false);
      toast("已保存 · v" + (d.rev || ""));
    }).catch(function (err) {
      els.state.textContent = "保存失败";
      els.state.classList.add("is-dirty");
      toast(err.message || "保存失败", true);
    });
  }

  /* ------------------------------------------------------------ 事件 */

  els.list.addEventListener("click", function (e) {
    var item = e.target.closest ? e.target.closest(".sl-item") : null;
    if (!item) return;

    var i = parseInt(item.getAttribute("data-i"), 10);
    if (isNaN(i) || i === state.cur) return;
    openSlide(i);
  });

  els.list.addEventListener("dragstart", function (e) {
    var item = e.target.closest ? e.target.closest(".sl-item") : null;
    if (!item) return;

    dragFrom = parseInt(item.getAttribute("data-i"), 10);
    e.dataTransfer.effectAllowed = "move";
    e.dataTransfer.setData("text/plain", String(dragFrom));
    item.classList.add("is-dragging");
  });

  els.list.addEventListener("dragover", function (e) {
    if (dragFrom < 0) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = "move";

    var item = e.target.closest ? e.target.closest(".sl-item") : null;
    clearDrop();
    if (!item) return;

    var r = item.getBoundingClientRect();
    item.classList.add(e.clientY > r.top + r.height / 2 ? "is-drop-after" : "is-drop-before");
  });

  els.list.addEventListener("drop", function (e) {
    if (dragFrom < 0) return;
    e.preventDefault();

    var item = e.target.closest ? e.target.closest(".sl-item") : null;
    var to = item ? parseInt(item.getAttribute("data-i"), 10) : state.slides.length;

    if (item) {
      var r = item.getBoundingClientRect();
      if (e.clientY > r.top + r.height / 2) to++;
    }

    reorder(dragFrom, to);
    dragFrom = -1;
    clearDrop();
  });

  els.list.addEventListener("dragend", function () {
    dragFrom = -1;
    clearDrop();
    Array.prototype.forEach.call(els.list.querySelectorAll(".is-dragging"), function (el) {
      el.classList.remove("is-dragging");
    });
  });

  els.outline.addEventListener("click", function (e) {
    var item = e.target.closest ? e.target.closest(".ol-item") : null;
    if (!item) return;

    var i = parseInt(item.getAttribute("data-i"), 10);
    if (!isNaN(i)) openSlide(i);
  });

  $$("[data-rail]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var mode = btn.getAttribute("data-rail");
      state.rail = mode;

      $$("[data-rail]").forEach(function (b) {
        b.classList.toggle("is-on", b === btn);
      });

      els.list.hidden = mode !== "list";
      els.outline.hidden = mode !== "outline";
      if (mode === "outline") renderOutline();
    });
  });

  els.skGrid.addEventListener("click", function (e) {
    var item = e.target.closest ? e.target.closest(".sk-item") : null;
    if (!item) return;

    var sk = skList[parseInt(item.getAttribute("data-sk"), 10)];
    if (sk) applySkeleton(sk);
  });

  $$("[data-sk-close], [data-sk-blank]").forEach(function (el) {
    el.addEventListener("click", closeSkeletons);
  });

  window.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && !els.skModal.hidden) closeSkeletons();
  });

  $$("[data-ins]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var key = btn.getAttribute("data-ins");
      if (key === "image") {
        els.image.click();
        return;
      }
      if (TPL[key]) insert(TPL[key]);
    });
  });

  $$("[data-prop] button, [data-struct-acts]").forEach(function (el) {
    el.addEventListener("mousedown", function (e) { e.preventDefault(); });
  });

  els.bold.addEventListener("click", function () { applyFont("font-weight"); });
  els.size.addEventListener("change", function () {
    applyFont("font-size", this.value || "default");
  });
  els.structActs.addEventListener("click", function (e) {
    var btn = e.target.closest("[data-sa]");
    if (btn) runStruct(btn.getAttribute("data-sa"));
  });

  $$("[data-blk]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var block = toolsBlock;
      if (!block) return;

      var act = btn.getAttribute("data-blk");

      if (act === "del") {
        block.remove();
      } else if (act === "dup") {
        block.after(block.cloneNode(true));
      } else if (act === "up") {
        var prev = block.previousElementSibling;
        if (prev) prev.before(block);
      } else if (act === "down") {
        var next = block.nextElementSibling;
        if (next) next.after(block);
      }

      if (hover) hover.removeAttribute("data-blk-hover");
      hover = null;
      toolsBlock = null;
      els.tools.hidden = true;

      sync();
      markDirty();
      pushHist(true);
      growSoon();
      updateRailTitle();
    });
  });

  els.frame.addEventListener("mouseleave", scheduleHide);
  els.tools.addEventListener("mouseenter", cancelHide);
  els.tools.addEventListener("mouseleave", scheduleHide);
  els.frame.addEventListener("load", growSoon);
  window.addEventListener("scroll", placeTools, true);
  window.addEventListener("resize", function () { placeTools(); growSoon(); });

  els.title.addEventListener("input", markDirty);
  els.date.addEventListener("change", markDirty);

  els.notes.addEventListener("input", function () {
    if (!sec) return;

    var text = els.notes.value;
    if (text.trim()) sec.setAttribute("data-notes", text);
    else sec.removeAttribute("data-notes");

    sync();
    markDirty();
    scheduleSnap();
  });

  els.styles.addEventListener("input", function () {
    state.styles = els.styles.value;

    var tag = fdoc && fdoc.getElementById("deck-custom");
    if (tag) tag.textContent = state.styles;

    markDirty();
    growSoon();
  });

  els.image.addEventListener("change", function () {
    insertImage(els.image.files && els.image.files[0]);
    els.image.value = "";
  });

  els.preview.addEventListener("click", function (e) {
    if (!state.id) {
      e.preventDefault();
      toast("先保存再放映", true);
      return;
    }
    if (!state.dirty) return;

    e.preventDefault();
    save().then(function () {
      if (!state.dirty) location.href = RD.href("/present?id=" + state.id);
    });
  });

  $('[data-act="save"]').addEventListener("click", save);
  $('[data-act="undo"]').addEventListener("click", undo);
  $('[data-act="redo"]').addEventListener("click", redo);
  $('[data-act="add"]').addEventListener("click", addSlide);
  $('[data-act="up"]').addEventListener("click", function () { moveSlide(-1); });
  $('[data-act="down"]').addEventListener("click", function () { moveSlide(1); });
  $('[data-act="dup"]').addEventListener("click", dupSlide);
  $('[data-act="hide"]').addEventListener("click", toggleHide);
  $('[data-act="del"]').addEventListener("click", delSlide);

  window.addEventListener("keydown", function (e) {
    var mod = e.ctrlKey || e.metaKey;
    var key = (e.key || "").toLowerCase();

    if (mod && key === "s") {
      e.preventDefault();
      save();
      return;
    }
    if (mod && (key === "z" || key === "y") && e.target === document.body) {
      e.preventDefault();
      if (key === "y" || e.shiftKey) redo(); else undo();
    }
  });

  window.addEventListener("beforeunload", function (e) {
    if (!state.dirty) return;
    e.preventDefault();
    e.returnValue = "";
  });

  /* ------------------------------------------------------------ 启动 */

  start();
})();

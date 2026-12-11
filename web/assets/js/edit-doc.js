/* ==========================================================================
   edit-doc.js —— 页文档的纯读写工具
   只处理 <section class="slide"> 字符串/DOM，不碰编辑器状态。
   edit.js 通过 RD.editDoc 取用；内部互相调用保持局部函数名。
   ========================================================================== */

window.RD = window.RD || {};

(function () {
  "use strict";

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

  RD.editDoc = {
    pad: pad,
    today: today,
    parseSection: parseSection,
    slideTitle: slideTitle,
    layoutTag: layoutTag,
    sectionNotes: sectionNotes,
    slideHidden: slideHidden,
    withNotes: withNotes
  };
})();

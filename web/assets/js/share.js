/* ==========================================================================
   share.js —— 公开分享页的密钥门禁
   --------------------------------------------------------------------------
   链接形如 /share/<deck>?key=123456。没带密钥就先显示输入框；密钥通过后只渲染
   放映本身（视图内核在 deck-view.js）：没有遥控、没有讲稿、不写 /api/remote。
   ========================================================================== */

(function () {
  "use strict";

  var $ = function (sel) { return document.querySelector(sel); };

  var els = RD.deckView.elements($);
  els.gate = $("[data-gate]");
  els.card = $(".share-card");
  els.form = $("[data-form]");
  els.title = $("[data-gate-title]");
  els.sub = $("[data-gate-sub]");
  els.input = $("[data-key]");
  els.submit = $("[data-submit]");
  els.err = $("[data-err]");

  var deckID = (location.pathname.split("/").filter(Boolean)[1] || "");
  var v = RD.deckView.create(els);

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
    els.title.textContent = locked ? (msg || "无法打开") : "输入分享密钥";
    els.sub.textContent = locked ? "" : "6 位数字";
    els.err.textContent = locked ? "" : (msg || "");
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
        var err = new Error((data && data.error) || "加载失败");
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

      if (!v.load(doc)) {
        els.gate.hidden = true;
        els.viewer.hidden = false;
        els.empty.hidden = false;
        els.empty.textContent = "暂无放映页";
        return;
      }
      els.gate.hidden = true;
      els.viewer.hidden = false;
      els.empty.hidden = true;
      v.goto(0, { silent: true });
    }).catch(function (err) {
      els.submit.disabled = false;
      els.submit.textContent = "打开";
      if (err.status === 410) {
        clearKey();
        return showGate("分享已过期", true);
      }
      if (err.status === 404) {
        clearKey();
        return showGate("分享已结束", true);
      }
      if (err.status === 429) {
        return showGate("请稍后再试", true);
      }
      if (err.status === 401) {
        clearKey();
        return showGate(key ? "密钥错误" : "请输入分享密钥", false);
      }
      showGate(err.message || "加载失败", false);
    });
  }

  /* ------------------------------------------------------------ 事件 */

  els.form.addEventListener("submit", function (e) {
    e.preventDefault();
    var val = (els.input.value || "").replace(/\D/g, "").slice(0, 6);
    els.input.value = val;
    if (val.length !== 6) {
      gateError("请输入 6 位数字");
      return;
    }
    load(val);
  });

  els.input.addEventListener("input", function () {
    this.value = (this.value || "").replace(/\D/g, "").slice(0, 6);
    this.classList.remove("is-err");
    els.err.textContent = "";
  });

  v.bind($);

  document.addEventListener("keydown", function (e) {
    if (els.viewer.hidden) return;
    v.keyNav(e);
  });

  /* ------------------------------------------------------------ 启动 */

  if (!deckID) {
    showGate("链接不完整", true);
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

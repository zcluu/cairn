/* ==========================================================================
   present.js —— 放映页（远端同步 / 讲稿 / 心跳）
   --------------------------------------------------------------------------
   翻页、总览、缩略图等视图逻辑在 deck-view.js；这里只管与遥控端保持一致。
   当前页写进 /api/remote，手机端翻页也会通过 SSE 推过来，两边始终一致。
   ========================================================================== */

(function () {
  "use strict";

  var U = RD.util;
  var $ = U.$;
  var api = RD.api.req;
  var post = RD.api.post;

  var els = RD.deckView.elements($);
  els.toast = $("[data-toast]");
  els.notesBar = $("[data-notes-bar]");
  els.notesText = $("[data-notes-text]");

  var state = {
    id: new URLSearchParams(location.search).get("id") || ""
  };

  // 防快速翻页来回跳：唯一来源标识 + 发布串行队列 + 本机静默窗。
  // 连续翻页只发最后一页；自己发的同步不跟随；本机刚翻过页时先不跟远端，等手停下来。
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

  var v = RD.deckView.create(els, {
    notes: true,
    fullscreen: function () {
      // 桌面壳里没有 Fullscreen API，走窗口自己的全屏
      if (window.__TAURI__ && window.__TAURI__.window) {
        var win = window.__TAURI__.window.getCurrentWindow();
        win.isFullscreen().then(function (on) {
          return win.setFullscreen(!on);
        }).catch(function () {});
        return;
      }
      RD.deckView.plainFullscreen();
    },
    onGoto: function (cur, opts) {
      if (!opts.silent) {
        localAt = Date.now(); // 本机翻页时刻，SSE 同步时用它开静默窗
        publish();
      }
    }
  });

  /* ------------------------------------------------------------ 加载 */

  function start() {
    if (!state.id) {
      location.replace(RD.href("/decks"));
      return;
    }

    api("/api/decks/" + state.id + "/doc")
      .then(function (d) {
        if (!v.load(d)) {
          els.empty.hidden = false;
          els.empty.textContent = "这份演示还没有可放映的页";
          return;
        }
        els.empty.hidden = true;
        v.goto(0, { silent: true });
        claimDeck();
        connect();
        heartbeat();
      })
      .catch(function (err) {
        els.empty.hidden = false;
        els.empty.textContent = err.message || "加载失败";
      });
  }

  // 放映页还开着就持续报个心跳；标签页被直接关掉时，服务端 70 秒后自己落下「演示中」
  function heartbeat() {
    window.setInterval(function () {
      if (document.hidden) return;
      post("/api/remote", { action: "ping" }).catch(function () {});
    }, 25000);
  }

  // 打开就把遥控指到这份 deck，手机端立刻跟过来
  function claimDeck() {
    post("/api/remote", { action: "open", deck_id: state.id, page: v.state.cur + 1, from: clientID })
      .catch(function () {});
  }

  /* ------------------------------------------------------------ 同步 */

  // 连续翻页只发最后一次：不排队的话旧请求会乱序到达，服务端最后停在中间页。
  function publish() {
    pubWant = v.state.cur + 1;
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

  function connect() {
    if (typeof EventSource === "undefined") return;

    RD.api.init().then(function () {
      var es = new EventSource(RD.api.file("/api/events/stream"));
      es.addEventListener("change", function () {
        api("/api/remote").then(function (r) {
          if (!r || r.deck_id !== state.id) return;
          if (r.page - 1 === v.state.cur) return;
          // 自己刚推上去的页：忽略，别被自己的旧响应拉回去。
          if (r.from && r.from === clientID) return;
          // 本机刚翻过页：先不跟远端，等手停下来再同步（不推进页码，稍后还会收到）
          if (Date.now() - localAt < 500) return;
          v.goto(r.page - 1, { silent: true });
        }).catch(function () {});
      });
      es.onerror = function () {
        es.close();
        window.setTimeout(connect, 3000);
      };
    });
  }

  /* ------------------------------------------------------------ 事件 */

  v.bind($);

  $("[data-notes-toggle]").addEventListener("click", function () {
    var on = v.toggleNotes();
    this.classList.toggle("is-on", on);
  });

  $("[data-exit]").addEventListener("click", function (e) {
    if (document.referrer && document.referrer.indexOf(location.origin) === 0) {
      e.preventDefault();
      history.back();
    }
  });

  // 关掉放映页就把「演示中」落下来；keepalive 保证跳转时也能发出去
  window.addEventListener("pagehide", function () {
    post("/api/remote", { action: "close" }, { keepalive: true });
  });

  document.addEventListener("keydown", function (e) {
    v.keyNav(e, { notes: true });
  });

  start();
})();

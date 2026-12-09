/* ==========================================================================
   overlay.js —— 浮窗
   数据由 Rust 侧每秒轮询当前入口（本地或远程）后通过 agent 事件推过来，
   切换入口后这里不用改，一秒内自然跟上。
   ========================================================================== */

(function () {
  "use strict";

  var T = window.__TAURI__ || {};
  var invoke = T.core ? T.core.invoke : function () { return Promise.resolve(); };
  var listen = T.event ? T.event.listen : function () { return Promise.resolve(); };

  var els = {
    lamp: document.getElementById("lamp"),
    active: document.getElementById("active"),
    sessions: document.getElementById("sessions"),
    footLeft: document.getElementById("foot-left"),
    cfg: document.getElementById("cfg"),
    open: document.getElementById("open"),
  };

  var LABEL = {
    work: "RUNNING",
    wait: "WAITING",
    err: "ERROR",
    done: "DONE",
    idle: "IDLE",
    offline: "OFFLINE"
  };

  var current = "";
  var lastSig = "";
  var lastH = 0;
  var resizeFrame = 0;
  var stopQuotes = null;
  var lastQuote = "";

  function startQuotes(row) {
    var controller = new AbortController();
    async function showQuote() {
      try {
        var boot = await invoke("boot_info");
        if (!boot || !boot.api) return;
        var response = await fetch(boot.api + "/assets/idle-quotes.txt", { cache: "no-store", credentials: "omit", signal: controller.signal });
        if (!response.ok || !/^text\/plain\b/i.test(response.headers.get("Content-Type") || "")) return;
        var lines = (await response.text()).split(/\r?\n/).map(function (line) {
          return line.trim();
        }).filter(Boolean);
        if (!row.isConnected || !lines.length) return;
        var options = lines.filter(function (line) { return line !== lastQuote; });
        if (!options.length) options = lines;
        var next = options[Math.floor(Math.random() * options.length)];
        if (next === lastQuote && row.firstElementChild) return;
        lastQuote = next;
        var text = document.createElement("span");
        text.className = "quote";
        text.textContent = next;
        row.replaceChildren(text);
        fit();
      } catch (_) { /* Keep the empty state or the last successfully fetched quote. */ }
    }
    showQuote();
    var timer = setInterval(showQuote, 15000);
    return function () {
      clearInterval(timer);
      controller.abort();
    };
  }

  // 内容变化时调整窗口高度，不重置位置。
  function fit() {
    if (resizeFrame) return;
    resizeFrame = requestAnimationFrame(function () {
      resizeFrame = 0;
      var card = els.sessions.parentElement;
      // Measure with the viewport cap removed; the cap is restored before paint.
      var scrollTop = els.sessions.scrollTop;
      card.style.maxHeight = "none";
      var height = Math.ceil(card.getBoundingClientRect().height) + 32;
      card.style.maxHeight = "";
      els.sessions.scrollTop = scrollTop;
      var h = Math.max(96, Math.min(560, height));
      if (h === lastH) return;
      lastH = h;
      invoke("resize_overlay", { height: h });
    });
  }

  function lampClass(st) {
    if (st === "work" || st === "wait" || st === "err" || st === "done") return "lamp is-" + st;
    if (st === "offline") return "lamp is-off";
    return "lamp is-idle";
  }

  function renderRows(list) {
    if (!list || !list.length) {
      els.sessions.innerHTML = '<li class="empty">no sessions</li>';
      return;
    }

    els.sessions.innerHTML = list.map(function (s) {
      var st = s.state === "done" ? "done" : (s.state || "idle");
      var last = s.last ? s.last + "前" : "";
      var tool = s.tool || "agent";
      var device = s.device || "";
      // 工具 + 机器名放在上面那行，下面只留项目名；
      // 多台机器跑同一个 agent 时一眼能看出是谁在跑。
      var label = device ? tool + " · " + device : tool;
      var prefix = tool + " · ";
      var name = s.name || "—";
      var project = name.indexOf(prefix) === 0 ? name.slice(prefix.length) : name;
      return '<li class="session s-' + st + '">' +
        '<span class="dot"></span>' +
        '<div class="meta">' +
        '<span class="tool">' + esc(label) + "</span>" +
        '<span class="name">' + esc(project) + "</span>" +
        "</div>" +
        '<span class="age" title="最近一次调度">' + esc(last) + "</span>" +
        "</li>";
    }).join("");
  }

  function esc(v) {
    return String(v == null ? "" : v).replace(/[&<>"]/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c];
    });
  }

  function paint(d) {
    d = d || {};
    var st = d.state || "offline";

    if (st !== current) {
      current = st;
      els.lamp.className = lampClass(st);
      els.active.textContent = LABEL[st] || st;
      // 有活干的时候状态字跟着呼吸，一眼能看见
      var busy = st === "work" || st === "wait" || st === "err";
      els.active.className = "active" + (busy ? " is-live" : "");
    }

    // 只有内容真变了才重画列表，免得每秒闪一下
    var list = d.sessions || [];
    var idle = st === "idle" && !list.length;
    var sig = idle ? "quote" : JSON.stringify(list);
    var rowsChanged = sig !== lastSig;
    if (rowsChanged) {
      lastSig = sig;
      if (stopQuotes) stopQuotes();
      var scrollTop = els.sessions.scrollTop;
      renderRows(list);
      els.sessions.scrollTop = scrollTop;
      stopQuotes = idle ? startQuotes(els.sessions.firstElementChild) : null;
    }

    var bits = [];
    if (d.work) bits.push(d.work + " RUN");
    if (d.wait) bits.push(d.wait + " WAIT");
    if (d.err) bits.push(d.err + " ERR");
    if (d.late) bits.push(d.late + " LATE");
    var stats = bits.join(" · ") || (st === "offline" ? "OFFLINE" : "0 RUN");
    if (els.footLeft.textContent !== stats) els.footLeft.textContent = stats;
    if (rowsChanged) fit();
  }

  listen("agent", function (e) {
    paint(e.payload);
  });

  els.cfg.addEventListener("click", function (e) {
    e.stopPropagation();
    invoke("open_settings_window");
  });

  els.open.addEventListener("click", function (e) {
    e.stopPropagation();
    invoke("open_dashboard");
  });

  // 右键收起浮窗；再显示走托盘菜单
  document.addEventListener("contextmenu", function (e) {
    e.preventDefault();
    invoke("hide_overlay");
  });

  paint({ state: "offline" });

  // 兜底：万一事件没到，主动取一次
  setTimeout(function () {
    invoke("boot_info").then(function (boot) {
      if (!boot || !boot.api) return;
      var headers = boot.key ? {Authorization: "Bearer " + boot.key} : {};
      return fetch(boot.api + "/api/agent/live", { cache: "no-store", credentials: "omit", headers: headers })
        .then(function (r) { return r.json(); })
        .then(paint);
    }).catch(function () {});
  }, 400);
})();

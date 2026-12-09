/* ==========================================================================
   settings.js —— 桌面壳设置
   保存后 Rust 会重写 config.json 并立刻应用（重启本地服务、重建主窗口）。
   ========================================================================== */

(function () {
  "use strict";

  var T = window.__TAURI__ || {};
  var invoke = T.core ? T.core.invoke : function () { return Promise.resolve(); };

  var els = {
    local: document.querySelector('[data-mode="local"]'),
    remote: document.querySelector('[data-mode="remote"]'),
    localSec: document.querySelector('[data-sec="local"]'),
    remoteSec: document.querySelector('[data-sec="remote"]'),
    port: document.getElementById("port"),
    url: document.getElementById("url"),
    token: document.getElementById("token"),
    autostart: document.getElementById("autostart"),
    uiWindow: document.querySelector('input[name="ui"][value="window"]'),
    uiSilent: document.querySelector('input[name="ui"][value="silent"]'),
    idleHide: document.getElementById("idle-hide"),
    showToken: document.getElementById("show-token"),
    state: document.getElementById("state"),
    save: document.getElementById("save"),
    cancel: document.getElementById("cancel")
  };

  // 打开窗口时系统里的自启状态，保存时拿它判断要不要改
  var autoOn = false;

  function mode() {
    var checked = document.querySelector('input[name="mode"]:checked');
    return checked ? checked.value : "local";
  }

  function paintMode() {
    var m = mode();
    els.local.classList.toggle("is-on", m === "local");
    els.remote.classList.toggle("is-on", m === "remote");
    els.localSec.hidden = m !== "local";
    els.remoteSec.hidden = m !== "remote";
  }

  function paintUi() {
    [els.uiWindow, els.uiSilent].forEach(function (input) {
      input.closest("label").classList.toggle("is-on", input.checked);
    });
  }

  function say(text, cls) {
    els.state.textContent = text || "";
    els.state.className = "state" + (cls ? " is-" + cls : "");
  }

  function load() {
    invoke("get_autostart").then(function (on) {
      autoOn = !!on;
      els.autostart.checked = autoOn;
    }).catch(function () {});

    invoke("get_config").then(function (c) {
      c = c || {};
      var m = c.mode === "remote" ? "remote" : "local";
      (m === "remote" ? els.remote : els.local).querySelector("input").checked = true;
      els.port.value = c.port || 20114;
      els.url.value = c.remote_url || "";
      els.token.value = c.remote_token || "";
      (c.show_window === false ? els.uiSilent : els.uiWindow).checked = true;
      els.idleHide.value = String(c.overlay_idle_minutes || 0);
      paintMode();
      paintUi();
      say("");
    }).catch(function (e) {
      say("读取配置失败：" + e, "err");
    });
  }

  function save() {
    var m = mode();
    var port = parseInt(els.port.value, 10);
    var url = (els.url.value || "").trim();
    var token = (els.token.value || "").trim();

    if (!port || port < 1024 || port > 65535) {
      say("端口要在 1024–65535 之间", "err");
      els.port.focus();
      return;
    }
    if (m === "remote" && !url) {
      say("远程入口要填地址", "err");
      els.url.focus();
      return;
    }

    els.save.disabled = true;
    say("保存中…");

    var wantAuto = !!els.autostart.checked;
    var showWindow = els.uiWindow.checked;
    var idleMinutes = parseInt(els.idleHide.value, 10) || 0;
    var autoStep = wantAuto === autoOn
      ? Promise.resolve(wantAuto)
      : invoke("set_autostart", { enabled: wantAuto });

    autoStep.then(function () {
      return invoke("save_config", {
        config: {
          mode: m,
          remote_url: url,
          port: port,
          remote_token: token,
          show_window: showWindow,
          overlay_idle_minutes: idleMinutes
        }
      });
    }).then(function (applied) {
      say("已保存，正在切到" + (applied === "remote" ? "远程" : "本地") + "…", "ok");
      setTimeout(function () { invoke("close_settings"); }, 900);
    }).catch(function (e) {
      els.save.disabled = false;
      say(String(e), "err");
    });
  }

  els.local.querySelector("input").addEventListener("change", paintMode);
  els.remote.querySelector("input").addEventListener("change", paintMode);
  els.uiWindow.addEventListener("change", paintUi);
  els.uiSilent.addEventListener("change", paintUi);

  els.showToken.addEventListener("click", function () {
    var hidden = els.token.type === "password";
    els.token.type = hidden ? "text" : "password";
    els.showToken.textContent = hidden ? "隐藏" : "显示";
  });

  els.save.addEventListener("click", save);
  els.cancel.addEventListener("click", function () { invoke("close_settings"); });

  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape") invoke("close_settings");
    if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) save();
  });

  load();
})();

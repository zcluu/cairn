/* ==========================================================================
   shell.js —— 外壳：左导航 + 顶栏 + 内容容器
   新增一个模块只需要三处改动：
     1) data.js 的 NAV 里加一条
     2) assets/js/views/xxx.js 写一个 RD.views.xxx
     3) 新建 xxx.html
   ========================================================================== */

window.RD = window.RD || {};
RD.views = RD.views || {};

RD.shell = (function(){

  const ICONS = {
    overview:'<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>',
    projects:'<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7z"/>',
    tasks:'<path d="M9 5h11M9 12h11M9 19h11"/><path d="M4 5l1.5 1.5L8 4M4 12l1.5 1.5L8 11M4 19l1.5 1.5L8 18"/>',
    meetings:'<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/>',
    notes:'<path d="M5 4h11l3 3v13H5z"/><path d="M16 4v4h3M8 12h8M8 16h6"/>',
    decks:'<rect x="2.5" y="4" width="19" height="13" rx="2"/><path d="M8 21h8M12 17v4"/>',
    agent:'<rect x="4" y="7" width="16" height="12" rx="3"/><path d="M12 3v4M9 13h.01M15 13h.01"/>',
    outputs:'<path d="M4 5a2 2 0 0 1 2-2h9l5 5v11a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V5z"/><path d="M14 3v6h6"/>',
    settings:'<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.9l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.9-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1A1.7 1.7 0 0 0 8.9 19a1.7 1.7 0 0 0-1.9.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.9 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1A1.7 1.7 0 0 0 5 8.9a1.7 1.7 0 0 0-.3-1.9l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.9.3H9.5a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.9-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.9v.1a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>'
  };

  function icon(name){
    return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor">${ICONS[name] || ''}</svg>`;
  }

  function navCount(item){
    if (item.count != null) return item.count;
    switch (item.countKey){
      case 'openTasks': return RD.util.openTasks(RD.state.proj).length;
      case 'projects':  return RD.data.PROJECTS.length;
      case 'agent':     return RD.data.SESSIONS.filter(s => s.state === 'work' || s.state === 'wait').length;
    }
    return null;
  }

  /* ------------------------------------------------------------------
     hash 路由：所有导航都在同一份文档里换视图，不再整页跳转。
     页面还是各自一个 views/xxx.js，按需加载，首次切换会被浏览器缓存。
     ------------------------------------------------------------------ */
  var loadedViews = {};

  function scriptVer(){
    var el = document.querySelector('script[src*="assets/js/"]');
    var m = el && el.src.match(/[?&]v=([^&]+)/);
    return m ? "?v=" + m[1] : "";
  }

  function loadView(view){
    if (RD.views[view] || loadedViews[view]) return Promise.resolve();
    return new Promise(function(res){
      var el = document.createElement("script");
      el.src = "assets/js/views/" + view + ".js" + scriptVer();
      el.onload = function(){ loadedViews[view] = 1; res(); };
      el.onerror = function(){ res(); };
      document.body.appendChild(el);
    });
  }

  function hashView(){
    var h = (location.hash || "").replace(/^#\/?/, "");
    return h.split('?')[0] || "overview";
  }

  function titleOf(view){
    var item = RD.data.NAV.filter(function(n){ return n.view === view; })[0];
    return (item ? item.label : "概览") + " · Cairn";
  }

  function rail(active){
    let html = '';
    let grouped = false;

    RD.data.NAV.forEach(item => {
      if (item.group && !grouped){
        grouped = true;
        html += `<div class="nav-group">${item.group}</div>`;
      }
      const n = navCount(item);
      html += `
        <a class="nav-item ${item.view === active ? 'is-active' : ''}" href="${item.href}">
          ${icon(item.view)}
          <span>${item.label}</span>
          ${n != null ? `<em class="nav-count">${n}</em>` : ''}
        </a>`;
    });

    const work = RD.data.SESSIONS.filter(s => s.state === 'work' || s.state === 'wait').length;

    return `
      <aside class="rail">
        <div class="brand">
          <div class="brand-mark">C</div>
          <div class="brand-text">
            <div class="brand-name">Cairn</div>
            <div class="brand-sub">个人科研工作台</div>
          </div>
        </div>
        <nav class="nav">${html}</nav>
        <div class="rail-foot">
          <a class="agent-mini" href="#/agent">
            <span class="lamp ${RD.util.lampClass(RD.data.AGENT)}"></span>
            <div class="agent-mini-text">
              <b>${RD.util.lampText(RD.data.AGENT)}</b>
              <span>${work} 个活跃会话</span>
            </div>
          </a>
        </div>
      </aside>`;
  }

  // 桌面壳会在地址后面带 ?shell=desktop，util.js 已经把它记进 localStorage。
  // 注意：这里必须用私有函数，不能再占 RD.shell —— 那是本模块的命名空间。
  function isDesktopShell(){
    try { return localStorage.getItem('rd-shell') === 'desktop'; } catch(e){ return false; }
  }

  // 桌面端专用：一眼看出现在连的是本机还是远端
  function shellBadge(){
    const info = RD.api.info ? RD.api.info() : { desktop: false };
    const host = location.hostname || '';
    const local = info.desktop
      ? info.mode === 'local'
      : (host === '127.0.0.1' || host === 'localhost' || host === '::1');
    return `<span class="shell-chip" title="${local ? '本地服务' : '远程服务'}">
      <span class="shell-dot ${local ? 'is-local' : 'is-remote'}"></span>
      ${local ? '本地' : '远端'}
    </span>`;
  }

  function topbar(){
    return `
      <header class="topbar">
        <button class="proj-switch" id="proj-switch">
          <span class="dot-proj"></span>
          <span id="top-proj">${RD.util.esc(RD.util.proj(RD.state.proj).name)}</span>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M6 9l6 6 6-6"/></svg>
        </button>

        ${isDesktopShell() ? shellBadge() : ''}

        <div class="searchbox" id="searchbox">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><path d="M20 20l-3.5-3.5"/></svg>
          <span>搜索任务、文献、组会、文件…</span>
          <kbd>Ctrl K</kbd>
        </div>

        <div class="topbar-right">
          <button class="icon-btn" id="btn-theme" title="切换主题">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg>
          </button>
          <button class="icon-btn" title="通知" onclick="RD.ui.digest('today')">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor"><path d="M18 8a6 6 0 1 0-12 0c0 7-3 8-3 8h18s-3-1-3-8"/><path d="M13.7 21a2 2 0 0 1-3.4 0"/></svg>
          </button>
          <button class="icon-btn" id="btn-new" title="新建" style="background:var(--accent-soft);color:var(--accent-ink)">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 5v14M5 12h14"/></svg>
          </button>
        </div>
      </header>`;
  }

  function overlays(){
    return `
      <div class="overlay" id="overlay">
        <div class="palette">
          <div class="palette-in">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><path d="M20 20l-3.5-3.5"/></svg>
            <input id="palette-input" placeholder="搜索或输入命令…">
            <kbd style="font-family:var(--mono);font-size:10.5px;color:var(--faint);border:1px solid var(--line);border-radius:3px;padding:1px 5px">Esc</kbd>
          </div>
          <div class="palette-list" id="palette-list"></div>
        </div>
      </div>

      <div class="overlay" id="modal-overlay">
        <div class="modal" id="modal-box"></div>
      </div>`;
  }

  function bind(){
    const ps = RD.util.$('#proj-switch');
    if (ps) ps.addEventListener('click', () => RD.ui.open('project'));

    const sb = RD.util.$('#searchbox');
    if (sb) sb.addEventListener('click', () => RD.ui.open());

    const bt = RD.util.$('#btn-theme');
    if (bt) bt.addEventListener('click', () => {
      const list = RD.data.THEMES;
      const i = list.findIndex(t => t.id === RD.state.theme);
      RD.util.setTheme(list[(i + 1) % list.length].id);
      RD.refresh();
    });

    const bn = RD.util.$('#btn-new');
    if (bn) bn.addEventListener('click', () => RD.ui.open('new'));

    RD.ui.init();
  }

  function mount(view){
    const current = RD.views[view] ? view : 'overview';
    RD.state.view = current;
    // 课题详情页是独立页面，导航里没有 project 这一项，高亮到「课题」
    const active = current === 'project' ? 'projects' : current;

    const app = document.getElementById('app');
    app.innerHTML = `
      <div class="app">
        ${rail(active)}
        <div class="main">
          ${topbar()}
          <main class="view" id="view"></main>
        </div>
      </div>
      ${overlays()}`;

    bind();
    renderView();
  }

  function renderView(){
    const fn = RD.views[RD.state.view];
    const host = document.getElementById('view');
    if (!fn || !host) return;
    host.innerHTML = fn();
    host.scrollTop = 0;
    if (fn.after) fn.after();
  }

  function mountMobile(){
    const app = document.getElementById('app');
    app.innerHTML = `
      <div class="m-shell">
        <header class="m-head">
          <span class="lamp ${RD.util.lampClass(RD.data.AGENT)}"></span>
          <div class="m-head-text">
            <b>Cairn</b>
            <span>手机端 · 局域网</span>
          </div>
          <a class="m-exit" href="/rear">背屏</a>
          <a class="m-exit" href="/">桌面版</a>
        </header>

        <div class="m-body" id="m-view"></div>

        <nav class="m-tabs">
          <button class="m-tab ${RD.state.mobileTab === 'remote' ? 'is-active' : ''}" data-tab="remote">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="2.5" y="4" width="19" height="13" rx="2"/><path d="M8 21h8M12 17v4"/></svg>
            遥控
          </button>
          <button class="m-tab ${RD.state.mobileTab === 'status' ? 'is-active' : ''}" data-tab="status">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="4" y="7" width="16" height="12" rx="3"/><path d="M12 3v4M9 13h.01M15 13h.01"/></svg>
            状态
          </button>
        </nav>
      </div>`;

    RD.util.$$('.m-tab').forEach(btn => {
      btn.addEventListener('click', () => {
        RD.state.mobileTab = btn.dataset.tab;
        RD.util.$$('.m-tab').forEach(b => b.classList.toggle('is-active', b === btn));
        renderMobile();
      });
    });

    renderMobile();
  }

  function renderMobile(){
    const host = document.getElementById('m-view');
    if (host) host.innerHTML = RD.views.mobile();
  }

  /* 数据变化后调用：只重画内容，不重建外壳 */
  function refresh(){
    // 手机端没有 #view，只有 #m-view，得单独重画
    if (document.getElementById('m-view')) { renderMobile(); return; }
    if (!document.getElementById('view')) return;

    const proj = document.getElementById('top-proj');
    if (proj) proj.textContent = RD.util.proj(RD.state.proj).name;

    RD.util.$$('.nav-item').forEach((el, i) => {
      const item = RD.data.NAV[i];
      if (!item) return;
      const n = navCount(item);
      const badge = el.querySelector('.nav-count');
      if (badge && n != null) badge.textContent = n;
    });

    renderView();
  }

  function route(){
    var view = hashView();

    // 视图脚本平时已经全部载入，这里同步渲染，点哪儿就是哪儿。
    // 真遇到没载入的（比如以后新加的页面），等脚本到了再画，
    // 绝不悄悄退回概览——那样看起来就像"点了却跳回首页"。
    if (RD.views[view]) {
      RD.mount(view);
      document.title = titleOf(view);
      return;
    }

    loadView(view).then(function(){
      if (!RD.views[view]) {
        console.warn("[cairn] view not loaded:", view);
        return;
      }
      RD.mount(view);
      document.title = titleOf(view);
    });
  }

  window.addEventListener("hashchange", route);

  return {mount, mountMobile, refresh, renderView, renderMobile, route, hashView};
})();

RD.mount = function(view){ RD.shell.mount(view); };
RD.mountMobile = function(){ RD.shell.mountMobile(); };
RD.refresh = function(){ RD.shell.refresh(); };
RD.route = function(){ RD.shell.route(); };
RD.hashView = function(){ return RD.shell.hashView(); };

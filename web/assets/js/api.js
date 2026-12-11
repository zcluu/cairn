/* ==========================================================================
   api.js —— 后端接口封装 + 启动流程
   页面不再自带数据，统一走 /api/bootstrap。
   桌面壳里页面是本地的，只有接口走远端；base 和令牌由壳在启动时注入，
   网页端保持同源，行为和以前一样。
   ========================================================================== */

window.RD = window.RD || {};

RD.api = (function(){

  let base = '';       // 接口前缀，桌面壳注入；网页端为空表示同源
  let token = '';      // 桌面壳的令牌，网页端走 Cookie
  let mode = 'web';    // local / remote / web
  let desktop = false;
  let ready = null;

  /* 壳启动时把当前入口交给页面：{api, key, mode} */
  function init(){
    if (ready) return ready;
    ready = (async function(){
      const T = window.__TAURI__;
      if (T && T.core && T.core.invoke){
        desktop = true;
        try {
          const b = await T.core.invoke('boot_info');
          base = (b.api || '').replace(/\/+$/, '');
          token = b.key || '';
          mode = b.mode || 'local';
        } catch(e){}
        try { localStorage.setItem('rd-shell', 'desktop'); } catch(e){}
        watchLinks();
      }
      return {base, token, mode, desktop};
    })();
    return ready;
  }

  function isDesktop(){
    return desktop || !!window.__TAURI__ ||
      (function(){ try { return localStorage.getItem('rd-shell') === 'desktop'; } catch(e){ return false; } })();
  }

  function info(){ return {base, token, mode, desktop: isDesktop()}; }

  function authHeaders(extra){
    const h = Object.assign({}, extra || {});
    if (token) h['Authorization'] = 'Bearer ' + token;
    return h;
  }

  async function req(url, opts){
    await init();
    const o = Object.assign({credentials: base ? 'omit' : 'same-origin'}, opts);
    o.headers = authHeaders(o.headers);
    const res = await fetch(base + url, o);
    if (res.status === 401){
      if (isDesktop()) throw new Error('令牌无效，请在桌面端设置里更新令牌');
      location.href = '/login';
      throw new Error('未登录');
    }
    const isJSON = (res.headers.get('content-type') || '').includes('json');
    if (!res.ok){
      let msg = '请求失败（' + res.status + '）';
      if (isJSON){
        try { const j = await res.json(); if (j.error) msg = j.error; } catch(e){}
      }
      throw new Error(msg);
    }
    return isJSON ? res.json() : res.text();
  }

  function post(url, body, opts){
    return req(url, {
      method:'POST',
      headers:{'Content-Type':'application/json'},
      body: JSON.stringify(body || {}),
      keepalive: !!(opts && opts.keepalive)
    });
  }

  /* 需要浏览器直接打开的接口地址（导出、下载），桌面端补上 base 和令牌 */
  function file(url){
    if (!base) return url;
    const sep = url.indexOf('?') >= 0 ? '&' : '?';
    return base + url + (token ? sep + 'key=' + encodeURIComponent(token) : '');
  }

  /* ------------------------------------------------------------ 页面地址
     桌面壳的页面是本地文件，/tasks 这种干净路由不存在，要换回 tasks.html。 */
  function href(url){
    if (!url || !isDesktop()) return url;
    if (url.charAt(0) !== '/' || url.indexOf('//') === 0) return url;

    const q = url.indexOf('?');
    const path = q < 0 ? url : url.slice(0, q);
    const query = q < 0 ? '' : url.slice(q);

    if (path === '/') return 'index.html' + query;
    if (/^\/[A-Za-z0-9_-]+$/.test(path)) return path.slice(1) + '.html' + query;
    return url;
  }

  /* 渲染出来的链接统一改一遍；视图重画频繁，用观察器比每处手写省事 */
  function fixAnchor(a){
    const raw = a.getAttribute('href');
    if (!raw || raw.charAt(0) !== '/' || raw.indexOf('//') === 0) return;
    const next = raw.indexOf('/api/') === 0 ? file(raw) : href(raw);
    if (next && next !== raw) a.setAttribute('href', next);
  }

  function fixLinks(root){
    if (!isDesktop()) return;
    const host = root || document;
    if (host.nodeType === 1 && host.tagName === 'A') fixAnchor(host);
    if (host.querySelectorAll) host.querySelectorAll('a[href^="/"]').forEach(fixAnchor);
  }

  let watching = false;
  function watchLinks(){
    if (watching) return;
    watching = true;
    fixLinks(document);
    if (typeof MutationObserver === 'undefined') return;
    new MutationObserver(function(muts){
      muts.forEach(function(m){
        m.addedNodes.forEach(function(n){
          if (n.nodeType === 1) fixLinks(n);
        });
      });
    }).observe(document.documentElement, {childList:true, subtree:true});
  }

  /* ------------------------------------------------------------ 系统提醒 */
  let alertCursor = -1;
  async function drainAlerts(){
    if (isDesktop() || typeof Notification === 'undefined') return;
    for (;;) {
      const batch = await req('/api/agent/alerts?after=' + alertCursor);
      for (const event of batch.events) {
        if (event.id <= alertCursor) continue;
        notifySession(event);
        alertCursor = event.id;
      }
      alertCursor = batch.cursor;
      if (batch.events.length < 100) return;
    }
  }

  function notifySession(s){
    if (isDesktop()) return; // 桌面端由外壳发系统通知
    if (typeof Notification === 'undefined' || Notification.permission !== 'granted') return;
    const what = s.state === 'wait' ? '等待确认' : s.state === 'done' ? '已完成' : '出错';
    const tool = s.tool || 'agent';
    const prefix = tool + ' · ';
    const full = s.name || '';
    const project = full.indexOf(prefix) === 0 ? full.slice(prefix.length) : full;
    // 标题已经带工具了，正文只写机器 + 项目，别把工具再念一遍
    const place = [s.device, project].filter(Boolean).join(' · ');
    const n = new Notification('Cairn · ' + tool, {
      body: place + ' · ' + what,
      tag: 'cairn-' + s.id
    });
    n.onclick = function(){
      window.focus(); n.close();
      const target = '#/agent?session=' + encodeURIComponent(s.session_id);
      if (location.hash === target) { RD.views.agent.after(); }
      else { location.href = (isDesktop() ? 'index.html' : '/') + target; }
    };
  }

  function askNotify(){
    if (isDesktop()) return;
    if (typeof Notification === 'undefined' || Notification.permission !== 'default') return;
    if (location.pathname === '/mobile') return;
    Notification.requestPermission();
  }

  if (typeof document !== 'undefined'){
    document.addEventListener('pointerdown', askNotify, {once:true});
  }

  /* ------------------------------------------------------------ 全量加载 */
  async function load(){
    const b = await req('/api/bootstrap');

    const sessions = b.sessions || [];
    await drainAlerts().catch(() => {});

    RD.data.PROJECTS     = b.projects  || [];
    RD.data.TASKS        = b.tasks     || [];
    RD.data.MEETINGS     = b.meetings  || [];
    RD.data.DECKS        = b.decks     || [];
    RD.data.SESSIONS     = sessions;
    RD.data.EVENTS       = b.events    || [];
    RD.data.NOTES        = b.notes     || [];
    RD.data.MEETING      = b.meeting   || {days:[1,4], hour:'14:00', paused:false};
    RD.data.FILES        = b.files     || [];
    RD.data.OUTPUTS      = b.outputs   || [];
    RD.data.NOTIFY_RULES = b.rules     || [];
    RD.data.ACTIVITY     = b.activity  || [];
    RD.data.TODAY        = b.today     || '';
    RD.data.AGENT        = b.agent     || 'idle';
    RD.data.DATADIR      = b.data_dir  || './data';
    RD.data.REMOTE       = b.remote    || {};

    const exists = RD.data.PROJECTS.some(p => p.id === RD.state.proj);
    if (!exists){
      RD.state.proj = RD.data.PROJECTS.length ? RD.data.PROJECTS[0].id : '';
    }
    return b;
  }

  /* ------------------------------------------------------------ 重新加载并重画 */
  let reloading = null;
  async function reload(){
    if (reloading) return reloading;
    reloading = (async () => {
      try {
        await load();
        RD.refresh();
      } catch(e){
        RD.ui.toast(e.message);
      } finally {
        reloading = null;
      }
    })();
    return reloading;
  }

  /* ------------------------------------------------------------ 写操作 */
  const toggleTask = id => post('/api/tasks/' + id + '/toggle').then(reload);
  const toggleRule = id => post('/api/notify/rules/' + id + '/toggle').then(reload);

  const jsonReq = (url, method, body) =>
    req(url, {method, headers:{'Content-Type':'application/json'},
      body: body === undefined ? undefined : JSON.stringify(body)}).then(reload);

  const createTask = body => post('/api/tasks', body).then(reload);
  const updateTask = (id, body) => jsonReq('/api/tasks/' + encodeURIComponent(id), 'PUT', body);
  const deleteTask = id => req('/api/tasks/' + encodeURIComponent(id), {method:'DELETE'}).then(reload);
  const createProject = body => post('/api/projects', body).then(reload);
  const deleteProject = id => req('/api/projects/' + encodeURIComponent(id), {method:'DELETE'}).then(reload);
  const createDeck = body => post('/api/decks', body).then(reload);
  const updateDeck = (id, body) => jsonReq('/api/decks/' + encodeURIComponent(id), 'PUT', body);
  const deleteDeck = id => req('/api/decks/' + encodeURIComponent(id), {method:'DELETE'}).then(reload);
  const deleteFile = id => req('/api/files/' + encodeURIComponent(id), {method:'DELETE'}).then(reload);
  const saveSettings = body => post('/api/settings', body).then(reload);
  const testNotify = () => post('/api/notify/test');

  /* 课题与组会 */
  function updateProject(id, body){
    return req('/api/projects/' + encodeURIComponent(id), {method:'PUT',
      headers:{'Content-Type':'application/json'}, body:JSON.stringify(body)}).then(reload);
  }
  const createMeeting = body => post('/api/meetings', body).then(reload);
  const deleteMeeting = id => req('/api/meetings/' + encodeURIComponent(id), {method:'DELETE'}).then(reload);
  const meetingProjects = (id, body) =>
    post('/api/meetings/' + encodeURIComponent(id) + '/projects', body).then(reload);
  const detachMaterial = (id, kind, mid) =>
    req('/api/meetings/' + encodeURIComponent(id) + '/attach?kind=' + encodeURIComponent(kind) +
      '&id=' + encodeURIComponent(mid), {method:'DELETE'}).then(reload);
  const setDeckProject = (id, pid) =>
    req('/api/decks/' + encodeURIComponent(id) + '/project', {method:'PUT',
      headers:{'Content-Type':'application/json'}, body:JSON.stringify({project_id: pid})}).then(reload);
  const setFileProject = (id, pid) =>
    req('/api/files/' + encodeURIComponent(id) + '/project', {method:'PUT',
      headers:{'Content-Type':'application/json'}, body:JSON.stringify({project_id: pid})}).then(reload);

  async function upload(fileObj, meta){
    await init();
    const fd = new FormData();
    fd.append('file', fileObj);
    fd.append('mount', meta.mount || '');
    fd.append('source', meta.source || '');
    fd.append('project_id', meta.project_id || '');
    const res = await fetch(base + '/api/files', {
      method:'POST',
      body:fd,
      credentials: base ? 'omit' : 'same-origin',
      headers: authHeaders()
    });
    if (!res.ok) throw new Error('上传失败');
    await reload();
  }

  /* 人工日志：写正文，可挂组会时段 */
  const createNote = body => post('/api/notes', body).then(reload);
  function updateNote(id, body){
    return req('/api/notes/' + encodeURIComponent(id), {method:'PUT',
      headers:{'Content-Type':'application/json'}, body:JSON.stringify(body)}).then(reload);
  }
  function deleteNote(id){
    return req('/api/notes/' + encodeURIComponent(id), {method:'DELETE'}).then(reload);
  }

  const digest = range => req('/api/digest?range=' + encodeURIComponent(range || 'today'));

  const remote = (action, page) => post('/api/remote', {action, page: page || 0}).then(reload);

  /* ------------------------------------------------------------ SSE */
  let es = null;
  function connect(){
    if (es || typeof EventSource === 'undefined') return;
    init().then(function(){
      es = new EventSource(file('/api/events/stream'));
      es.addEventListener('change', () => {
        clearTimeout(connect.t);
        connect.t = setTimeout(() => { reload(); }, 250);
      });
      es.onerror = () => {
        es.close();
        es = null;
        setTimeout(connect, 3000);
      };
    });
  }

  return {req, post, load, reload, toggleTask, toggleRule,
          createTask, updateTask, deleteTask, createProject, deleteProject,
          createDeck, updateDeck, deleteDeck, deleteFile, saveSettings, testNotify,
          updateProject, createMeeting, deleteMeeting, meetingProjects, detachMaterial,
          setDeckProject, setFileProject,
          createNote, updateNote, deleteNote,
          upload, digest, remote, connect,
          init, file, href, isDesktop, info, fixLinks, watchLinks};
})();

/* 页面地址：桌面端自动换成对应的 .html，网页端原样 */
RD.href = function(url){ return RD.api.href(url); };

/* 桌面壳切换本地 / 远程后，重新问一次入口再刷新 */
(function(){
  const T = window.__TAURI__;
  if (T && T.event && T.event.listen){
    T.event.listen('boot-changed', function(){ location.reload(); });
  }
})();

/* ==========================================================================
   启动：先拉数据，再渲染
   ========================================================================== */
RD.boot = async function(view){
  try {
    await RD.api.load();
    RD.mount(view);
    RD.api.connect();
  } catch(e){
    const app = document.getElementById('app');
    app.innerHTML = `
      <div style="display:grid;place-items:center;height:100vh;font-family:var(--sans);color:var(--muted)">
        <div style="text-align:center">
          <div style="font-size:15px;color:var(--ink);margin-bottom:6px">加载失败</div>
          <div style="font-size:13px">${RD.util.esc(e.message)}</div>
          <div style="font-size:12px;margin-top:14px">${RD.api.isDesktop()
            ? '检查桌面端设置里的入口和令牌'
            : `<a href="${RD.href('/login')}">重新登录</a>`}</div>
        </div>
      </div>`;
  }
};

RD.bootMobile = async function(){
  try {
    await RD.api.load();
    RD.mountMobile();
    RD.api.connect();
  } catch(e){
    document.getElementById('app').innerHTML =
      '<div style="padding:40px 20px;text-align:center;color:var(--muted);font-size:13px">' +
      RD.util.esc(e.message) + '</div>';
  }
};

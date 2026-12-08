/* ==========================================================================
   api.js —— 后端接口封装 + 启动流程
   页面不再自带数据，统一走 /api/bootstrap。
   ========================================================================== */

window.RD = window.RD || {};

RD.api = (function(){

  async function req(url, opts){
    const res = await fetch(url, Object.assign({credentials:'same-origin'}, opts));
    if (res.status === 401){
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

  function post(url, body){
    return req(url, {
      method:'POST',
      headers:{'Content-Type':'application/json'},
      body: JSON.stringify(body || {})
    });
  }

  /* ------------------------------------------------------------ 系统提醒 */
  let seenStates = null;
  const notedAt = new Map();

  function notifySession(s){
    if (window.__TAURI__ || window.__TAURI_INTERNALS__) return; // 桌面端由外壳发系统通知
    if (typeof Notification === 'undefined' || Notification.permission !== 'granted') return;
    const now = Date.now();
    if (s.state === 'wait' && now - (notedAt.get(s.id) || 0) < 30000) return;
    notedAt.set(s.id, now);
    const what = s.state === 'wait' ? '等待确认' : '出错';
    const n = new Notification('Cairn · ' + (s.tool || 'agent'), {
      body: (s.name || '') + ' · ' + what,
      tag: 'cairn-' + s.id
    });
    n.onclick = function(){ window.focus(); n.close(); };
  }

  function askNotify(){
    if (window.__TAURI__ || window.__TAURI_INTERNALS__) return;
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
    if (seenStates){
      sessions.forEach(s => {
        const was = seenStates.get(s.id);
        if (was && was !== s.state && (s.state === 'wait' || s.state === 'err')) notifySession(s);
      });
    }
    seenStates = new Map(sessions.map(s => [s.id, s.state]));

    RD.data.PROJECTS     = b.projects  || [];
    RD.data.TASKS        = b.tasks     || [];
    RD.data.MEETINGS     = b.meetings  || [];
    RD.data.DECKS        = b.decks     || [];
    RD.data.SESSIONS     = sessions;
    RD.data.EVENTS       = b.events    || [];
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

  const createTask = body => post('/api/tasks', body).then(reload);
  const createProject = body => post('/api/projects', body).then(reload);
  const createDeck = body => post('/api/decks', body).then(reload);
  const saveSettings = body => post('/api/settings', body).then(reload);
  const testNotify = () => post('/api/notify/test');

  async function upload(file, meta){
    const fd = new FormData();
    fd.append('file', file);
    fd.append('mount', meta.mount || '');
    fd.append('source', meta.source || '');
    const res = await fetch('/api/files', {method:'POST', body:fd, credentials:'same-origin'});
    if (!res.ok) throw new Error('上传失败');
    await reload();
  }

  const digest = range => req('/api/digest?range=' + encodeURIComponent(range || 'today'));

  const remote = (action, page) => post('/api/remote', {action, page: page || 0}).then(reload);

  /* ------------------------------------------------------------ SSE */
  let es = null;
  function connect(){
    if (es || typeof EventSource === 'undefined') return;
    es = new EventSource('/api/events/stream');
    es.addEventListener('change', () => {
      clearTimeout(connect.t);
      connect.t = setTimeout(() => { reload(); }, 250);
    });
    es.onerror = () => {
      es.close();
      es = null;
      setTimeout(connect, 3000);
    };
  }

  return {req, post, load, reload, toggleTask, toggleRule,
          createTask, createProject, createDeck, saveSettings, testNotify,
          upload, digest, remote, connect};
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
          <div style="font-size:12px;margin-top:14px"><a href="/login">重新登录</a></div>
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

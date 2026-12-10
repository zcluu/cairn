/* ==========================================================================
   views/settings.js —— 设置
   外观 / 通知规则 / MCP 接入 / 存储 / 活动日志 / 关于
   ========================================================================== */

RD.views.settings = function(){
  const TABS = ['general','notify','mcp','storage','activity','about'];
  const hash = location.hash.replace('#', '');
  const tab = TABS.indexOf(hash) >= 0 ? hash : (RD.state.setTab || 'general');

  const body = {
    general:  setGeneral,
    notify:   setNotify,
    mcp:      setMcp,
    storage:  setStorage,
    activity: setActivity,
    about:    setAbout
  }[tab] || setGeneral;

  return `
  <div class="view-inner">
    <div class="page-head">
      <div>
        <div class="page-title">设置</div>
        <div class="page-sub">一套 token 管所有端 · 一套通知规则管所有提醒 · 一个 MCP 管所有工具</div>
      </div>
    </div>

    <div class="panel">
      <div class="set-grid">
        <div class="set-nav">
          <a class="${tab === 'general'  ? 'is-on' : ''}" onclick="setSetTab('general')">外观</a>
          <a class="${tab === 'notify'   ? 'is-on' : ''}" onclick="setSetTab('notify')">通知规则</a>
          <a class="${tab === 'mcp'      ? 'is-on' : ''}" onclick="setSetTab('mcp')">MCP 接入</a>
          <a class="${tab === 'storage'  ? 'is-on' : ''}" onclick="setSetTab('storage')">存储</a>
          <a class="${tab === 'activity' ? 'is-on' : ''}" onclick="setSetTab('activity')">活动日志</a>
          <a class="${tab === 'about'    ? 'is-on' : ''}" onclick="setSetTab('about')">关于</a>
        </div>
        <div class="set-body">${body()}</div>
      </div>
    </div>
  </div>`;
};

/* 渲染后填充异步数据（渠道配置） */
RD.views.settings.after = function(){
  const hash = location.hash.replace('#', '');
  const tab = ['general','notify','mcp','storage','activity','about'].indexOf(hash) >= 0
    ? hash : (RD.state.setTab || 'general');
  if (tab !== 'notify') {
    if (tab === 'general') {
      RD.api.req('/api/settings').then(s => {
        const el = document.getElementById('s-token');
        if (el) el.value = s.token || '';
        const days = (s.meeting_days || '1,4').split(',').map(x => x.trim());
        ['1','2','3','4','5','6','0'].forEach(d => {
          const box = document.getElementById('s-day-' + d);
          if (box) box.checked = days.indexOf(d) >= 0;
        });
        const h = document.getElementById('s-meeting-hour');
        if (h) h.value = s.meeting_hour || '14:00';
      }).catch(() => {});
    }
    return;
  }
  RD.api.req('/api/settings').then(s => {
    const set = (id, v) => { const el = document.getElementById(id); if (el) el.value = v || ''; };
    set('s-dingtalk', s.dingtalk_webhook);
    set('s-secret', s.dingtalk_secret);
    set('s-smtp-host', s.smtp_host);
    set('s-smtp-port', s.smtp_port || '465');
    set('s-smtp-user', s.smtp_user);
    set('s-smtp-pass', s.smtp_pass);
    set('s-smtp-to', s.smtp_to);
  }).catch(() => {});
};

function setSetTab(tab){
  RD.state.setTab = tab;
  location.hash = tab;
  RD.refresh();
}

function toggleSwitch(el, fn){
  el.classList.toggle('is-on');
  if (fn) fn();
}

function applyTheme(id){
  RD.util.setTheme(id);
  RD.refresh();
}

/* ---------------------------------------------------------------- 外观 */
function setGeneral(){
  const U = RD.util, D = RD.data;

  return `
    <div>
      <div class="set-sec-title">外观</div>
      <div class="field">
        <div class="field-label">主题</div>
        <div class="field-ctl">
          <div class="theme-row">
            ${D.THEMES.map(t => `
              <div class="theme-opt ${RD.state.theme === t.id ? 'is-on' : ''}" onclick="applyTheme('${t.id}')">
                <span class="theme-dot" style="background:${t.color}"></span>${t.name}
              </div>`).join('')}
          </div>
        </div>
      </div>
      <div class="field">
        <div class="field-label">默认课题</div>
        <div class="field-ctl">
          <select class="inp" style="max-width:220px" onchange="RD.util.setProject(this.value);RD.refresh()">
            ${D.PROJECTS.map(p => `<option value="${p.id}" ${p.id === RD.state.proj ? 'selected' : ''}>${U.esc(p.name)}</option>`).join('')}
          </select>
        </div>
      </div>
    </div>

    <div>
      <div class="set-sec-title">组会安排</div>
      <div class="small muted" style="margin-bottom:10px">
        定好每周哪几天开会，系统会自动补出未来的组会时段。做 PPT 时可以说「用某次组会的资料」。
      </div>
      <div class="field">
        <div class="field-label">开会日</div>
        <div class="field-ctl" style="flex-wrap:wrap;gap:10px">
          ${[['1','一'],['2','二'],['3','三'],['4','四'],['5','五'],['6','六'],['0','日']].map(([d,label]) =>
            `<label style="display:flex;align-items:center;gap:4px;font-size:12.5px">
              <input type="checkbox" id="s-day-${d}" ${d==='1'||d==='4'?'checked':''}> 周${label}</label>`).join('')}
        </div>
      </div>
      <div class="field">
        <div class="field-label">开会时间</div>
        <div class="field-ctl">
          <input class="inp is-mono" id="s-meeting-hour" value="14:00" style="max-width:100px" placeholder="14:00">
          <button class="btn is-mini is-primary" onclick="saveMeeting()">保存组会安排</button>
        </div>
      </div>
    </div>

    <div>
      <div class="set-sec-title">访问</div>
      <div class="field">
        <div class="field-label">访问令牌</div>
        <div class="field-ctl">
          <input class="inp is-mono" id="s-token" value="加载中…" readonly>
          <button class="btn is-mini" onclick="copyText(document.getElementById('s-token').value)">复制</button>
          <button class="btn is-mini" onclick="rotateToken()">换一个</button>
        </div>
      </div>
      <div class="field">
        <div class="field-label">重新登录</div>
        <div class="field-ctl">
          <span class="small faint">换令牌后浏览器、桌面端、MCP 都要用新的</span>
          ${RD.api.isDesktop() ? '' : `<button class="btn is-mini" onclick="RD.api.post('/api/logout').then(()=>location.href=RD.href('/login'))">退出登录</button>`}
        </div>
      </div>
      <div class="field">
        <div class="field-label">监听地址</div>
        <div class="field-ctl"><input class="inp is-mono" value="${U.esc(RD.api.info().base || location.origin)}" readonly></div>
      </div>
      <div class="field">
        <div class="field-label">局域网访问</div>
        <div class="field-ctl">
          ${(() => {
            let host = location.hostname;
            try { host = new URL(RD.api.info().base || location.origin).hostname; } catch(e){}
            const local = ['127.0.0.1','localhost','::1'].indexOf(host) >= 0;
            return local
              ? '<span class="chip is-line">仅本机</span><span class="small muted">手机端与背屏需要改用 -addr 0.0.0.0:20114 启动</span>'
              : '<span class="badge is-green">已开放</span><span class="small muted">同网段的手机可直接访问</span>';
          })()}
        </div>
      </div>
    </div>`;
}

/* ---------------------------------------------------------------- 通知规则 */
function setNotify(){
  const U = RD.util, D = RD.data;

  return `
    <div>
      <div class="set-sec-title">规则</div>
      <div class="small muted" style="margin-bottom:10px">
        所有提醒集中在这一张表里，到点由服务端定时器触发。
      </div>
      <div class="panel" style="box-shadow:none">
        <div class="panel-body flush">
          <table class="table">
            <thead>
              <tr><th>规则</th><th>触发</th><th>时间</th><th>渠道</th><th style="width:56px">启用</th></tr>
            </thead>
            <tbody>
              ${D.NOTIFY_RULES.map(r => `
                <tr>
                  <td><b style="color:var(--ink)">${U.esc(r.name)}</b></td>
                  <td class="small muted">${U.esc(r.trigger)}</td>
                  <td class="mono faint">${U.esc(r.at)}</td>
                  <td>${r.ch.map(c => `<span class="chip is-line" style="margin-right:4px">${U.esc(c)}</span>`).join('')}</td>
                  <td>
                    <div class="switch ${r.on ? 'is-on' : ''}"
                         onclick="toggleSwitch(this, () => RD.api.toggleRule('${r.id}'))"></div>
                  </td>
                </tr>`).join('')}
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <div>
      <div class="set-sec-title">渠道</div>
      <div class="callout" style="margin-bottom:12px;font-size:12px">
        钉钉和邮件配一个就能发，两个都配就都发；没配的渠道自动跳过，不会拖住另一个。
      </div>
      <div class="field">
        <div class="field-label">钉钉 Webhook</div>
        <div class="field-ctl"><input class="inp is-mono" id="s-dingtalk" placeholder="https://oapi.dingtalk.com/robot/send?access_token=…"></div>
      </div>
      <div class="field">
        <div class="field-label">加签密钥</div>
        <div class="field-ctl"><input class="inp is-mono" id="s-secret" placeholder="SEC…"></div>
      </div>
      <div class="field">
        <div class="field-label">SMTP 服务器</div>
        <div class="field-ctl">
          <input class="inp is-mono" id="s-smtp-host" placeholder="smtp.qq.com">
          <input class="inp is-mono" id="s-smtp-port" placeholder="465" style="max-width:88px">
        </div>
      </div>
      <div class="field">
        <div class="field-label">发件账号</div>
        <div class="field-ctl"><input class="inp is-mono" id="s-smtp-user" placeholder="you@example.com"></div>
      </div>
      <div class="field">
        <div class="field-label">授权码</div>
        <div class="field-ctl"><input class="inp is-mono" id="s-smtp-pass" type="password" placeholder="邮箱的 SMTP 授权码"></div>
      </div>
      <div class="field">
        <div class="field-label">收件人</div>
        <div class="field-ctl"><input class="inp is-mono" id="s-smtp-to" placeholder="逗号分隔多人"></div>
      </div>
      <div class="field">
        <div class="field-label">操作</div>
        <div class="field-ctl">
          <button class="btn is-mini is-primary" onclick="saveChannels()">保存</button>
          <button class="btn is-mini" onclick="testNotify()">发一条试试</button>
        </div>
      </div>
    </div>`;
}

function saveChannels(){
  const v = id => { const el = document.getElementById(id); return el ? el.value.trim() : ''; };
  // 顺手把 "smtp.qq.com:465" 拆开，服务器和端口各归各位
  const raw = v('s-smtp-host');
  const m = raw.match(/^(.*):(\d+)$/);
  RD.api.saveSettings({
    dingtalk_webhook: v('s-dingtalk'),
    dingtalk_secret:  v('s-secret'),
    smtp_host:        m ? m[1] : raw,
    smtp_port:        m ? m[2] : (v('s-smtp-port') || '465'),
    smtp_user:        v('s-smtp-user'),
    smtp_pass:        v('s-smtp-pass'),
    smtp_to:          v('s-smtp-to')
  }).then(() => RD.ui.toast('已保存')).catch(e => RD.ui.toast(e.message));
}

function saveMeeting(){
  const days = ['1','2','3','4','5','6','0'].filter(d => {
    const el = document.getElementById('s-day-' + d);
    return el && el.checked;
  });
  if (!days.length) return RD.ui.toast('至少选一个开会日');
  const h = document.getElementById('s-meeting-hour');
  const hour = h ? h.value.trim() : '14:00';
  if (!/^\d{1,2}:\d{2}$/.test(hour)) return RD.ui.toast('时间格式应为 14:00');
  RD.api.saveSettings({meeting_days: days.join(','), meeting_hour: hour})
    .then(() => RD.ui.toast('已保存，未来的组会时段已更新'))
    .catch(e => RD.ui.toast(e.message));
}

function testNotify(){
  RD.api.testNotify().then(res => {
    if (res['提示']) return RD.ui.toast(res['提示']);
    const lines = Object.keys(res).map(k => k + ' ' + res[k]);
    RD.ui.toast(lines.length ? lines.join(' · ') : '没有可用的渠道');
  }).catch(e => RD.ui.toast(e.message));
}

/* ---------------------------------------------------------------- MCP */
function setMcp(){
  const U = RD.util;
  const groups = [
    {prefix:'sys_',      tools:['sys_guide','sys_digest']},
    {prefix:'project_',  tools:['project_list']},
    {prefix:'task_',     tools:['task_today','task_list','task_get','task_create','task_update','task_edit','task_note_add','task_notes','task_archive']},
    {prefix:'reminder_', tools:['reminder_create','reminder_list','reminder_cancel']},
    {prefix:'deck_',     tools:['deck_list','deck_create','deck_read','deck_update','deck_slides','deck_slide_read','deck_slide_write','deck_slide_delete','deck_notes','deck_export','deck_delete','deck_history','deck_diff','deck_restore']},
    {prefix:'meeting_',  tools:['meeting_list','meeting_read','meeting_skip','meeting_reschedule','meeting_attach','meeting_files','meeting_archive','meeting_materials']},
    {prefix:'note_',     tools:['note_append','note_list','note_read','note_update','note_delete']},
    {prefix:'lib_',      tools:['lib_list','lib_read']},
    {prefix:'file_',     tools:['file_list','file_upload','file_upload_ticket','file_delete']},
    {prefix:'agent_',    tools:['agent_status','agent_sessions']},
    {prefix:'旧名(兼容)', tools:['guide','digest','log_append','download_period','list_items','read_item','create_upload','task_timeline','deck_write_page','meeting_current']}
  ];
  const total = groups.reduce((n, g) => n + g.tools.length, 0);
  const endpoint = (RD.api.info().base || location.origin) + '/mcp';

  return `
    <div>
      <div class="set-sec-title">服务地址</div>
      <div class="small muted" style="margin-bottom:10px">
        一个 server 统一管所有工具，AI 端只配一次。
      </div>
      <div class="field">
        <div class="field-label">HTTP 端点</div>
        <div class="field-ctl">
          <input class="inp is-mono" value="${U.esc(endpoint)}" readonly>
          <button class="btn is-mini" onclick="copyText('${U.esc(endpoint)}')">复制</button>
        </div>
      </div>
      <div class="field">
        <div class="field-label">工具数</div>
        <div class="field-ctl"><span class="mono">${total}</span><span class="small faint">个，按前缀分组</span></div>
      </div>
      <div class="field">
        <div class="field-label">鉴权</div>
        <div class="field-ctl"><span class="small muted">Bearer 令牌，脚本从本机 <span class="mono">~/.cairn/hook.json</span> 读，不写进客户端配置</span></div>
      </div>
    </div>

    <div>
      <div class="set-sec-title">工具清单</div>
      <div class="panel" style="box-shadow:none">
        <div class="panel-body flush">
          <table class="table">
            <thead><tr><th style="width:110px">前缀</th><th>工具</th></tr></thead>
            <tbody>
              ${groups.map(g => `
                <tr>
                  <td class="mono" style="color:var(--accent-ink)">${g.prefix || '—'}</td>
                  <td>${g.tools.map(t => `<span class="chip is-line" style="margin:0 4px 4px 0">${U.esc(t)}</span>`).join('')}</td>
                </tr>`).join('')}
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <div>
      <div class="set-sec-title">接入片段</div>
      <div class="small muted" style="margin-bottom:10px">
        客户端只填脚本路径，令牌留在本机 ~/.cairn/hook.json，换令牌不用改配置。<br>
        CodeBuddy 写进 <span class="mono">~/.codebuddy/.mcp.json</span>（不是 settings.json），
        Codex 写进 <span class="mono">~/.codex/config.toml</span> 的 <span class="mono">[mcp_servers.*]</span>，
        或者用 <span class="mono">codebuddy mcp add --scope user</span>。
      </div>
      <div class="panel" style="box-shadow:none">
        <div class="panel-body">
          <pre class="mono" style="margin:0;white-space:pre-wrap;line-height:1.7;color:var(--body)">{
  "mcpServers": {
    "cairn": {
      "command": "python",
      "args": ["&lt;HOME&gt;/.cairn/cairn_mcp.py"]
    },
    "cairn-key": {
      "command": "python",
      "args": ["&lt;HOME&gt;/.cairn/cairn_key.py"]
    }
  }
}</pre>
        </div>
      </div>
    </div>`;
}

function copyText(text){
  navigator.clipboard.writeText(text).then(() => RD.ui.toast('已复制')).catch(() => RD.ui.toast('复制失败'));
}

function rotateToken(){
  if (!confirm('换一个令牌？\n\n旧令牌立刻失效：浏览器要重新登录，桌面端要重填，MCP 要更新 ~/.cairn/hook.json。')) return;
  RD.api.post('/api/token/rotate').then(res => {
    const el = document.getElementById('s-token');
    if (el) el.value = res.token;
    RD.ui.toast('已换新令牌，旧令牌失效');
  }).catch(e => RD.ui.toast(e.message));
}

/* ---------------------------------------------------------------- 存储 */
function setStorage(){
  const D = RD.data;
  return `
    <div>
      <div class="set-sec-title">位置</div>
      <div class="field">
        <div class="field-label">数据目录</div>
        <div class="field-ctl"><input class="inp is-mono" value="${RD.util.esc(D.DATADIR)}" readonly></div>
      </div>
      <div class="field">
        <div class="field-label">数据库</div>
        <div class="field-ctl"><span class="mono">research.db</span><span class="small faint">SQLite · WAL</span></div>
      </div>
      <div class="field">
        <div class="field-label">文件库</div>
        <div class="field-ctl"><span class="mono">${D.FILES.length}</span><span class="small faint">个文件 · 按内容哈希存储</span></div>
      </div>
    </div>

    <div>
      <div class="set-sec-title">备份</div>
      <div class="field">
        <div class="field-label">手动备份</div>
        <div class="field-ctl">
          <button class="btn is-mini" onclick="RD.ui.toast('直接复制数据目录即可，SQLite 已开 WAL')">怎么做</button>
        </div>
      </div>
      <div class="field">
        <div class="field-label">上传文件</div>
        <div class="field-ctl"><button class="btn is-mini" onclick="RD.ui.pickFile()">选择文件</button></div>
      </div>
    </div>`;
}

/* ---------------------------------------------------------------- 活动日志 */
function setActivity(){
  const U = RD.util, D = RD.data;

  const typeMeta = {
    view:   {label:'浏览', cls:''},
    edit:   {label:'编辑', cls:'is-accent'},
    upload: {label:'上传', cls:'is-green'},
    task:   {label:'任务', cls:'is-amber'},
    deck:   {label:'deck', cls:'is-accent'},
    agent:  {label:'Agent', cls:'is-accent'},
    notify: {label:'通知', cls:'is-green'}
  };

  return `
    <div>
      <div class="set-sec-title">活动日志</div>
      <div class="small muted" style="margin-bottom:10px">
        审计（谁改了什么）与访问统计（谁看了什么）合并成一张表，按类型筛选即可还原两种视图。
      </div>

      <div style="display:flex;gap:6px;margin-bottom:10px;flex-wrap:wrap">
        <span class="chip is-line" style="border-color:var(--accent);color:var(--accent-ink)">全部</span>
        <span class="chip is-line">浏览</span>
        <span class="chip is-line">编辑</span>
        <span class="chip is-line">上传</span>
        <span class="chip is-line">Agent</span>
        <span class="chip is-line">通知</span>
      </div>

      <div class="panel" style="box-shadow:none">
        <div class="panel-body flush">
          <table class="table">
            <thead><tr><th style="width:96px">时间</th><th style="width:64px">类型</th><th>对象</th><th>详情</th><th style="width:88px">来源</th></tr></thead>
            <tbody>
              ${D.ACTIVITY.map(a => {
                const m = typeMeta[a.type] || {label:a.type, cls:''};
                return `
                <tr>
                  <td class="mono faint" style="font-size:11px">${U.esc(a.t)}</td>
                  <td><span class="badge ${m.cls}">${m.label}</span></td>
                  <td style="color:var(--ink)">${U.esc(a.obj)}</td>
                  <td class="small muted">${U.esc(a.detail)}</td>
                  <td class="mono faint" style="font-size:11px">${U.esc(a.from)}</td>
                </tr>`;
              }).join('') || '<tr><td colspan="5" class="empty">还没有记录</td></tr>'}
            </tbody>
          </table>
        </div>
      </div>
      <div style="margin-top:10px;font-size:11.5px;color:var(--faint)">保留最近 200 条。</div>
    </div>`;
}

/* ---------------------------------------------------------------- 关于 */
function setAbout(){
  return `
    <div>
      <div class="set-sec-title">版本</div>
      <div class="field"><div class="field-label">当前版本</div><div class="field-ctl"><span class="mono">v0.1.0</span></div></div>
      <div class="field"><div class="field-label">服务</div><div class="field-ctl"><span class="mono faint">researchd · 单二进制</span></div></div>
      <div class="field"><div class="field-label">数据模型</div><div class="field-ctl"><span class="small muted">Project / Task / Period / Deck / Event / Asset</span></div></div>
      <div class="field"><div class="field-label">前端</div><div class="field-ctl"><span class="small muted">多页静态站点，内嵌进二进制</span></div></div>
    </div>`;
}

/* ==========================================================================
   views/agent.js —— Agent 会话
   数据来自 /api/bootstrap，状态由 hook 推送更新（SSE 会自动刷新）。
   ========================================================================== */

RD.views.agent = function(){
  const U = RD.util, D = RD.data;

  const active = D.SESSIONS.filter(s => s.state === 'work' || s.state === 'wait');
  const totalTokens = D.SESSIONS.reduce((n, s) => n + parseFloat(s.tokens || '0'), 0);

  return `
  <div class="view-inner">
    <div class="page-head">
      <div>
        <div class="page-title">Agent</div>
        <div class="page-sub">hook 采集 · 托盘与手机端共用这一份状态</div>
      </div>
      <div class="spacer"></div>
      ${RD.api.isDesktop() ? '' : '<a class="btn" href="/mobile">手机端</a>'}
    </div>

    <div class="agent-hero">
      <div class="metric">
        <div class="metric-label">当前状态</div>
        <div style="display:flex;align-items:center;gap:9px;margin-top:6px">
          <span class="lamp ${U.lampClass(D.AGENT)}"></span>
          <span style="font-size:17px;font-weight:650;color:var(--ink)">${U.lampText(D.AGENT)}</span>
        </div>
        <div class="metric-sub" style="margin-top:4px">${active.length} 个活跃会话</div>
      </div>
      <div class="metric">
        <div class="metric-label">会话总数</div>
        <div class="metric-value">${D.SESSIONS.length}</div>
        <div class="metric-sub">本机所有工具</div>
      </div>
      <div class="metric">
        <div class="metric-label">Token 消耗</div>
        <div class="metric-value">${totalTokens ? totalTokens.toFixed(1) : 0}<small>k</small></div>
        <div class="metric-sub">按会话累加</div>
      </div>
    </div>

    <div class="panel">
      <div class="panel-head">
        <div class="panel-title">会话<span class="cnt">${D.SESSIONS.length}</span></div>
        <div class="panel-actions"><span class="small faint">hook 推送后自动刷新</span></div>
      </div>
      <div class="panel-body flush">
        <div class="sess-list">
          ${D.SESSIONS.map(s => `
            <div class="sess-row" data-session-id="${U.esc(s.id)}" tabindex="-1">
              <span class="lamp ${U.lampClass(s.state)}"></span>
              <div style="min-width:0">
                <div class="sess-name">${U.esc(s.name)}</div>
                <div class="sess-cmd">${U.esc(s.cmd)}</div>
                <div class="sess-last">最近调度 ${U.esc(s.last || '—')}</div>
              </div>
              <span class="badge ${s.state === 'work' ? 'is-green' : s.state === 'wait' ? 'is-amber' : s.state === 'err' ? 'is-red' : ''}">${U.lampText(s.state)}</span>
              <div style="text-align:right;min-width:96px">
                <div class="mono" style="font-size:12px;color:var(--ink)">${U.esc(s.dur || '—')}</div>
                <div class="faint" style="font-size:10.5px">${U.esc(s.tokens || '—')} tokens</div>
              </div>
            </div>`).join('') || '<div class="empty">还没有会话，接入 hook 后会自动出现</div>'}
        </div>
      </div>
    </div>

    <div class="grid-2-1">
      <div class="panel">
        <div class="panel-head"><div class="panel-title">接入方式</div></div>
        <div class="panel-body">
          <div class="small muted" style="margin-bottom:10px">在 agent 的 hook 里调一次这个接口即可，不需要端口扫描或文件轮询。</div>
          <pre class="mono" style="margin:0;white-space:pre-wrap;line-height:1.7;color:var(--body)">curl -X POST ${U.esc(RD.api.info().base || location.origin)}/api/agent/hook \\
  -H "Authorization: Bearer &lt;token&gt;" \\
  -d '{"tool":"claude-code","name":"重构 store 层","state":"work"}'</pre>
          <div class="small faint" style="margin-top:10px">state 取值：work / wait / done / err / idle</div>
        </div>
      </div>

      <div class="panel">
        <div class="panel-head"><div class="panel-title">呈现端</div></div>
        <div class="panel-body" style="display:flex;flex-direction:column;gap:10px;font-size:12.5px">
          <div style="display:flex;align-items:center;gap:8px"><span class="lamp is-done"></span><span>桌面网页</span><span class="faint" style="margin-left:auto">当前</span></div>
          ${RD.api.isDesktop() ? '' : '<div style="display:flex;align-items:center;gap:8px"><span class="lamp is-done"></span><a href="/mobile">手机端 /mobile</a><span class="faint" style="margin-left:auto">已连接</span></div>'}
          <div style="display:flex;align-items:center;gap:8px"><span class="lamp is-done"></span><span>SSE 推送</span><span class="faint" style="margin-left:auto">实时</span></div>
          <div style="display:flex;align-items:center;gap:8px"><span class="lamp is-idle"></span><span>钉钉</span><span class="faint" style="margin-left:auto">在设置里配置</span></div>
          <hr class="rule">
          <div class="small faint">四处读的是同一个状态对象，不存在同步问题。</div>
        </div>
      </div>
    </div>
  </div>`;
};

RD.views.agent.after = function(){
  const id = new URLSearchParams(location.hash.split('?')[1] || '').get('session');
  if (!id) return;
  const row = Array.from(document.querySelectorAll('[data-session-id]')).find(el => el.dataset.sessionId === id);
  if (!row) return;
  row.scrollIntoView({block:'center'});
  row.focus({preventScroll:true});
  row.classList.add('is-notified');
  setTimeout(() => row.classList.remove('is-notified'), 4000);
};

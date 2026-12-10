/* ==========================================================================
   views/overview.js —— 概览
   ========================================================================== */

RD.views.overview = function(){
  const U = RD.util, D = RD.data;
  const p = U.proj(RD.state.proj);

  const open  = D.TASKS.filter(t => t.pid === p.id && t.status !== 'done');
  const done  = D.TASKS.filter(t => t.pid === p.id && t.status === 'done');
  const today = open.filter(t => t.due === U.today() || t.late);
  const pct   = Math.round(done.length / Math.max(1, done.length + open.length) * 100);

  const next = D.MEETINGS.find(m => m.state === 'upcoming' && (!m.pid || !p.id || m.pid === p.id));
  const hour = (D.MEETING && D.MEETING.hour) || '14:00';
  const nextDays = next ? U.daysUntil(next.date) : null;

  const working = D.SESSIONS.filter(s => s.state === 'work' || s.state === 'wait');
  const top = working[0] || D.SESSIONS[0];

  return `
  <div class="view-inner">

    <div class="hero">
      <div class="hero-main">
        <div class="hero-kicker">${U.esc(p.stage)} · ${U.esc(p.role || '主研')}</div>
        <div class="hero-title">${U.esc(p.name)}</div>
        <div class="hero-meta">
          <span>我的角色：${U.esc(p.role || '负责人')}</span>
          <span>进行中 ${open.length} 项</span>
          <span>已完成 ${done.length} 项</span>
        </div>
      </div>
      <div class="hero-right">
        <a class="btn" href="/tasks">看板</a>
        <button class="btn is-primary" onclick="RD.ui.openNew('task')">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 5v14M5 12h14"/></svg>
          新建任务
        </button>
      </div>
    </div>

    <div class="grid-4">
      <div class="metric">
        <div class="metric-label">今日待办</div>
        <div class="metric-value">${today.length}<small>/ ${open.length}</small></div>
        <div class="metric-sub">${open.filter(t => t.late).length} 项已逾期</div>
      </div>
      <div class="metric">
        <div class="metric-label">完成率</div>
        <div class="metric-value">${pct}<small>%</small></div>
        <div class="metric-sub">已完成 ${done.length} / 共 ${done.length + open.length}</div>
      </div>
      <div class="metric">
        <div class="metric-label">下次组会</div>
        <div class="metric-value">${next ? Math.max(0, nextDays) : '—'}<small>${next ? '天后' : ''}</small></div>
        <div class="metric-sub">${next ? U.md(next.date) + ' ' + U.weekday(next.date) + ' ' + hour : '未安排'}</div>
      </div>
      <div class="metric">
        <div class="metric-label">Agent 会话</div>
        <div class="metric-value">${working.length}<small>个活跃</small></div>
        <div class="metric-sub">共 ${D.SESSIONS.length} 个 · 当前会话 ${top ? U.esc(top.dur || '—') : '—'}</div>
      </div>
    </div>

    <div class="grid-2-1">
      <div class="stack">

        <div class="panel">
          <div class="panel-head">
            <div class="panel-title">今日要做的<span class="cnt">${today.length}</span></div>
            <div class="panel-actions"><a class="btn is-ghost is-mini" href="/tasks">全部任务</a></div>
          </div>
          <div class="panel-body flush">
            ${today.length ? today.map(taskRow).join('') : '<div class="empty">今天没有到期的任务</div>'}
          </div>
        </div>

        <div class="panel">
          <div class="panel-head">
            <div class="panel-title">科研动态</div>
            <div class="panel-actions">
              <button class="btn is-ghost is-mini" onclick="RD.ui.digest('today')">生成汇总</button>
            </div>
          </div>
          <div class="panel-body">
            ${D.EVENTS.length ? `
            <ul class="timeline">
              ${D.EVENTS.slice(0, 6).map(e => `
                <li class="${e.cls}">
                  <div class="t-time">${U.esc(e.t)}</div>
                  <div class="t-text">${U.esc(e.text)}</div>
                </li>`).join('')}
            </ul>` : '<div class="empty">还没有记录</div>'}
          </div>
        </div>

      </div>

      <div class="stack">

        <div class="panel">
          <div class="panel-head">
            <div class="panel-title">Agent 实时</div>
            <div class="panel-actions"><span class="lamp ${U.lampClass(D.AGENT)}"></span></div>
          </div>
          <div class="panel-body">
            <div class="agent-card" style="padding:0">
              <div class="agent-now">
                <span class="lamp ${U.lampClass(D.AGENT)}"></span>
                <div>
                  <div class="agent-now-text">${top ? U.esc(top.name) : '没有会话'}</div>
                  <div class="agent-now-sub">${top ? U.esc(top.cmd) : ''}</div>
                </div>
              </div>
              <ul class="agent-sess">
                ${D.SESSIONS.filter(s => !top || s.id !== top.id).slice(0, 3).map(s => `
                  <li>
                    <span class="lamp ${U.lampClass(s.state)}"></span>
                    <span class="nm">${U.esc(s.name)}</span>
                    <span class="tm">${U.esc(s.dur || '—')}</span>
                  </li>`).join('')}
              </ul>
              <a class="btn is-mini" style="width:100%" href="/agent">查看全部会话</a>
            </div>
          </div>
        </div>

        <div class="panel">
          <div class="panel-head"><div class="panel-title">下次组会</div></div>
          <div class="panel-body">
            ${next ? `
            <div class="period-card">
              <div class="period-label">${U.esc(next.label)} · 即将开始</div>
              <div class="countdown"><span class="cd-num">${Math.max(0, nextDays)}</span><span class="cd-unit">天后</span></div>
              <div class="cd-when">${next.date} ${U.weekday(next.date)} ${hour}</div>
              <div style="display:flex;gap:8px;margin-top:12px">
                <a class="btn is-mini" href="/meetings">看材料</a>
                <button class="btn is-mini is-ghost" onclick="RD.ui.digest('meeting')">生成摘要</button>
              </div>
            </div>
            <div class="callout is-warn" style="margin-top:12px;font-size:12px">
              ${next.items && next.items.length ? next.items.join(' · ') : '还没有归档材料'}
            </div>` : '<div class="empty">没有安排组会</div>'}
          </div>
        </div>

      </div>
    </div>
  </div>`;
};

function taskRow(t){
  const U = RD.util;
  const d = U.dueMeta(t);
  const isDone = t.status === 'done';
  return `
  <div class="task-row ${isDone ? 'is-done' : ''}" onclick="RD.util.toggleTask('${t.id}')">
    <div class="check"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor"><path d="M20 6L9 17l-5-5"/></svg></div>
    <div class="task-main">
      <div class="task-title">${U.esc(t.title)}</div>
      <div class="task-meta">
        <span class="chip is-line">${U.esc(t.tag)}</span>
        <span class="sep"></span>
        <span>${U.esc(U.proj(t.pid).name)}</span>
      </div>
    </div>
    <div class="task-right"><span class="due ${d.cls}">${d.text}</span></div>
  </div>`;
}

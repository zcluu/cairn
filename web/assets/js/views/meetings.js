/* ==========================================================================
   views/meetings.js —— 组会
   日历按真实月份生成，事件来自组会与任务截止日。
   ========================================================================== */

RD.views.meetings = function(){
  const U = RD.util, D = RD.data;

  const today = U.today();
  const month = RD.state.month || today.slice(0, 7);
  const [y, m] = month.split('-').map(Number);

  const first = new Date(y, m - 1, 1);
  const startDow = (first.getDay() + 6) % 7;        // 周一为一周之始
  const daysInMonth = new Date(y, m, 0).getDate();

  const cells = [];
  for (let i = 0; i < startDow; i++) cells.push({out:true});
  for (let d = 1; d <= daysInMonth; d++){
    const date = `${y}-${String(m).padStart(2,'0')}-${String(d).padStart(2,'0')}`;
    cells.push({out:false, d, date, ev: eventsOf(date)});
  }
  while (cells.length % 7 !== 0) cells.push({out:true});

  const next = D.MEETINGS.find(x => x.state === 'upcoming');
  const upcomingDays = next ? U.daysUntil(next.date) : 0;

  return `
  <div class="view-inner">
    <div class="page-head">
      <div>
        <div class="page-title">组会</div>
        <div class="page-sub">按边界归档资料 · 与每日汇总共用同一套摘要引擎</div>
      </div>
      <div class="spacer"></div>
      <button class="btn is-primary" onclick="RD.ui.digest('meeting')">生成组会摘要</button>
    </div>

    <div class="grid-2-1">
      <div class="panel">
        <div class="panel-head">
          <div class="panel-title">${y} 年 ${m} 月</div>
          <div class="panel-actions">
            <button class="btn is-ghost is-mini" onclick="setMonth(-1)">‹</button>
            <button class="btn is-ghost is-mini" onclick="setMonth(1)">›</button>
          </div>
        </div>
        <div class="panel-body">
          <div class="cal">
            ${['一','二','三','四','五','六','日'].map(d => `<div class="cal-dow">${d}</div>`).join('')}
            ${cells.map(c => c.out
              ? '<div class="cal-day is-out"></div>'
              : `<div class="cal-day ${c.date === today ? 'is-today' : ''}">
                   <div class="d">${c.d}</div>
                   ${c.ev.map(e => `<div class="cal-ev ${e.c}">${U.esc(e.t)}</div>`).join('')}
                 </div>`).join('')}
          </div>
          <div style="display:flex;gap:14px;margin-top:12px;font-size:11px;color:var(--faint)">
            <span><i style="display:inline-block;width:8px;height:8px;border-radius:2px;background:var(--accent-soft);border:1px solid var(--accent-line);margin-right:4px"></i>组会</span>
            <span><i style="display:inline-block;width:8px;height:8px;border-radius:2px;background:var(--line-soft);margin-right:4px"></i>任务</span>
            <span><i style="display:inline-block;width:8px;height:8px;border-radius:2px;background:var(--amber-soft);margin-right:4px"></i>截止</span>
          </div>
        </div>
      </div>

      <div class="panel">
        <div class="panel-head"><div class="panel-title">下一次</div></div>
        <div class="panel-body">
          ${next ? `
          <div class="period-card">
            <div class="period-label">当前时段</div>
            <div class="countdown"><span class="cd-num">${Math.max(0, upcomingDays)}</span><span class="cd-unit">天后</span></div>
            <div class="cd-when">${next.date} ${U.weekday(next.date)} 19:00</div>
          </div>
          <div style="margin-top:14px;display:flex;flex-direction:column;gap:8px;font-size:12.5px">
            ${next.items.map(i => `
              <div style="display:flex;justify-content:space-between">
                <span class="muted">${U.esc(i.split(' ')[0])}</span>
                <span>${U.esc(i.split(' ').slice(1).join(' '))}</span>
              </div>`).join('') || '<div class="faint small">还没有归档材料</div>'}
          </div>
          <div class="note-inline-title">本次日志</div>
          <div class="note-inline-list">
            ${(D.NOTES||[]).filter(n => n.period_id === next.id).map(n =>
              `<div class="note-inline"><b>${U.esc(n.title||'日志')}</b><span>${U.esc((n.content||'').slice(0,120))}</span></div>`
            ).join('') || '<div class="faint small">这次还没记日志</div>'}
          </div>
          <button class="btn" style="width:100%;margin-top:14px" onclick="noteEditorFor('${next.id}')">＋ 记本次日志</button>
          <button class="btn is-ghost" style="width:100%;margin-top:6px" onclick="RD.ui.pickFile()">上传资料</button>
          <button class="btn is-ghost" style="width:100%;margin-top:6px" onclick="RD.ui.digest('meeting')">生成本次摘要</button>
          ` : '<div class="empty">没有安排组会</div>'}
        </div>
      </div>
    </div>

    <div class="panel">
      <div class="panel-head">
        <div class="panel-title">历史时段</div>
        <div class="panel-actions"><span class="small faint">共 ${D.MEETINGS.length} 次</span></div>
      </div>
      <div class="panel-body">
        <div class="period-list">
          ${D.MEETINGS.map(m => `
            <div class="period-row ${m.state === 'upcoming' ? 'is-current' : ''}">
              <div class="pr-when"><b>${U.esc(m.label)}</b>${m.date}</div>
              <div class="pr-items">${m.items.map(i => `<span class="chip is-line">${U.esc(i)}</span>`).join('') || '<span class="faint small">无材料</span>'}
                ${((D.NOTES||[]).filter(n => n.period_id === m.id).length) ? `<span class="chip">日志 ${(D.NOTES||[]).filter(n => n.period_id === m.id).length}</span>` : ''}</div>
              <div class="pr-stat">
                ${m.state === 'upcoming' ? '<span class="badge is-amber">进行中</span>' : '<span class="badge">已归档</span>'}
                <button class="btn is-mini is-ghost" onclick="noteEditorFor('${m.id}')">记日志</button>
                <a class="btn is-mini is-ghost" href="/decks">打开</a>
              </div>
            </div>`).join('') || '<div class="empty">还没有组会记录</div>'}
        </div>
      </div>
    </div>
  </div>`;
};

function eventsOf(date){
  const U = RD.util, D = RD.data;
  const out = [];
  D.MEETINGS.forEach(m => { if (m.date === date) out.push({t:m.label, c:''}); });
  D.TASKS.forEach(t => {
    if (t.due === date && t.status !== 'done') out.push({t:t.title.slice(0, 8), c:'is-task'});
  });
  return out.slice(0, 2);
}

function setMonth(delta){
  const U = RD.util;
  const base = RD.state.month || U.today().slice(0, 7);
  const [y, m] = base.split('-').map(Number);
  const d = new Date(y, m - 1 + delta, 1);
  RD.state.month = d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0');
  RD.refresh();
}

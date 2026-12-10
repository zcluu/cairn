/* ==========================================================================
   views/meetings.js —— 组会
   日历按真实月份生成，事件来自本课题的组会与任务截止日。
   点任意一次组会打开详情：演示 / 日志 / 任务 / 文件都挂在这一场上。
   ========================================================================== */

RD.views.meetings = function(){
  const U = RD.util, D = RD.data;

  const today = U.today();
  const month = RD.state.month || today.slice(0, 7);
  const [y, m] = month.split('-').map(Number);
  const proj = RD.state.proj;

  // 组会归属课题；没写课题的老时段对所有课题可见
  const list = (D.MEETINGS || []).filter(x => !x.pid || !proj || x.pid === proj);

  const first = new Date(y, m - 1, 1);
  const startDow = (first.getDay() + 6) % 7;        // 周一为一周之始
  const daysInMonth = new Date(y, m, 0).getDate();

  const cells = [];
  for (let i = 0; i < startDow; i++) cells.push({out:true});
  for (let d = 1; d <= daysInMonth; d++){
    const date = `${y}-${String(m).padStart(2,'0')}-${String(d).padStart(2,'0')}`;
    cells.push({out:false, d, date, ev: eventsOf(date, list)});
  }
  while (cells.length % 7 !== 0) cells.push({out:true});

  // 后端按日期升序返回：第一个 upcoming 才是最近的一次。
  const upcoming = list.filter(x => x.state === 'upcoming')
                       .sort((a,b) => a.date.localeCompare(b.date));
  const next = upcoming[0];
  const upcomingDays = next ? U.daysUntil(next.date) : 0;
  const meetingHour = (D.MEETING && D.MEETING.hour) || '14:00';
  const isPaused = !!(D.MEETING && D.MEETING.paused);
  const history = list.filter(x => x.state !== 'upcoming');
  const nextDecks = next ? (D.DECKS || []).filter(d => d.period_id === next.id) : [];
  const nextTasks = next ? (D.TASKS || []).filter(t => t.period_id === next.id) : [];

  return `
  <div class="view-inner">
    <div class="page-head">
      <div>
        <div class="page-title">组会</div>
        <div class="page-sub">${U.esc(U.proj(proj).name || '全部课题')} · 演示、日志、任务都挂在具体某一场上</div>
      </div>
      <div class="spacer"></div>
      <button class="btn ${isPaused ? 'is-primary' : ''}" onclick="toggleMeetingPause(${isPaused})">
        ${isPaused ? '▶ 恢复自动排期' : '⏸ 暂停自动排期'}</button>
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
                   ${c.ev.map(e => `<div class="cal-ev ${e.c}"${e.id ? ` onclick="openMeeting('${e.id}')" style="cursor:pointer"` : ''}>${U.esc(e.t)}</div>`).join('')}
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
          <div class="period-card" style="cursor:pointer" onclick="openMeeting('${next.id}')" title="点开看本次组会">
            <div class="period-label">当前时段</div>
            <div class="countdown"><span class="cd-num">${Math.max(0, upcomingDays)}</span><span class="cd-unit">天后</span></div>
            <div class="cd-when">${next.date} ${U.weekday(next.date)} ${meetingHour}</div>
          </div>
          <div style="margin-top:14px;display:flex;flex-direction:column;gap:8px;font-size:12.5px">
            ${next.items.map(i => `
              <div style="display:flex;justify-content:space-between">
                <span class="muted">${U.esc(i.split(' ')[0])}</span>
                <span>${U.esc(i.split(' ').slice(1).join(' '))}</span>
              </div>`).join('') || '<div class="faint small">还没有归档材料</div>'}
          </div>

          <div class="note-inline-title">本次演示</div>
          <div class="note-inline-list">
            ${nextDecks.map(d => `<div class="note-inline"><b><a href="/edit?id=${d.id}">${U.esc(d.name)}</a></b><span>${d.pages} 页</span></div>`).join('')
              || '<div class="faint small">还没关联演示</div>'}
          </div>

          <div class="note-inline-title">本次日志</div>
          <div class="note-inline-list">
            ${(D.NOTES||[]).filter(n => n.period_id === next.id).map(n =>
              `<div class="note-inline"><b>${U.esc(n.title||'日志')}</b><span>${U.esc((n.content||'').slice(0,120))}</span></div>`
            ).join('') || '<div class="faint small">这次还没记日志</div>'}
          </div>

          <div class="note-inline-title">本次任务</div>
          <div class="note-inline-list">
            ${nextTasks.map(t => `<div class="note-inline"><b>${U.esc(t.title)}</b><span>${t.status === 'done' ? '已完成' : '进行中'}</span></div>`).join('')
              || '<div class="faint small">还没有挂任务</div>'}
          </div>

          <button class="btn" style="width:100%;margin-top:14px" onclick="openMeeting('${next.id}')">打开本次组会</button>
          <button class="btn is-ghost" style="width:100%;margin-top:6px" onclick="noteEditorFor('${next.id}')">＋ 记本次日志</button>
          <button class="btn is-ghost" style="width:100%;margin-top:6px" onclick="RD.ui.pickFile()">上传资料</button>
          ` : '<div class="empty">这个课题还没有安排组会</div>'}
        </div>
      </div>
    </div>

    <div class="panel">
      <div class="panel-head">
        <div class="panel-title">历史时段</div>
        <div class="panel-actions"><span class="small faint">${history.length} 次 · 点一行看资料</span></div>
      </div>
      <div class="panel-body">
        <div class="period-list">
          ${history.map(m => periodRow(m, meetingHour, true)).join('') || '<div class="empty">还没有历史组会</div>'}
        </div>
      </div>
    </div>

    ${upcoming.length > 1 ? `
    <div class="panel">
      <div class="panel-head">
        <div class="panel-title">接下来的组会</div>
        <div class="panel-actions"><span class="small faint">${upcoming.length - 1} 次待开</span></div>
      </div>
      <div class="panel-body">
        <div class="period-list">
          ${upcoming.slice(1).map(m => periodRow(m, meetingHour, false)).join('')}
        </div>
      </div>
    </div>` : ''}
  </div>`;
};

/* 一行组会：整行可点，按钮不触发跳转 */
function periodRow(m, hour, withLog){
  const U = RD.util, D = RD.data;
  const notes = (D.NOTES || []).filter(n => n.period_id === m.id).length;
  const tasks = (D.TASKS || []).filter(t => t.period_id === m.id).length;
  const decks = (D.DECKS || []).filter(d => d.period_id === m.id).length;

  return `
    <div class="period-row" style="cursor:pointer" onclick="openMeeting('${m.id}')">
      <div class="pr-when"><b>${U.esc(m.label)}</b>${m.date} ${hour}</div>
      <div class="pr-items">
        ${m.items.map(i => `<span class="chip is-line">${U.esc(i)}</span>`).join('')}
        ${decks ? `<span class="chip">演示 ${decks}</span>` : ''}
        ${notes ? `<span class="chip">日志 ${notes}</span>` : ''}
        ${tasks ? `<span class="chip">任务 ${tasks}</span>` : ''}
        ${!m.items.length && !decks && !notes && !tasks ? '<span class="faint small">无材料</span>' : ''}
      </div>
      <div class="pr-stat">
        ${stateBadge(m.state)}
        ${withLog ? `<button class="btn is-mini is-ghost" onclick="event.stopPropagation();noteEditorFor('${m.id}')">记日志</button>` : ''}
        ${m.state === 'upcoming'
          ? `<button class="btn is-mini is-ghost" onclick="event.stopPropagation();periodState('${m.id}','skipped')">跳过</button>`
          : `<button class="btn is-mini is-ghost" onclick="event.stopPropagation();periodState('${m.id}','upcoming')">恢复</button>`}
      </div>
    </div>`;
}

/* 组会详情：演示 / 日志 / 任务 / 文件 */
function openMeeting(id){
  const U = RD.util, D = RD.data;
  const m = (D.MEETINGS || []).find(x => x.id === id);
  if (!m) return;

  const hour = (D.MEETING && D.MEETING.hour) || '14:00';
  const decks = (D.DECKS || []).filter(d => d.period_id === id);
  const notes = (D.NOTES || []).filter(n => n.period_id === id);
  const tasks = (D.TASKS || []).filter(t => t.period_id === id);
  const files = (D.FILES || []).filter(f => f.period_id === id);
  const freeDecks = (D.DECKS || []).filter(d => !d.period_id);
  const freeTasks = (D.TASKS || []).filter(t =>
    !t.period_id && t.status !== 'done' && (!RD.state.proj || t.pid === RD.state.proj));

  RD.ui.modal(`
    <div class="modal-head">
      <div class="panel-title">${U.esc(m.label)}</div>
      <span class="badge">${m.date} ${U.weekday(m.date)} ${hour}</span>
      ${stateBadge(m.state)}
      <div class="panel-actions">
        <button class="btn is-mini" onclick="noteEditorFor('${m.id}')">记日志</button>
        <button class="btn is-mini" onclick="RD.ui.digest('meeting')">生成摘要</button>
        <button class="btn is-mini is-ghost" onclick="RD.ui.closeModal()">关闭</button>
      </div>
    </div>
    <div class="modal-body">

      <div class="panel" style="margin-bottom:12px">
        <div class="panel-head"><div class="panel-title">演示</div>
          <div class="panel-actions"><span class="small faint">${decks.length} 份</span></div></div>
        <div class="panel-body">
          ${decks.map(d => `
            <div class="mrow">
              <a href="/edit?id=${d.id}">${U.esc(d.name)}</a>
              <span class="small faint">${d.pages} 页</span>
              <a class="btn is-mini is-ghost" href="/present?id=${d.id}" target="_parent">放映</a>
            </div>`).join('') || '<div class="faint small">还没关联演示</div>'}
          ${freeDecks.length ? `
          <div class="side-row" style="margin-top:10px">
            <select class="inp" id="m-deck" style="flex:1">
              ${freeDecks.map(d => `<option value="${d.id}">${U.esc(d.name)}</option>`).join('')}
            </select>
            <button class="btn is-mini" onclick="attachMeeting('deck','${m.id}')">关联到本场</button>
          </div>` : ''}
        </div>
      </div>

      <div class="panel" style="margin-bottom:12px">
        <div class="panel-head"><div class="panel-title">日志</div>
          <div class="panel-actions"><span class="small faint">${notes.length} 篇</span></div></div>
        <div class="panel-body">
          ${notes.map(n => `
            <div class="note-inline">
              <b>${U.esc(n.title || '日志')}</b>
              <span>${U.esc((n.content || '').slice(0, 200))}</span>
            </div>`).join('') || '<div class="faint small">这次还没记日志</div>'}
        </div>
      </div>

      <div class="panel" style="margin-bottom:12px">
        <div class="panel-head"><div class="panel-title">任务</div>
          <div class="panel-actions"><span class="small faint">${tasks.length} 项</span></div></div>
        <div class="panel-body">
          ${tasks.map(t => `
            <div class="mrow">
              <span>${U.esc(t.title)}</span>
              <span class="badge ${t.status === 'done' ? '' : 'is-green'}">${t.status === 'done' ? '已完成' : '进行中'}</span>
            </div>`).join('') || '<div class="faint small">这次还没挂任务</div>'}
          ${freeTasks.length ? `
          <div class="side-row" style="margin-top:10px">
            <select class="inp" id="m-task" style="flex:1">
              ${freeTasks.map(t => `<option value="${t.id}">${U.esc(t.title)}</option>`).join('')}
            </select>
            <button class="btn is-mini" onclick="attachMeeting('task','${m.id}')">挂到本场</button>
          </div>` : ''}
        </div>
      </div>

      ${files.length ? `
      <div class="panel">
        <div class="panel-head"><div class="panel-title">文件</div>
          <div class="panel-actions"><span class="small faint">${files.length} 个</span></div></div>
        <div class="panel-body">
          <div style="display:flex;flex-wrap:wrap;gap:6px">
            ${files.map(f => `<a class="chip" href="/api/files/${f.id}?dl=1">${U.esc(f.name)}</a>`).join('')}
          </div>
        </div>
      </div>` : ''}
    </div>`);
}

function attachMeeting(kind, periodID){
  const sel = RD.util.$(kind === 'deck' ? '#m-deck' : '#m-task');
  const id = sel && sel.value;
  if (!id) return;

  RD.api.post('/api/meetings/' + encodeURIComponent(periodID) + '/attach', {kind, id})
    .then(() => RD.api.reload())
    .then(() => { openMeeting(periodID); RD.ui.toast('已关联到本场'); })
    .catch(e => RD.ui.toast(e.message));
}

function stateBadge(state){
  if (state === 'upcoming') return '<span class="badge is-green">待开</span>';
  if (state === 'paused')   return '<span class="badge is-amber">已暂停</span>';
  if (state === 'skipped')  return '<span class="badge">已跳过</span>';
  return '<span class="badge">已归档</span>';
}

// 手动改某次组会状态：upcoming / paused / skipped / archived
function periodState(id, state){
  RD.api.post('/api/meetings/' + encodeURIComponent(id) + '/state', {state})
    .then(() => RD.ui.toast('已更新')).catch(e => RD.ui.toast(e.message));
}

// 整体暂停/恢复自动排期
function toggleMeetingPause(paused){
  RD.api.saveSettings({meeting_paused: paused ? '0' : '1'})
    .then(() => RD.ui.toast(paused ? '已恢复自动排期' : '已暂停自动排期'))
    .catch(e => RD.ui.toast(e.message));
}

function eventsOf(date, list){
  const U = RD.util, D = RD.data;
  const out = [];
  (list || D.MEETINGS || []).forEach(m => { if (m.date === date) out.push({t:m.label, c:'', id:m.id}); });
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

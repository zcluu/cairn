/* ==========================================================================
   views/meetings.js —— 组会
   一场组会 = 同一日期同一时刻的所有课题。日历、列表、详情都按场次走，
   材料仍然归各自课题，详情里按课题分组显示。
   ========================================================================== */

RD.views.meetings = function(){
  const U = RD.util, D = RD.data;

  const today = U.today();
  const month = RD.state.month || today.slice(0, 7);
  const [y, m] = month.split('-').map(Number);
  const all = D.MEETINGS || [];

  const upcoming = all.filter(x => x.state === 'upcoming');
  const next = upcoming[0];
  const rest = upcoming.slice(1);
  const history = all.filter(x => x.state !== 'upcoming').slice().reverse();
  const paused = !!(D.MEETING && D.MEETING.paused);

  const first = new Date(y, m - 1, 1);
  const startDow = (first.getDay() + 6) % 7;        // 周一为一周之始
  const daysInMonth = new Date(y, m, 0).getDate();

  const cells = [];
  for (let i = 0; i < startDow; i++) cells.push({out:true});
  for (let d = 1; d <= daysInMonth; d++){
    const date = `${y}-${String(m).padStart(2,'0')}-${String(d).padStart(2,'0')}`;
    cells.push({out:false, d, date, ev: eventsOf(date, all)});
  }
  while (cells.length % 7 !== 0) cells.push({out:true});

  const nextPid = next && next.pids && next.pids.length ? next.pids[0] : RD.state.proj;

  return `
  <div class="view-inner">
    <div class="page-head">
      <div>
        <div class="page-title">组会</div>
        <div class="page-sub">所有课题共用一张组会日历 · 同一时刻的课题并成一场</div>
      </div>
      <div class="spacer"></div>
      <button class="btn ${paused ? 'is-primary' : ''}" onclick="toggleMeetingPause(${paused})">
        ${paused ? '▶ 恢复自动排期' : '⏸ 暂停自动排期'}</button>
      <button class="btn" onclick="newMeeting()">新建组会</button>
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
          </div>
        </div>
      </div>

      <div class="panel">
        <div class="panel-head"><div class="panel-title">下一次</div></div>
        <div class="panel-body">
          ${next ? `
          <div class="period-card" style="cursor:pointer" onclick="openMeeting('${next.id}')" title="点开看本次组会">
            <div class="period-label">最近一场</div>
            <div class="countdown"><span class="cd-num">${Math.max(0, U.daysUntil(next.date))}</span><span class="cd-unit">天后</span></div>
            <div class="cd-when">${next.date} ${U.weekday(next.date)} ${U.meetHour(next)}</div>
            <div style="display:flex;gap:6px;flex-wrap:wrap;margin-top:10px">
              ${(next.projects || []).map(p => `<a class="chip" href="${RD.href('/project?id=' + encodeURIComponent(p.id))}">${U.esc(p.name)}</a>`).join('')}
            </div>
          </div>

          <div style="margin-top:14px;display:flex;flex-direction:column;gap:8px;font-size:12.5px">
            ${(next.items || []).map(i => `<div class="muted">${U.esc(i)}</div>`).join('')
              || '<div class="faint small">还没有归档材料</div>'}
          </div>

          <button class="btn" style="width:100%;margin-top:14px" onclick="openMeeting('${next.id}')">打开本次组会</button>
          <button class="btn is-ghost" style="width:100%;margin-top:6px" onclick="noteEditorFor('${next.id}','${nextPid || ''}')">＋ 记本次日志</button>
          <button class="btn is-ghost" style="width:100%;margin-top:6px" onclick="RD.ui.pickFile('${nextPid || ''}')">上传资料</button>
          ` : '<div class="empty">还没有安排组会</div>'}
        </div>
      </div>
    </div>

    ${rest.length ? `
    <div class="panel">
      <div class="panel-head">
        <div class="panel-title">接下来的组会</div>
        <div class="panel-actions"><span class="small faint">${rest.length} 场待开</span></div>
      </div>
      <div class="panel-body">
        <div class="period-list">${rest.map(m => periodRow(m, false)).join('')}</div>
      </div>
    </div>` : ''}

    <div class="panel">
      <div class="panel-head">
        <div class="panel-title">历史组会</div>
        <div class="panel-actions"><span class="small faint">${history.length} 场 · 点一行看资料</span></div>
      </div>
      <div class="panel-body">
        <div class="period-list">
          ${history.map(m => periodRow(m, true)).join('') || '<div class="empty">还没有历史组会</div>'}
        </div>
      </div>
    </div>
  </div>`;
};

/* 一行组会：整行可点，按钮不触发跳转 */
function periodRow(m, withLog){
  const U = RD.util, D = RD.data;
  const notes = (D.NOTES || []).filter(n => U.inMeet(m, n.period_id)).length;
  const tasks = (D.TASKS || []).filter(t => U.inMeet(m, t.period_id)).length;
  const decks = (D.DECKS || []).filter(d => U.inMeet(m, d.period_id)).length;
  const files = (D.FILES || []).filter(f => U.inMeet(m, f.period_id)).length;
  const pid = m.pids && m.pids.length ? m.pids[0] : '';

  return `
    <div class="period-row" style="cursor:pointer" onclick="openMeeting('${m.id}')">
      <div class="pr-when"><b>${U.esc(m.label)}</b>${m.date} ${U.weekday(m.date)} ${U.meetHour(m)}</div>
      <div class="pr-items">
        ${(m.projects || []).map(p => `<span class="chip is-line">${U.esc(p.name)}</span>`).join('')}
        ${decks ? `<span class="chip">演示 ${decks}</span>` : ''}
        ${notes ? `<span class="chip">日志 ${notes}</span>` : ''}
        ${tasks ? `<span class="chip">任务 ${tasks}</span>` : ''}
        ${files ? `<span class="chip">文件 ${files}</span>` : ''}
        ${!decks && !notes && !tasks && !files ? '<span class="faint small">无材料</span>' : ''}
      </div>
      <div class="pr-stat">
        ${stateBadge(m.state)}
        ${withLog ? `<button class="btn is-mini is-ghost" onclick="event.stopPropagation();noteEditorFor('${m.id}','${pid}')">记日志</button>` : ''}
        ${m.state === 'upcoming'
          ? `<button class="btn is-mini is-ghost" onclick="event.stopPropagation();periodState('${m.id}','skipped')">跳过</button>`
          : `<button class="btn is-mini is-ghost" onclick="event.stopPropagation();periodState('${m.id}','upcoming')">恢复</button>`}
      </div>
    </div>`;
}

/* 组会详情：按课题分组显示演示 / 日志 / 任务 / 文件 */
function openMeeting(id){
  const U = RD.util, D = RD.data;
  const m = (D.MEETINGS || []).find(x => x.id === id);
  if (!m) return;

  const others = (D.PROJECTS || []).filter(p => (m.pids || []).indexOf(p.id) < 0);

  RD.ui.modal(`
    <div class="modal-head">
      <div class="panel-title">${U.esc(m.label)}</div>
      <span class="badge">${m.date} ${U.weekday(m.date)} ${U.meetHour(m)}</span>
      ${stateBadge(m.state)}
      <div class="panel-actions">
        <button class="btn is-mini" onclick="noteEditorFor('${m.id}','${(m.pids || [])[0] || ''}')">记日志</button>
        <button class="btn is-mini" onclick="RD.ui.digest('meeting')">生成摘要</button>
        <button class="btn is-mini is-ghost" onclick="RD.ui.closeModal()">关闭</button>
      </div>
    </div>
    <div class="modal-body">
      ${(m.projects || []).map(p => projectBlock(m, p)).join('')}

      ${others.length ? `
      <div class="side-row" style="margin-top:4px">
        <select class="inp" id="m-add" style="flex:1">
          ${others.map(p => `<option value="${p.id}">${U.esc(p.name)}</option>`).join('')}
        </select>
        <button class="btn is-mini" onclick="addProjectToMeeting('${m.id}')">加进本场</button>
      </div>` : ''}
    </div>`);
}

/* 一场组会里某个课题的那一块 */
function projectBlock(m, p){
  const U = RD.util, D = RD.data;
  const mine = fn => (D[fn] || []).filter(x => U.inMeet(m, x.period_id) && x.pid === p.id);
  const decks = mine('DECKS');
  const notes = mine('NOTES');
  const tasks = mine('TASKS');
  const files = mine('FILES');

  const freeDecks = (D.DECKS || []).filter(d => d.pid === p.id && !d.period_id);
  const freeTasks = (D.TASKS || []).filter(t => t.pid === p.id && !t.period_id && t.status !== 'done');
  const freeFiles = (D.FILES || []).filter(f => f.pid === p.id && !f.period_id);

  return `
  <div class="panel" style="margin-bottom:12px">
    <div class="panel-head">
      <div class="panel-title">
        <a href="${RD.href('/project?id=' + encodeURIComponent(p.id))}" style="color:inherit">${U.esc(p.name)}</a>
      </div>
      <div class="panel-actions">
        <span class="small faint">演示 ${decks.length} · 日志 ${notes.length} · 任务 ${tasks.length} · 文件 ${files.length}</span>
        <button class="btn is-mini is-ghost" onclick="removeFromMeeting('${m.id}','${p.id}')">移出本场</button>
      </div>
    </div>
    <div class="panel-body">
      ${decks.map(d => `
        <div class="mrow">
          <a href="${RD.href('/edit?id=' + encodeURIComponent(d.id))}">${U.esc(d.name)}</a>
          <span class="small faint">${d.pages} 页</span>
          <a class="btn is-mini is-ghost" href="${RD.href('/present?id=' + encodeURIComponent(d.id))}" target="_parent">放映</a>
          <button class="btn is-mini is-ghost" onclick="detachMeeting('deck','${m.id}','${d.id}')">移出</button>
        </div>`).join('')}
      ${notes.map(n => `
        <div class="mrow">
          <div>
            <b>${U.esc(n.title || '日志')}</b>
            <div class="small faint">${U.esc((n.content || '').slice(0, 80))}</div>
          </div>
          <button class="btn is-mini is-ghost" onclick="noteEditor(${n.id})">编辑</button>
          <button class="btn is-mini is-ghost" onclick="detachMeeting('note','${m.id}','${n.id}')">移出</button>
        </div>`).join('')}
      ${tasks.map(t => `
        <div class="mrow">
          <span>${U.esc(t.title)}</span>
          <span class="badge ${t.status === 'done' ? '' : 'is-green'}">${t.status === 'done' ? '已完成' : '进行中'}</span>
          <button class="btn is-mini is-ghost" onclick="detachMeeting('task','${m.id}','${t.id}')">移出</button>
        </div>`).join('')}
      ${files.map(f => `<div class="mrow"><a href="${RD.api.file('/api/files/' + encodeURIComponent(f.id) + '?dl=1')}">${U.esc(f.name)}</a><span class="small faint">${U.esc(f.size)}</span><button class="btn is-mini is-ghost" onclick="detachMeeting('file','${m.id}','${f.id}')">移出</button></div>`).join('')}
      ${!decks.length && !notes.length && !tasks.length && !files.length
        ? '<div class="faint small">这场还没有这个课题的资料</div>' : ''}

      ${freeDecks.length ? `
      <div class="side-row" style="margin-top:10px">
        <select class="inp" id="at-deck-${p.id}" style="flex:1">
          ${freeDecks.map(d => `<option value="${d.id}">${U.esc(d.name)}</option>`).join('')}
        </select>
        <button class="btn is-mini" onclick="attachMeeting('deck','${m.id}','${p.id}')">关联演示</button>
      </div>` : ''}

      ${freeTasks.length ? `
      <div class="side-row" style="margin-top:6px">
        <select class="inp" id="at-task-${p.id}" style="flex:1">
          ${freeTasks.map(t => `<option value="${t.id}">${U.esc(t.title)}</option>`).join('')}
        </select>
        <button class="btn is-mini" onclick="attachMeeting('task','${m.id}','${p.id}')">挂任务</button>
      </div>` : ''}

      ${freeFiles.length ? `
      <div class="side-row" style="margin-top:6px">
        <select class="inp" id="at-file-${p.id}" style="flex:1">
          ${freeFiles.map(f => `<option value="${f.id}">${U.esc(f.name)}</option>`).join('')}
        </select>
        <button class="btn is-mini" onclick="attachMeeting('file','${m.id}','${p.id}')">关联文件</button>
      </div>` : ''}

      <div class="side-row" style="margin-top:10px">
        <button class="btn is-mini is-ghost" onclick="noteEditor(0,'${m.id}','${p.id}')">＋ 记这个课题的日志</button>
        <button class="btn is-mini is-ghost" onclick="RD.ui.pickFile('${p.id}')">上传到 ${U.esc(p.name)}</button>
      </div>
    </div>
  </div>`;
}

function attachMeeting(kind, sessionID, pid){
  const sel = RD.util.$('#at-' + kind + '-' + pid);
  const id = sel && sel.value;
  if (!id) return;

  RD.api.post('/api/meetings/' + encodeURIComponent(sessionID) + '/attach', {kind, id})
    .then(() => RD.api.reload())
    .then(() => { openMeeting(sessionID); RD.ui.toast('已关联到本场'); })
    .catch(e => RD.ui.toast(e.message));
}

function detachMeeting(kind, sessionID, id){
  RD.api.detachMaterial(sessionID, kind, id)
    .then(() => { openMeeting(sessionID); RD.ui.toast('已从本场移出'); })
    .catch(e => RD.ui.toast(e.message));
}

function addProjectToMeeting(id){
  const sel = RD.util.$('#m-add');
  if (!sel || !sel.value) return;
  RD.api.meetingProjects(id, {add:[sel.value]})
    .then(() => { openMeeting(id); RD.ui.toast('已加进本场'); })
    .catch(e => RD.ui.toast(e.message));
}

function removeFromMeeting(id, pid){
  RD.api.meetingProjects(id, {remove:[pid]})
    .then(() => { openMeeting(id); RD.ui.toast('已移出本场'); })
    .catch(e => RD.ui.toast(e.message));
}

/* 手动新建一场：日期 + 时刻 + 参与的课题 */
function newMeeting(){
  const U = RD.util, D = RD.data;
  const cfg = D.MEETING || {hour:'14:00'};
  const today = U.today();

  RD.ui.modal(`
    <div class="modal-head">
      <div class="modal-title">新建组会</div>
      <div class="spacer"></div>
      <button class="btn is-mini is-primary" onclick="createMeetingSubmit()">创建</button>
      <button class="btn is-mini is-ghost" onclick="RD.ui.closeModal()">取消</button>
    </div>
    <div class="modal-body">
      <div class="field"><div class="field-label">日期</div>
        <div class="field-ctl"><input class="inp" id="nm-date" type="date" value="${today}"></div></div>
      <div class="field"><div class="field-label">时间</div>
        <div class="field-ctl"><input class="inp" id="nm-hour" type="time" value="${cfg.hour || '14:00'}"></div></div>
      <div class="field"><div class="field-label">参与课题</div>
        <div class="field-ctl" style="flex-wrap:wrap;gap:14px">
          ${(D.PROJECTS || []).map(p => `
            <label class="small" style="display:flex;align-items:center;gap:6px">
              <input type="checkbox" class="nm-pid" value="${p.id}" ${p.id === RD.state.proj ? 'checked' : ''}>
              ${U.esc(p.name)}
            </label>`).join('')}
        </div></div>
    </div>`);
}

function createMeetingSubmit(){
  const val = id => { const el = RD.util.$(id); return el ? el.value : ''; };
  const projects = RD.util.$$('.nm-pid').filter(el => el.checked).map(el => el.value);
  if (!projects.length) return RD.ui.toast('至少选一个课题');

  RD.api.createMeeting({date: val('#nm-date'), hour: val('#nm-hour'), projects})
    .then(() => { RD.ui.closeModal(); RD.ui.toast('已创建组会'); })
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
    .then(() => RD.api.reload())
    .then(() => RD.ui.toast('已更新'))
    .catch(e => RD.ui.toast(e.message));
}

// 整体暂停/恢复自动排期
function toggleMeetingPause(paused){
  RD.api.saveSettings({meeting_paused: paused ? '0' : '1'})
    .then(() => RD.ui.toast(paused ? '已恢复自动排期' : '已暂停自动排期'))
    .catch(e => RD.ui.toast(e.message));
}

function eventsOf(date, list){
  const D = RD.data;
  const out = [];
  (list || D.MEETINGS || []).forEach(m => {
    if (m.date === date){
      const n = (m.projects || []).length;
      out.push({t: m.hour + ' 组会' + (n > 1 ? ' ·' + n : ''), c:'', id:m.id});
    }
  });
  D.TASKS.forEach(t => {
    if (t.due === date && t.status !== 'done') out.push({t:t.title.slice(0, 8), c:'is-task'});
  });
  return out.slice(0, 3);
}

function setMonth(delta){
  const U = RD.util;
  const base = RD.state.month || U.today().slice(0, 7);
  const [y, m] = base.split('-').map(Number);
  const d = new Date(y, m - 1 + delta, 1);
  RD.state.month = d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0');
  RD.refresh();
}

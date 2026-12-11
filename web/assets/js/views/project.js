/* ==========================================================================
   views/project.js —— 课题详情
   从课题列表点进来：任务、日志、演示、文件、组会排期和这一课题的每一场组会。
   ========================================================================== */

RD.views.project = function(){
  const U = RD.util, D = RD.data;

  const qid = new URLSearchParams(location.search).get('id') || '';
  const pid = qid || RD.state.proj || (D.PROJECTS[0] || {}).id || '';
  if (pid && pid !== RD.state.proj) U.setProject(pid);

  const p = (D.PROJECTS || []).find(x => x.id === pid);
  if (!p) return `<div class="view-inner"><div class="empty">没有这个课题 · <a href="${RD.href('/projects')}">返回课题列表</a></div></div>`;

  document.title = p.name + ' · Cairn';

  const tasks = (D.TASKS || []).filter(t => t.pid === pid);
  const open = tasks.filter(t => t.status !== 'done');
  const done = tasks.filter(t => t.status === 'done');
  const notes = (D.NOTES || []).filter(n => n.pid === pid);
  const decks = (D.DECKS || []).filter(d => d.pid === pid);
  const files = (D.FILES || []).filter(f => f.pid === pid);

  const meets = (D.MEETINGS || []).filter(m => (m.pids || []).indexOf(pid) >= 0);
  const upcoming = meets.filter(m => m.state === 'upcoming');
  const next = upcoming[0] || null;
  const past = meets.filter(m => m.state !== 'upcoming').slice().reverse();

  const cfg = D.MEETING || {days:[1,4], hour:'14:00'};
  const ownDays = p.meeting_days || [];
  const follow = ownDays.length === 0 && !p.meeting_hour;
  const days = ownDays.length ? ownDays : (cfg.days || [1,4]);
  const hour = p.meeting_hour || cfg.hour || '14:00';

  const nextDecks = next ? decks.filter(d => U.inMeet(next, d.period_id)) : [];
  const nextNotes = next ? notes.filter(n => U.inMeet(next, n.period_id)) : [];
  const nextTasks = next ? tasks.filter(t => U.inMeet(next, t.period_id)) : [];
  const nextFiles = next ? files.filter(f => U.inMeet(next, f.period_id)) : [];

  return `
  <div class="view-inner">
    <div class="page-head">
      <div>
        <div class="page-sub"><a href="${RD.href('/projects')}">课题</a> / ${U.esc(p.stage)}</div>
        <div class="page-title">${U.esc(p.name)}</div>
        <div class="page-sub">
          ${U.esc(p.role || '主研')} · 进行中 ${open.length} · 已完成 ${done.length} · 进度 ${p.progress}%
        </div>
      </div>
      <div class="spacer"></div>
      <button class="btn" onclick="RD.ui.pickFile('${pid}')">上传资料</button>
      <button class="btn" onclick="noteEditor(0,'','${pid}')">写日志</button>
      <button class="btn is-primary" onclick="RD.ui.openNew('task')">新建任务</button>
      <button class="btn is-ghost" onclick="projectEdit('${pid}')">编辑课题</button>
      <button class="btn is-ghost" onclick="projectDelete('${pid}')">删除课题</button>
    </div>

    <div class="grid-2-1">
      <div class="stack">

        <div class="panel">
          <div class="panel-head">
            <div class="panel-title">任务<span class="cnt">${open.length}</span></div>
            <div class="panel-actions">
              <a class="btn is-ghost is-mini" href="${RD.href('/tasks')}">看板</a>
            </div>
          </div>
          <div class="panel-body flush">
            ${open.map(t => U.taskRow(t)).join('') || '<div class="empty">没有进行中的任务</div>'}
            ${done.length ? `
            <details style="border-top:1px solid var(--line-soft)">
              <summary class="small faint" style="padding:10px 14px;cursor:pointer">已完成 ${done.length} 项</summary>
              <div>${done.map(t => U.taskRow(t)).join('')}</div>
            </details>` : ''}
          </div>
        </div>

        <div class="panel">
          <div class="panel-head">
            <div class="panel-title">日志<span class="cnt">${notes.length}</span></div>
            <div class="panel-actions">
              <a class="btn is-ghost is-mini" href="${RD.href('/notes')}">全部日志</a>
            </div>
          </div>
          <div class="panel-body">
            ${notes.slice(0, 6).map(n => `
              <div class="mrow">
                <div>
                  <b>${U.esc(n.title || '日志')}</b>
                  <div class="small faint">${U.esc(n.t)} · ${U.esc(U.meetLabel(n.period_id))}</div>
                  <div class="small muted" style="margin-top:3px">${U.esc((n.content || '').slice(0, 120))}</div>
                </div>
                <button class="btn is-mini is-ghost" onclick="noteEditor(${n.id})">编辑</button>
              </div>`).join('') || '<div class="empty">还没有日志</div>'}
          </div>
        </div>

        <div class="panel">
          <div class="panel-head">
            <div class="panel-title">演示<span class="cnt">${decks.length}</span></div>
            <div class="panel-actions">
              <a class="btn is-ghost is-mini" href="${RD.href('/edit?pid=' + encodeURIComponent(pid))}">新建演示</a>
            </div>
          </div>
          <div class="panel-body">
            ${decks.length ? `<div class="deck-grid">
              ${decks.map(d => `
                <div class="deck-card" onclick="location.href='${RD.href('/edit?id=' + encodeURIComponent(d.id))}'">
                  <div class="deck-thumb">
                    <div class="dt-eyebrow">组会汇报</div>
                    <div class="dt-title">${U.esc(d.name.split(' · ')[0])}</div>
                    <div class="dt-lead">${U.esc(d.name.split(' · ')[1] || '')}</div>
                    <div class="dt-rule"></div>
                    <div class="dt-cards"><i></i><i></i><i></i></div>
                  </div>
                  <div class="deck-body">
                    <div class="deck-name">${U.esc(d.name)}</div>
                    <div class="deck-meta">
                      <span>${d.pages} 页</span><span>·</span><span>${U.md(d.date)}</span>
                    </div>
                  </div>
                </div>`).join('')}
            </div>` : '<div class="empty">还没有演示</div>'}
          </div>
        </div>

        <div class="panel">
          <div class="panel-head">
            <div class="panel-title">文件<span class="cnt">${files.length}</span></div>
            <div class="panel-actions"><button class="btn is-ghost is-mini" onclick="RD.ui.pickFile('${pid}')">上传</button></div>
          </div>
          <div class="panel-body">
            ${files.length ? `<div style="display:flex;flex-wrap:wrap;gap:6px">
              ${files.map(f => `<a class="chip" href="${RD.api.file('/api/files/' + encodeURIComponent(f.id) + '?dl=1')}">${U.esc(f.name)}</a>`).join('')}
            </div>` : '<div class="empty">还没有文件</div>'}
          </div>
        </div>

      </div>

      <div class="stack">

        <div class="panel">
          <div class="panel-head">
            <div class="panel-title">组会排期</div>
            <div class="panel-actions"><span class="small faint">${follow ? '跟随全局' : '本课题单独排'}</span></div>
          </div>
          <div class="panel-body">
            <div class="field">
              <div class="field-label">跟随全局</div>
              <div class="field-ctl">
                <label class="small muted" style="display:flex;align-items:center;gap:6px">
                  <input type="checkbox" id="pj-follow" ${follow ? 'checked' : ''} onchange="projectFollowChange()">
                  用设置里的组会时间
                </label>
              </div>
            </div>
            <div class="field">
              <div class="field-label">每周</div>
              <div class="field-ctl" style="flex-wrap:wrap;gap:10px">
                ${[1,2,3,4,5,6,0].map((d, i) => `
                  <label class="small" style="display:flex;align-items:center;gap:4px">
                    <input type="checkbox" class="pj-d" value="${d}" ${days.indexOf(d) >= 0 ? 'checked' : ''} ${follow ? 'disabled' : ''}>
                    ${'一二三四五六日'[i]}
                  </label>`).join('')}
              </div>
            </div>
            <div class="field">
              <div class="field-label">时间</div>
              <div class="field-ctl">
                <input class="inp" id="pj-hour" type="time" value="${hour}" ${follow ? 'disabled' : ''}>
              </div>
            </div>
            <button class="btn is-primary" style="width:100%;margin-top:10px" onclick="saveProjectSchedule('${pid}')">保存排期</button>
          </div>
        </div>

        <div class="panel">
          <div class="panel-head">
            <div class="panel-title">下一次</div>
            <div class="panel-actions"><button class="btn is-ghost is-mini" onclick="newMeeting()">新建组会</button></div>
          </div>
          <div class="panel-body">
            ${next ? `
            <div class="period-card" style="cursor:pointer" onclick="openMeeting('${next.id}')">
              <div class="period-label">最近一场</div>
              <div class="countdown"><span class="cd-num">${Math.max(0, U.daysUntil(next.date))}</span><span class="cd-unit">天后</span></div>
              <div class="cd-when">${next.date} ${U.weekday(next.date)} ${U.meetHour(next)}</div>
              ${(next.projects || []).length > 1 ? `
              <div style="display:flex;gap:6px;flex-wrap:wrap;margin-top:10px">
                ${(next.projects || []).map(x => `<span class="chip">${U.esc(x.name)}</span>`).join('')}
              </div>` : ''}
            </div>
            <div style="margin-top:12px;display:flex;flex-direction:column;gap:6px;font-size:12px;color:var(--muted)">
              <div>演示 ${nextDecks.length} · 日志 ${nextNotes.length} · 任务 ${nextTasks.length} · 文件 ${nextFiles.length}</div>
            </div>
            <button class="btn" style="width:100%;margin-top:12px" onclick="openMeeting('${next.id}')">打开本次组会</button>
            <button class="btn is-ghost" style="width:100%;margin-top:6px" onclick="noteEditorFor('${next.id}','${pid}')">＋ 记本次日志</button>
            ` : '<div class="empty">还没有安排组会</div>'}
          </div>
        </div>

        <div class="panel">
          <div class="panel-head">
            <div class="panel-title">组会记录</div>
            <div class="panel-actions"><span class="small faint">${meets.length} 场</span></div>
          </div>
          <div class="panel-body">
            <div class="period-list">
              ${past.slice(0, 8).map(m => periodRow(m, false)).join('') || '<div class="empty">还没有开过的组会</div>'}
            </div>
            ${upcoming.length > 1 ? `
            <div class="note-inline-title">已排期</div>
            <div class="period-list">
              ${upcoming.slice(1).map(m => periodRow(m, false)).join('')}
            </div>` : ''}
          </div>
        </div>

      </div>
    </div>
  </div>`;

};

/* 排期：跟随全局就不写库，单独排就存这个课题自己的 */
function projectEdit(pid){
  const U = RD.util, D = RD.data;
  const p = (D.PROJECTS || []).find(x => x.id === pid);
  if (!p) return;
  RD.ui.modal(`
    <div class="modal-head">
      <div class="panel-title">编辑课题</div>
      <div class="panel-actions">
        <button class="btn is-mini is-primary" onclick="projectMetaSave('${pid}')">保存</button>
        <button class="btn is-mini" onclick="RD.ui.closeModal()">取消</button>
      </div>
    </div>
    <div class="modal-body">
      <div class="field"><div class="field-label">名称</div>
        <div class="field-ctl"><input class="inp" id="pe-name" value="${U.esc(p.name)}"></div></div>
      <div class="field"><div class="field-label">阶段</div>
        <div class="field-ctl"><input class="inp" id="pe-stage" value="${U.esc(p.stage || '')}"></div></div>
      <div class="field"><div class="field-label">角色</div>
        <div class="field-ctl"><input class="inp" id="pe-role" value="${U.esc(p.role || '')}"></div></div>
      <div class="field"><div class="field-label">进度 %</div>
        <div class="field-ctl"><input class="inp" id="pe-progress" type="number" min="0" max="100" value="${p.progress || 0}"></div></div>
    </div>`);
}

function projectMetaSave(pid){
  const U = RD.util;
  const name = ((U.$('#pe-name') || {}).value || '').trim();
  if (!name) return RD.ui.toast('名称不能为空');
  RD.api.updateProject(pid, {
    name,
    stage: (U.$('#pe-stage') || {}).value || '',
    role: (U.$('#pe-role') || {}).value || '',
    progress: parseInt((U.$('#pe-progress') || {}).value, 10) || 0
  }).then(() => { RD.ui.closeModal(); RD.ui.toast('已保存'); })
    .catch(e => RD.ui.toast(e.message));
}

function projectDelete(pid){
  if (!confirm('删除这个课题？课题下还有任务、日志、演示或文件时不能删除。')) return;
  RD.api.deleteProject(pid)
    .then(() => { location.href = RD.href('/projects'); })
    .catch(e => RD.ui.toast(e.message));
}

function saveProjectSchedule(pid){
  const U = RD.util;
  const follow = U.$('#pj-follow').checked;
  const body = follow
    ? {meeting_days:'', meeting_hour:''}
    : {
        meeting_days: U.$$('.pj-d').filter(el => el.checked).map(el => el.value).join(','),
        meeting_hour: U.$('#pj-hour').value
      };
  if (!follow && !body.meeting_days) return RD.ui.toast('至少选一天');

  RD.api.updateProject(pid, body)
    .then(() => RD.ui.toast('已保存排期'))
    .catch(e => RD.ui.toast(e.message));
}

function projectFollowChange(){
  const U = RD.util;
  const follow = U.$('#pj-follow').checked;
  U.$$('.pj-d').forEach(el => { el.disabled = follow; });
  const hour = U.$('#pj-hour');
  if (hour) hour.disabled = follow;
}

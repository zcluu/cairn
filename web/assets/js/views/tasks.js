/* ==========================================================================
   views/tasks.js —— 任务看板
   ========================================================================== */

RD.views.tasks = function(){
  const U = RD.util, D = RD.data;
  const mine = D.TASKS.filter(t => t.pid === RD.state.proj);

  const cols = [
    {k:'todo',  t:'待开始'},
    {k:'doing', t:'进行中'},
    {k:'done',  t:'已完成'}
  ];

  return `
  <div class="view-inner">
    <div class="page-head">
      <div>
        <div class="page-title">任务</div>
        <div class="page-sub">${U.esc(U.proj(RD.state.proj).name)} · 共 ${mine.length} 项</div>
      </div>
      <div class="spacer"></div>
      <button class="btn is-primary" onclick="RD.ui.openNew('task')">新建任务</button>
    </div>

    <div class="board">
      ${cols.map(c => {
        const list = mine.filter(t => t.status === c.k)
          .sort((a, b) => (a.due || '9999').localeCompare(b.due || '9999'));
        return `
        <div>
          <div class="col-head"><span class="t">${c.t}</span><span class="n">${list.length}</span></div>
          <div class="col">
            ${list.map(t => {
              const meet = U.meetOf(t.period_id);
              return `
              <div class="tcard ${t.status === 'done' ? 'is-done' : ''}" onclick="RD.util.toggleTask('${t.id}')">
                <div class="tt">${U.esc(t.title)}</div>
                <div class="tm">
                  <span class="chip is-line">${U.esc(t.tag)}</span>
                  ${meet ? `<span class="chip">组会 ${meet.date.slice(5)} ${U.meetHour(meet)}</span>` : ''}
                  <span class="due ${U.dueMeta(t).cls}">${U.dueMeta(t).text}</span>
                </div>
                <div style="display:flex;gap:6px;margin-top:8px" onclick="event.stopPropagation()">
                  <button class="btn is-mini is-ghost" onclick="taskEdit('${t.id}')">编辑</button>
                  <button class="btn is-mini is-ghost" onclick="taskDelete('${t.id}')">删除</button>
                </div>
              </div>`;
            }).join('') || '<div class="empty" style="padding:20px 0">空</div>'}
          </div>
        </div>`;
      }).join('')}
    </div>

    <div class="panel">
      <div class="panel-head">
        <div class="panel-title">进展时间线</div>
        <div class="panel-actions"><span class="small faint">全部课题</span></div>
      </div>
      <div class="panel-body">
        <ul class="timeline">
          ${(D.EVENTS || []).map(e => `
            <li class="${U.esc(e.cls || '')}">
              <div class="t-time">${U.esc(e.t)}</div>
              <div class="t-text">${U.esc(e.text)}</div>
            </li>`).join('') || '<li><div class="t-text faint">暂无进展记录</div></li>'}
        </ul>
      </div>
    </div>
  </div>`;
};

/* ---------------------------------------------------------------- 编辑 / 删除 */
function taskEdit(id){
  const U = RD.util, D = RD.data;
  const t = (D.TASKS || []).find(x => x.id === id);
  if (!t) return;

  const projOpts = (D.PROJECTS || []).map(p =>
    `<option value="${p.id}" ${p.id === t.pid ? 'selected' : ''}>${U.esc(p.name)}</option>`).join('');
  const cur = U.meetOf(t.period_id);
  // 已经挂过的那场即使开过了也要留在列表里，否则一保存就会被悄悄摘掉
  const meetOpts = '<option value="">不挂组会</option>' +
    (D.MEETINGS || []).filter(m => m.state === 'upcoming' || (cur && cur.id === m.id)).map(m =>
      `<option value="${m.id}" ${cur && cur.id === m.id ? 'selected' : ''}>${U.esc(m.label)} · ${m.date}</option>`).join('');
  const statusOpts = [['todo','待开始'],['doing','进行中'],['done','已完成']].map(([k, v]) =>
    `<option value="${k}" ${t.status === k ? 'selected' : ''}>${v}</option>`).join('');

  RD.ui.modal(`
    <div class="modal-head">
      <div class="panel-title">编辑任务</div>
      <div class="panel-actions">
        <button class="btn is-mini is-ghost" onclick="taskDelete('${t.id}')">删除</button>
        <button class="btn is-mini is-primary" onclick="taskSave('${t.id}')">保存</button>
        <button class="btn is-mini" onclick="RD.ui.closeModal()">取消</button>
      </div>
    </div>
    <div class="modal-body">
      <div class="field"><div class="field-label">标题</div>
        <div class="field-ctl"><input class="inp" id="t-title" value="${U.esc(t.title)}"></div></div>
      <div class="field"><div class="field-label">课题</div>
        <div class="field-ctl"><select class="inp" id="t-pid">${projOpts}</select></div></div>
      <div class="field"><div class="field-label">组会</div>
        <div class="field-ctl"><select class="inp" id="t-meet">${meetOpts}</select></div></div>
      <div class="field"><div class="field-label">标签</div>
        <div class="field-ctl"><input class="inp" id="t-tag" value="${U.esc(t.tag || '')}"></div></div>
      <div class="field"><div class="field-label">状态</div>
        <div class="field-ctl"><select class="inp" id="t-status">${statusOpts}</select></div></div>
    </div>`);
}

function taskSave(id){
  const U = RD.util;
  const title = (U.$('#t-title') || {}).value || '';
  if (!title.trim()) return RD.ui.toast('标题不能为空');
  const body = {
    title: title.trim(),
    project_id: (U.$('#t-pid') || {}).value || '',
    period_id: (U.$('#t-meet') || {}).value || '',
    tag: (U.$('#t-tag') || {}).value || '',
    status: (U.$('#t-status') || {}).value || 'todo'
  };
  RD.api.updateTask(id, body)
    .then(() => { RD.ui.closeModal(); RD.ui.toast('已保存'); })
    .catch(e => RD.ui.toast(e.message));
}

function taskDelete(id){
  if (!confirm('删除这个任务？进展记录也会一起删除。')) return;
  RD.api.deleteTask(id)
    .then(() => { RD.ui.closeModal(); RD.ui.toast('已删除'); })
    .catch(e => RD.ui.toast(e.message));
}

/* ==========================================================================
   views/notes.js —— 人工日志 / 组会日志
   日志属于某个课题，可以再挂到某一场组会；做 PPT 或简报时按课题/场次取用。
   ========================================================================== */

RD.views.notes = function(){
  const U = RD.util, D = RD.data;
  const filter = RD.state.noteFilter || 'all';
  const projFilter = RD.state.noteProj || 'all';
  const query = (RD.state.noteQuery || '').toLowerCase();

  let notes = (D.NOTES || []).slice();
  if (projFilter !== 'all') notes = notes.filter(n => n.pid === projFilter);
  if (filter !== 'all'){
    notes = notes.filter(n => {
      if (filter === 'none') return !n.period_id;
      const m = U.meetOf(n.period_id);
      return !!m && m.id === filter;
    });
  }
  if (query) notes = notes.filter(n => (n.title + ' ' + n.content).toLowerCase().includes(query));

  return `
  <div class="view-inner">
    <div class="page-head">
      <div>
        <div class="page-title">日志</div>
        <div class="page-sub">人工记录与组会纪要 · 归到课题，可挂到具体某一场</div>
      </div>
      <div class="spacer"></div>
      <button class="btn is-primary" onclick="noteEditor()">＋ 写日志</button>
    </div>

    <div class="panel">
      <div class="panel-head">
        <div class="panel-title">全部日志 <span class="faint" style="font-weight:400">${notes.length} 条</span></div>
        <div class="panel-actions">
          <input class="inp" id="note-q" placeholder="搜标题或正文" value="${U.esc(RD.state.noteQuery || '')}"
                 style="width:170px" oninput="noteSearch(this.value)">
          <select class="inp" style="width:140px" onchange="noteProjFilter(this.value)">
            <option value="all" ${projFilter==='all'?'selected':''}>全部课题</option>
            ${(D.PROJECTS||[]).map(p => `<option value="${p.id}" ${projFilter===p.id?'selected':''}>${U.esc(p.name)}</option>`).join('')}
          </select>
          <select class="inp" style="width:150px" onchange="noteFilter(this.value)">
            <option value="all" ${filter==='all'?'selected':''}>全部组会</option>
            <option value="none" ${filter==='none'?'selected':''}>未挂组会</option>
            ${(D.MEETINGS||[]).map(m => `<option value="${m.id}" ${filter===m.id?'selected':''}>${U.esc(m.label)} · ${m.date}</option>`).join('')}
          </select>
        </div>
      </div>
      <div class="panel-body">
        ${notes.length ? `<div class="note-list">${notes.map(n => `
          <div class="note-card">
            <div class="note-top">
              <div class="note-title">${U.esc(n.title || '（无标题）')}</div>
              <div class="note-meta">${U.esc(n.t)} · ${U.esc(U.proj(n.pid).name)} · ${U.esc(U.meetLabel(n.period_id))}</div>
            </div>
            <div class="note-body">${U.esc(n.content)}</div>
            <div class="note-actions">
              <button class="btn is-mini" onclick="noteEditor(${n.id})">编辑</button>
              <button class="btn is-mini is-ghost" onclick="noteDelete(${n.id})">删除</button>
            </div>
          </div>`).join('')}</div>` : '<div class="empty">还没有日志，点「写日志」记一条</div>'}
      </div>
    </div>
  </div>`;
};

function noteSearch(v){
  RD.state.noteQuery = v;
  clearTimeout(noteSearch.t);
  noteSearch.t = setTimeout(() => RD.mount('notes'), 200);
}

function noteFilter(v){
  RD.state.noteFilter = v;
  RD.mount('notes');
}

function noteProjFilter(v){
  RD.state.noteProj = v;
  RD.state.noteFilter = 'all';
  RD.mount('notes');
}

// 从组会页「记本次日志」进入：预选好场次和课题
function noteEditorFor(periodId, pid){
  noteEditor(0, periodId, pid);
}

function noteEditor(id, presetPeriod, presetPid){
  const U = RD.util, D = RD.data;
  const n = id ? (D.NOTES || []).find(x => x.id === id) : null;
  const pid = n ? n.pid : (presetPid || RD.state.proj || (D.PROJECTS[0] || {}).id || '');
  const preset = U.meetOf(n ? n.period_id : presetPeriod);
  const selectedPeriod = preset ? preset.id : '';
  const meets = (D.MEETINGS || []).filter(m => (m.pids || []).indexOf(pid) >= 0);

  RD.ui.modal(`
    <div class="modal-head">
      <div class="modal-title">${n ? '编辑日志' : '写日志'}</div>
      <div class="spacer"></div>
      <button class="btn is-mini is-primary" onclick="noteSave(${id || 0})">保存</button>
      <button class="btn is-mini is-ghost" onclick="RD.ui.closeModal()">取消</button>
    </div>
    <div class="modal-body">
      <div class="field"><div class="field-label">标题</div>
        <div class="field-ctl"><input class="inp" id="nt-title" placeholder="一句话说清这次记了什么"
          value="${n ? U.esc(n.title) : ''}"></div></div>
      <div class="field"><div class="field-label">课题</div>
        <div class="field-ctl"><select class="inp" id="nt-pid" onchange="noteProjectChange()">
          ${(D.PROJECTS || []).map(p => `<option value="${p.id}" ${pid === p.id ? 'selected' : ''}>${U.esc(p.name)}</option>`).join('')}
        </select></div></div>
      <div class="field"><div class="field-label">挂到组会</div>
        <div class="field-ctl"><select class="inp" id="nt-period">
          <option value="">不挂组会</option>
          ${meets.map(m => `<option value="${m.id}" ${selectedPeriod === m.id ? 'selected' : ''}>${U.esc(m.label)} · ${m.date} ${m.hour}</option>`).join('')}
        </select></div></div>
      <div class="field"><div class="field-label">正文</div>
        <div class="field-ctl"><textarea class="inp" id="nt-content" rows="14"
          placeholder="记录实验结论、组会讨论、待办……支持 Markdown">${n ? U.esc(n.content) : ''}</textarea></div></div>
    </div>`);
  setTimeout(() => { const el = document.getElementById('nt-title'); if (el) el.focus(); }, 50);
}

// 换课题后，组会下拉只留这个课题参与的场次
function noteProjectChange(){
  const U = RD.util, D = RD.data;
  const pid = U.$('#nt-pid').value;
  const sel = U.$('#nt-period');
  if (!sel) return;
  const cur = sel.value;
  const meets = (D.MEETINGS || []).filter(m => (m.pids || []).indexOf(pid) >= 0);
  sel.innerHTML = '<option value="">不挂组会</option>' + meets.map(m =>
    `<option value="${m.id}">${U.esc(m.label)} · ${m.date} ${m.hour}</option>`).join('');
  if (meets.some(m => m.id === cur)) sel.value = cur;
}

function noteSave(id){
  const v = sel => { const e = document.getElementById(sel); return e ? e.value.trim() : ''; };
  const content = v('nt-content');
  if (!content) return RD.ui.toast('正文不能为空');
  const pid = v('nt-pid');
  if (!pid) return RD.ui.toast('先选一个课题');
  const body = {title: v('nt-title'), content, period_id: v('nt-period'), project_id: pid};
  const done = () => { RD.ui.closeModal(); RD.api.reload(); RD.ui.toast('已保存'); };
  const req = id ? RD.api.updateNote(id, body) : RD.api.createNote(body);
  req.then(done).catch(e => RD.ui.toast(e.message));
}

function noteDelete(id){
  if (!confirm('删除这条日志？')) return;
  RD.api.deleteNote(id).then(() => RD.ui.toast('已删除')).catch(e => RD.ui.toast(e.message));
}

/* ==========================================================================
   views/notes.js —— 人工日志 / 组会日志
   日志是一等资料：有正文、可挂组会时段、能进简报。不再和 Agent 调度混在 events 里。
   ========================================================================== */

RD.views.notes = function(){
  const U = RD.util, D = RD.data;
  const filter = RD.state.noteFilter || 'all';
  const query = (RD.state.noteQuery || '').toLowerCase();

  let notes = (D.NOTES || []).slice();
  if (filter !== 'all') notes = notes.filter(n => filter === 'none' ? !n.period_id : n.period_id === filter);
  if (query) notes = notes.filter(n => (n.title + ' ' + n.content).toLowerCase().includes(query));

  const periodName = id => {
    const m = (D.MEETINGS || []).find(x => x.id === id);
    return m ? m.label + ' · ' + m.date : '未挂组会';
  };

  return `
  <div class="view-inner">
    <div class="page-head">
      <div>
        <div class="page-title">日志</div>
        <div class="page-sub">人工记录与组会纪要 · 有正文、能归档、做 PPT 时按周期取用</div>
      </div>
      <div class="spacer"></div>
      <button class="btn is-primary" onclick="noteEditor()">＋ 写日志</button>
    </div>

    <div class="panel">
      <div class="panel-head">
        <div class="panel-title">全部日志 <span class="faint" style="font-weight:400">${notes.length} 条</span></div>
        <div class="panel-actions">
          <input class="inp" id="note-q" placeholder="搜标题或正文" value="${U.esc(RD.state.noteQuery || '')}"
                 style="width:180px" oninput="noteSearch(this.value)">
          <select class="inp" style="width:150px" onchange="noteFilter(this.value)">
            <option value="all" ${filter==='all'?'selected':''}>全部组会</option>
            <option value="none" ${filter==='none'?'selected':''}>未挂组会</option>
            ${(D.MEETINGS||[]).map(m => `<option value="${m.id}" ${filter===m.id?'selected':''}>${U.esc(m.label)}</option>`).join('')}
          </select>
        </div>
      </div>
      <div class="panel-body">
        ${notes.length ? `<div class="note-list">${notes.map(n => `
          <div class="note-card">
            <div class="note-top">
              <div class="note-title">${U.esc(n.title || '（无标题）')}</div>
              <div class="note-meta">${U.esc(n.t)} · ${U.esc(periodName(n.period_id))}</div>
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

// 从组会页「记本次日志」进入：预选好组会时段
function noteEditorFor(periodId){
  noteEditor(0, periodId);
}

function noteEditor(id, presetPeriod){
  const U = RD.util, D = RD.data;
  const n = id ? (D.NOTES || []).find(x => x.id === id) : null;
  const selectedPeriod = n ? n.period_id : (presetPeriod || '');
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
      <div class="field"><div class="field-label">挂到组会</div>
        <div class="field-ctl"><select class="inp" id="nt-period">
          <option value="">不挂组会</option>
          ${(D.MEETINGS||[]).map(m => `<option value="${m.id}" ${selectedPeriod===m.id?'selected':''}>${U.esc(m.label)} · ${m.date}</option>`).join('')}
        </select></div></div>
      <div class="field"><div class="field-label">正文</div>
        <div class="field-ctl"><textarea class="inp" id="nt-content" rows="14"
          placeholder="记录实验结论、组会讨论、待办……支持 Markdown">${n ? U.esc(n.content) : ''}</textarea></div></div>
    </div>`);
  setTimeout(() => { const el = document.getElementById('nt-title'); if (el) el.focus(); }, 50);
}

function noteSave(id){
  const v = sel => { const e = document.getElementById(sel); return e ? e.value.trim() : ''; };
  const content = v('nt-content');
  if (!content) return RD.ui.toast('正文不能为空');
  const body = {title: v('nt-title'), content, period_id: v('nt-period')};
  const done = () => { RD.ui.closeModal(); RD.api.reload(); RD.ui.toast('已保存'); };
  const req = id ? RD.api.updateNote(id, body) : RD.api.createNote(body);
  req.then(done).catch(e => RD.ui.toast(e.message));
}

function noteDelete(id){
  if (!confirm('删除这条日志？')) return;
  RD.api.deleteNote(id).then(() => RD.ui.toast('已删除')).catch(e => RD.ui.toast(e.message));
}

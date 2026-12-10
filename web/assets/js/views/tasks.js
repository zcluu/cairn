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
              const meet = (D.MEETINGS || []).find(m => m.id === t.period_id);
              return `
              <div class="tcard ${t.status === 'done' ? 'is-done' : ''}" onclick="RD.util.toggleTask('${t.id}')">
                <div class="tt">${U.esc(t.title)}</div>
                <div class="tm">
                  <span class="chip is-line">${U.esc(t.tag)}</span>
                  ${meet ? `<span class="chip">组会 ${meet.date.slice(5)}</span>` : ''}
                  <span class="due ${U.dueMeta(t).cls}">${U.dueMeta(t).text}</span>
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

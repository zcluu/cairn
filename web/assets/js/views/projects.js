/* ==========================================================================
   views/projects.js —— 课题
   每张卡片都能点进课题详情：里面是任务、日志、演示、文件和这一课题的组会。
   ========================================================================== */

RD.views.projects = function(){
  const U = RD.util, D = RD.data;

  return `
  <div class="view-inner">
    <div class="page-head">
      <div>
        <div class="page-title">课题</div>
        <div class="page-sub">任务、日志、演示、文件都挂在课题下，点进去就是全部资料</div>
      </div>
      <div class="spacer"></div>
      <button class="btn is-primary" onclick="RD.ui.openNew('project')">新建课题</button>
    </div>

    <div class="deck-grid">
      ${D.PROJECTS.map(p => {
        const open = D.TASKS.filter(t => t.pid === p.id && t.status !== 'done').length;
        const done = D.TASKS.filter(t => t.pid === p.id && t.status === 'done').length;
        const notes = (D.NOTES || []).filter(n => n.pid === p.id).length;
        const decks = (D.DECKS || []).filter(d => d.pid === p.id).length;
        const files = (D.FILES || []).filter(f => f.pid === p.id).length;
        const next = U.nextMeet(p.id);
        return `
        <div class="card is-hover" style="padding:16px;cursor:pointer" onclick="openProject('${p.id}')">
          <div style="display:flex;align-items:center;gap:8px;margin-bottom:10px">
            <span class="badge is-accent">${U.esc(p.stage)}</span>
            <span class="badge">${U.esc(p.role)}</span>
          </div>
          <div class="card-title" style="font-size:15px">${U.esc(p.name)}</div>

          <div class="small faint" style="margin-top:6px">
            ${next
              ? `下次组会 ${U.md(next.date)} ${U.weekday(next.date)} ${U.meetHour(next)}`
              : '还没排组会'}
          </div>

          <div style="margin-top:12px">
            <div style="display:flex;justify-content:space-between;font-size:11px;color:var(--muted);margin-bottom:5px">
              <span>进度</span><span class="mono">${p.progress}%</span>
            </div>
            <div class="progress"><i style="width:${p.progress}%"></i></div>
          </div>

          <div style="display:flex;gap:12px;margin-top:12px;font-size:11.5px;color:var(--faint);flex-wrap:wrap">
            <span>进行中 ${open}</span>
            <span>已完成 ${done}</span>
            <span>日志 ${notes}</span>
            <span>演示 ${decks}</span>
            <span>文件 ${files}</span>
          </div>
        </div>`;
      }).join('') || '<div class="empty">还没有课题，先建一个</div>'}
    </div>

    <div class="panel">
      <div class="panel-head">
        <div class="panel-title">课题总览</div>
        <div class="panel-actions"><span class="small faint">按创建顺序</span></div>
      </div>
      <div class="panel-body flush">
        <table class="table">
          <thead><tr><th>课题</th><th>阶段</th><th>进行中</th><th>下次组会</th><th>进度</th><th></th></tr></thead>
          <tbody>
          ${D.PROJECTS.map(p => {
            const next = U.nextMeet(p.id);
            return `
            <tr>
              <td><b style="color:var(--ink)">${U.esc(p.name)}</b></td>
              <td><span class="badge is-accent">${U.esc(p.stage)}</span></td>
              <td class="num">${U.openTasks(p.id).length}</td>
              <td class="small muted">${next ? U.md(next.date) + ' ' + U.meetHour(next) : '—'}</td>
              <td style="width:160px">
                <div style="display:flex;align-items:center;gap:8px">
                  <div class="progress" style="flex:1"><i style="width:${p.progress}%"></i></div>
                  <span class="mono faint">${p.progress}%</span>
                </div>
              </td>
              <td style="text-align:right"><button class="btn is-mini is-ghost" onclick="openProject('${p.id}')">进入</button></td>
            </tr>`;
          }).join('')}
          </tbody>
        </table>
      </div>
    </div>
  </div>`;
};

/* 进课题详情：记下当前课题，再打开独立页面 */
function openProject(id){
  RD.util.setProject(id);
  location.href = RD.href('/project?id=' + encodeURIComponent(id));
}

/* ==========================================================================
   views/projects.js —— 课题
   ========================================================================== */

RD.views.projects = function(){
  const U = RD.util, D = RD.data;

  return `
  <div class="view-inner">
    <div class="page-head">
      <div>
        <div class="page-title">课题</div>
        <div class="page-sub">所有任务、组会、deck、文件都挂在课题下</div>
      </div>
      <div class="spacer"></div>
      <button class="btn is-primary" onclick="RD.ui.openNew('project')">新建课题</button>
    </div>

    <div class="deck-grid">
      ${D.PROJECTS.map(p => `
        <div class="card is-hover" style="padding:16px;cursor:pointer" onclick="switchProject('${p.id}')">
          <div style="display:flex;align-items:center;gap:8px;margin-bottom:10px">
            <span class="badge is-accent">${U.esc(p.stage)}</span>
            <span class="badge">${U.esc(p.role)}</span>
          </div>
          <div class="card-title" style="font-size:15px">${U.esc(p.name)}</div>
          <div class="small faint" style="margin-top:2px">截止 ${p.due}</div>

          <div style="margin-top:14px">
            <div style="display:flex;justify-content:space-between;font-size:11px;color:var(--muted);margin-bottom:5px">
              <span>进度</span><span class="mono">${p.progress}%</span>
            </div>
            <div class="progress"><i style="width:${p.progress}%"></i></div>
          </div>

          <div style="display:flex;gap:14px;margin-top:12px;font-size:11.5px;color:var(--faint)">
            <span>进行中 ${U.openTasks(p.id).length}</span>
            <span>已完成 ${D.TASKS.filter(t => t.pid === p.id && t.status === 'done').length}</span>
            <span>${U.esc(p.role)}</span>
          </div>
        </div>`).join('')}
    </div>

    <div class="panel">
      <div class="panel-head">
        <div class="panel-title">课题总览</div>
        <div class="panel-actions"><span class="small faint">按截止日排序</span></div>
      </div>
      <div class="panel-body flush">
        <table class="table">
          <thead><tr><th>课题</th><th>阶段</th><th>进行中</th><th>进度</th><th>截止</th><th></th></tr></thead>
          <tbody>
          ${D.PROJECTS.map(p => `
            <tr>
              <td><b style="color:var(--ink)">${U.esc(p.name)}</b></td>
              <td><span class="badge is-accent">${U.esc(p.stage)}</span></td>
              <td class="num">${U.openTasks(p.id).length}</td>
              <td style="width:160px">
                <div style="display:flex;align-items:center;gap:8px">
                  <div class="progress" style="flex:1"><i style="width:${p.progress}%"></i></div>
                  <span class="mono faint">${p.progress}%</span>
                </div>
              </td>
              <td class="mono faint">${p.due}</td>
              <td style="text-align:right"><button class="btn is-mini is-ghost" onclick="switchProject('${p.id}')">进入</button></td>
            </tr>`).join('')}
          </tbody>
        </table>
      </div>
    </div>
  </div>`;
};

/* 切课题：只改全局状态，留在本页 */
function switchProject(id){
  RD.util.setProject(id);
  RD.refresh();
}

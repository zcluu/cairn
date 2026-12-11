/* ==========================================================================
   views/outputs.js —— 产出与文件库
   合并 3：deck、日志、文献附件、实验数据全部进同一个文件库，
   靠 mount 字段区分挂载点，不再各存一份。
   ========================================================================== */

RD.views.outputs = function(){
  const U = RD.util, D = RD.data;

  return `
  <div class="view-inner">
    <div class="page-head">
      <div>
        <div class="page-title">产出</div>
        <div class="page-sub">论文、专利、代码、数据 · 统一文件库</div>
      </div>
      <div class="spacer"></div>
      <button class="btn" onclick="RD.ui.pickFile()">上传</button>
      <button class="btn is-primary" onclick="RD.ui.toast('成果从组会材料或文件库里挂过来，暂不支持直接新建')">新建成果</button>
    </div>

    <div class="grid-4">
      ${D.OUTPUTS.map(o => `
        <div class="metric">
          <div class="metric-label">${U.esc(o.type)}</div>
          <div class="metric-value" style="font-size:15px;font-weight:600;line-height:1.45;margin-top:4px">${U.esc(o.title)}</div>
          <div class="metric-sub">${U.esc(o.venue)}</div>
          <div class="progress" style="margin-top:10px"><i style="width:${o.pct}%"></i></div>
          <div style="display:flex;justify-content:space-between;margin-top:5px;font-size:10.5px;color:var(--faint)">
            <span>${U.esc(o.state)}</span><span class="mono">${o.pct}%</span>
          </div>
        </div>`).join('')}
    </div>

    <div class="panel">
      <div class="panel-head">
        <div class="panel-title">文件库<span class="cnt">${D.FILES.length}</span></div>
        <div class="panel-actions">
          <span class="chip is-line" style="border-color:var(--accent);color:var(--accent-ink)">全部</span>
          <span class="chip is-line">组会</span>
          <span class="chip is-line">文献</span>
          <span class="chip is-line">实验</span>
        </div>
      </div>

      <div class="panel-body" style="padding:12px 16px;border-bottom:1px solid var(--line-soft)">
        <div class="callout" style="font-size:12px">
          deck、讲稿、文献 PDF、实验数据都在这一个库里，按「挂载点」区分归属。每条可以改课题或删除，导出按筛选打包。
        </div>
      </div>

      <div class="panel-body flush">
        <table class="table">
          <thead>
            <tr><th style="width:40px"></th><th>文件名</th><th>挂载点</th><th>课题</th><th>来源</th><th class="num">大小</th><th style="width:70px">时间</th><th></th></tr>
          </thead>
          <tbody>
            ${D.FILES.map(f => `
              <tr>
                <td><div class="file-ico is-${f.kind}">${f.kind.toUpperCase()}</div></td>
                <td><a class="file-name" href="${U.esc(f.url)}?dl=1">${U.esc(f.name)}</a></td>
                <td><span class="chip is-line">${U.esc(f.mount)}</span></td>
                <td><select class="inp" style="width:140px" onchange="fileProjectChange('${f.id}', this.value)">
                  <option value="" ${f.pid ? '' : 'selected'}>不绑定课题</option>
                  ${(D.PROJECTS || []).map(p => `<option value="${p.id}" ${p.id === f.pid ? 'selected' : ''}>${U.esc(p.name)}</option>`).join('')}
                </select></td>
                <td class="small faint">${U.esc(f.from)}</td>
                <td class="num mono faint">${f.size}</td>
                <td class="small faint">${f.date}</td>
                <td><button class="btn is-mini is-ghost" onclick="fileDelete('${f.id}')">删除</button></td>
              </tr>`).join('')}
          </tbody>
        </table>
      </div>
    </div>
  </div>`;
};

function fileProjectChange(id, pid){
  RD.api.setFileProject(id, pid)
    .then(() => RD.ui.toast(pid ? '已改课题' : '已取消课题'))
    .catch(e => RD.ui.toast(e.message));
}

function fileDelete(id){
  if (!confirm('删除这个文件？')) return;
  RD.api.deleteFile(id)
    .then(() => RD.ui.toast('已删除'))
    .catch(e => RD.ui.toast(e.message));
}

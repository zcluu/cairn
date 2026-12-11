/* ==========================================================================
   ui.js —— 跨页面复用的浮层：命令面板 / 弹窗 / 摘要 / 新建表单 / 轻提示
   ========================================================================== */

window.RD = window.RD || {};

RD.ui = (function(){

  let mode = 'search';
  let sel = 0;
  let items = [];

  /* ------------------------------------------------------------ 轻提示 */
  function toast(msg){
    const el = document.createElement('div');
    el.className = 'toast';
    el.textContent = msg;
    document.body.appendChild(el);
    setTimeout(() => el.remove(), 2400);
  }

  /* ------------------------------------------------------------ 命令面板 */
  function paletteSource(){
    const D = RD.data;

    if (mode === 'project'){
      return D.PROJECTS.map(p => ({
        label: p.name, group: '课题',
        act(){
          RD.util.setProject(p.id);
          location.href = RD.href('/project?id=' + encodeURIComponent(p.id));
        }
      }));
    }

    if (mode === 'new'){
      return [
        {label:'新建任务', group:'操作', act(){ openNew('task'); }},
        {label:'新建课题', group:'操作', act(){ openNew('project'); }},
        {label:'新建 deck', group:'操作', act(){ openNew('deck'); }},
        {label:'上传文件', group:'操作', act(){ pickFile(); }}
      ];
    }

    const pages = D.NAV.map(n => ({
      label: n.label, group: '页面', act(){ location.href = n.href.charAt(0) === '#' ? n.href : RD.href(n.href); }
    }));

    const tasks = D.TASKS.map(t => ({
      label: t.title, group: '任务', act(){ location.href = RD.href('/tasks'); }
    }));

    const decks = D.DECKS.map(d => ({
      label: d.name, group: '演示', act(){ location.href = RD.href('/decks'); }
    }));

    return pages.concat(tasks, decks);
  }

  function draw(){
    const box = RD.util.$('#palette-list');
    if (!box) return;
    box.innerHTML = items.map((it, i) => `
      <div class="p-item ${i === sel ? 'is-sel' : ''}" data-i="${i}">
        <span>${RD.util.esc(it.label)}</span>
        <span class="g">${RD.util.esc(it.group)}</span>
      </div>`).join('') || '<div class="empty">没有匹配项</div>';

    RD.util.$$('.p-item', box).forEach(el => {
      el.addEventListener('click', () => run(+el.dataset.i));
    });
  }

  function open(m){
    mode = m || 'search';
    sel = 0;
    const overlay = RD.util.$('#overlay');
    if (!overlay) return;
    overlay.classList.add('is-open');
    const inp = RD.util.$('#palette-input');
    inp.value = '';
    inp.placeholder = mode === 'project' ? '切换课题…'
                    : mode === 'new'     ? '要新建什么…'
                    : '搜索或输入命令…';
    items = paletteSource();
    draw();
    setTimeout(() => inp.focus(), 30);
  }

  function close(){
    const overlay = RD.util.$('#overlay');
    if (overlay) overlay.classList.remove('is-open');
  }

  function filter(){
    const q = RD.util.$('#palette-input').value.trim().toLowerCase();
    const all = paletteSource();
    items = q ? all.filter(x => x.label.toLowerCase().includes(q)) : all;
    sel = 0;
    draw();
  }

  function run(i){
    const it = items[i];
    if (!it) return;
    close();
    it.act();
  }

  function key(e){
    const n = items.length;
    if (e.key === 'Escape'){ close(); return; }
    if (e.key === 'ArrowDown'){ e.preventDefault(); sel = (sel + 1) % Math.max(1, n); draw(); }
    if (e.key === 'ArrowUp'){ e.preventDefault(); sel = (sel - 1 + n) % Math.max(1, n); draw(); }
    if (e.key === 'Enter'){ e.preventDefault(); run(sel); }
  }

  /* ------------------------------------------------------------ 弹窗 */
  function modal(html){
    const box = RD.util.$('#modal-box');
    if (!box) return;
    box.innerHTML = html;
    RD.util.$('#modal-overlay').classList.add('is-open');
  }

  function closeModal(){
    const ov = RD.util.$('#modal-overlay');
    if (ov) ov.classList.remove('is-open');
  }

  /* ------------------------------------------------------------ 摘要 */
  async function digest(range){
    range = range || 'today';
    let d;
    try {
      d = await RD.api.digest(range);
    } catch(e){
      toast(e.message);
      return;
    }

    const tabs = [
      {k:'today',   label:'今日'},
      {k:'week',    label:'本周'},
      {k:'meeting', label:'本次组会'}
    ];

    modal(`
      <div class="modal-head">
        <div class="panel-title">${RD.util.esc(d.title)}</div>
        <span class="badge">${RD.util.esc(d.sub)}</span>
        <div class="panel-actions">
          <button class="btn is-mini" onclick="RD.ui.copyDigest('${range}')">复制</button>
          ${RD.api.isDesktop() ? '' : `<a class="btn is-mini" href="${RD.api.file('/api/digest.md?range=' + range)}">导出 .md</a>`}
          <button class="btn is-mini is-ghost" onclick="RD.ui.closeModal()">关闭</button>
        </div>
      </div>
      <div class="modal-body">
        <div style="display:flex;gap:6px;margin-bottom:16px">
          ${tabs.map(t => `
            <button class="btn is-mini ${t.k === range ? 'is-primary' : 'is-ghost'}"
                    onclick="RD.ui.digest('${t.k}')">${t.label}</button>`).join('')}
          <span class="small faint" style="margin-left:auto;align-self:center">
            同一套引擎：日报、周报、组会摘要
          </span>
        </div>

        <div class="slide-demo" style="margin:0;padding:20px 24px">
          ${d.sections.map((s, i) => `
            <h2 style="margin-top:${i === 0 ? '0' : '18px'}">${RD.util.esc(s.h)}</h2>
            <ul style="margin:6px 0 0;padding-left:18px;font-size:13px;line-height:1.9;color:var(--body)">
              ${s.items.map(x => `<li>${RD.util.esc(x)}</li>`).join('')}
            </ul>`).join('')}
        </div>

        <div class="callout" style="margin-top:16px;font-size:12px">
          内容由服务端从任务、事件、会话派生，改完数据重新生成即可。
        </div>
      </div>`);
  }

  async function copyDigest(range){
    try {
      const d = await RD.api.digest(range);
      const text = '# ' + d.title + '\n\n' + d.sub + '\n' +
        d.sections.map(s => '\n## ' + s.h + '\n\n' + s.items.map(i => '- ' + i).join('\n')).join('\n');
      RD.util.copy(text);
    } catch(e){
      toast('复制失败');
    }
  }

  /* ------------------------------------------------------------ 新建表单 */
  // 课题可以不绑：选中空值时，组会相关控件跟着失效
  function newTaskPidChange(pid){
    const bind = RD.util.$('#f-bind');
    if (!bind) return;
    const due = RD.util.$('#f-due');
    bind.disabled = !pid;
    if (!pid) bind.checked = false;
    if (due) due.disabled = bind.checked;
  }

  function openNew(type){
    const D = RD.data;
    const opts = '<option value="">不绑定课题</option>' + D.PROJECTS.map(p =>
      `<option value="${p.id}" ${p.id === RD.state.proj ? 'selected' : ''}>${RD.util.esc(p.name)}</option>`).join('');

    // 默认挂到本课题下一次组会，截止日直接显示那一场，省得用户自己算
    const nextMeet = RD.util.nextMeet(RD.state.proj);
    const bindDate = nextMeet ? nextMeet.date : RD.util.today();

    const forms = {
      task: `
        <div class="field"><div class="field-label">标题</div>
          <div class="field-ctl"><input class="inp" id="f-title" placeholder="要做什么"></div></div>
        <div class="field"><div class="field-label">课题</div>
          <div class="field-ctl"><select class="inp" id="f-pid" onchange="RD.ui.newTaskPidChange(this.value)">${opts}</select></div></div>
        <div class="field"><div class="field-label">截止日</div>
          <div class="field-ctl"><input class="inp" id="f-due" type="date" value="${bindDate}" disabled></div></div>
        <div class="field"><div class="field-label">组会</div>
          <div class="field-ctl">
            <label class="small muted" style="display:flex;align-items:center;gap:6px">
              <input type="checkbox" id="f-bind" checked
                onchange="RD.util.$('#f-due').disabled = this.checked">
              挂到本课题下一次组会（截止日跟着组会走）
            </label>
          </div></div>
        <div class="field"><div class="field-label">标签</div>
          <div class="field-ctl"><input class="inp" id="f-tag" placeholder="实验 / 写作 / 组会"></div></div>`,
      project: `
        <div class="field"><div class="field-label">名称</div>
          <div class="field-ctl"><input class="inp" id="f-name" placeholder="课题名称"></div></div>
        <div class="field"><div class="field-label">阶段</div>
          <div class="field-ctl"><input class="inp" id="f-stage" placeholder="调研 / 实验 / 撰写"></div></div>`,
      deck: `
        <div class="field"><div class="field-label">名称</div>
          <div class="field-ctl"><input class="inp" id="f-name" placeholder="例如：第 13 次组会汇报"></div></div>
        <div class="field"><div class="field-label">课题</div>
          <div class="field-ctl"><select class="inp" id="f-pid">${opts}</select></div></div>`
    };

    const titles = {task:'新建任务', project:'新建课题', deck:'新建 deck'};

    modal(`
      <div class="modal-head">
        <div class="panel-title">${titles[type]}</div>
        <div class="panel-actions">
          <button class="btn is-mini is-primary" onclick="RD.ui.submitNew('${type}')">保存</button>
          <button class="btn is-mini is-ghost" onclick="RD.ui.closeModal()">取消</button>
        </div>
      </div>
      <div class="modal-body">${forms[type]}</div>`);

    setTimeout(() => {
      const first = RD.util.$('#f-title') || RD.util.$('#f-name');
      if (first) first.focus();
      const pidSel = RD.util.$('#f-pid');
      if (type === 'task' && pidSel) newTaskPidChange(pidSel.value);
    }, 40);
  }

  async function submitNew(type){
    const val = id => { const el = RD.util.$(id); return el ? el.value.trim() : ''; };
    try {
      if (type === 'task'){
        const title = val('#f-title');
        if (!title) return toast('标题不能为空');
        const bindEl = RD.util.$('#f-bind');
        const bind = bindEl ? bindEl.checked : true;
        await RD.api.createTask({
          pid: val('#f-pid'), title, tag: val('#f-tag'),
          due: bind ? '' : val('#f-due'), bind
        });
      } else if (type === 'project'){
        const name = val('#f-name');
        if (!name) return toast('名称不能为空');
        await RD.api.createProject({name, stage: val('#f-stage')});
      } else {
        const name = val('#f-name');
        if (!name) return toast('名称不能为空');
        await RD.api.createDeck({pid: val('#f-pid'), name});
      }
      closeModal();
      toast('已保存');
    } catch(e){
      toast(e.message);
    }
  }

  /* ------------------------------------------------------------ 上传 */
  function pickFile(pid){
    const input = document.createElement('input');
    input.type = 'file';
    input.onchange = async () => {
      const f = input.files && input.files[0];
      if (!f) return;
      try {
        await RD.api.upload(f, {mount:'未分类', source:'Web', project_id: pid || RD.state.proj || ''});
        toast('已上传 ' + f.name);
      } catch(e){
        toast(e.message);
      }
    };
    input.click();
  }

  /* ------------------------------------------------------------ 初始化 */
  function init(){
    const overlay = RD.util.$('#overlay');
    if (overlay){
      overlay.addEventListener('click', e => { if (e.target === overlay) close(); });
      const inp = RD.util.$('#palette-input');
      inp.addEventListener('input', filter);
      inp.addEventListener('keydown', key);
    }

    const mo = RD.util.$('#modal-overlay');
    if (mo) mo.addEventListener('click', e => { if (e.target === mo) closeModal(); });

    document.addEventListener('keydown', e => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k'){ e.preventDefault(); open(); }
      if (e.key === 'Escape'){ close(); closeModal(); }
    });
  }

  return {toast, open, close, modal, closeModal, digest, copyDigest,
          openNew, submitNew, newTaskPidChange, pickFile, init, filter, key, run};
})();

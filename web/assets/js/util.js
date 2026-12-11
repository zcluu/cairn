/* ==========================================================================
   util.js —— 全局状态与小工具
   所有日期都以服务端下发的 TODAY 为准，避免客户端时区漂移。
   ========================================================================== */

window.RD = window.RD || {};

RD.state = {
  view: 'overview',
  proj: localStorage.getItem('rd-proj') || '',
  theme: localStorage.getItem('rd-theme') || 'default',
  deckTab: 'list',
  setTab: 'general',
  mobileTab: 'remote',
  month: '' // 组会日历当前月 YYYY-MM
};

/* 桌面壳会在地址后面带 ?shell=desktop，记下来，换页也不丢 */
(function(){
  try{
    if (new URLSearchParams(location.search).get('shell') === 'desktop'){
      localStorage.setItem('rd-shell', 'desktop');
    }
  }catch(e){}
})();

/* 主题在脚本加载时立刻落到 <html> 上，避免换页闪回默认主题 */
(function(){
  const q = new URLSearchParams(location.search).get('theme');
  if (q === 'default' || q === 'night'){
    RD.state.theme = q;
    try { localStorage.setItem('rd-theme', q); } catch(e){}
  }
  document.documentElement.dataset.theme = RD.state.theme;
})();

RD.util = {

  $(sel, root){ return (root || document).querySelector(sel); },

  $$(sel, root){ return Array.prototype.slice.call((root || document).querySelectorAll(sel)); },

  esc(s){
    return String(s == null ? '' : s).replace(/[&<>"]/g, c => (
      {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]
    ));
  },

  today(){
    return RD.data.TODAY || new Date().toISOString().slice(0, 10);
  },

  proj(id){
    return RD.data.PROJECTS.find(p => p.id === id) || RD.data.PROJECTS[0] || {id:'', name:'未选择课题'};
  },

  openTasks(pid){
    return RD.data.TASKS.filter(t => t.pid === pid && t.status !== 'done');
  },

  lampClass(s){
    return {work:'is-work', wait:'is-wait', err:'is-err', done:'is-done', idle:'is-idle'}[s] || 'is-idle';
  },

  lampText(s){
    return {work:'运行', wait:'待确认', err:'失败', done:'完成', idle:'空闲'}[s] || '空闲';
  },

  /* 距今天的天数，正数表示还有几天 */
  daysUntil(dateStr){
    if (!dateStr) return 0;
    const a = new Date(dateStr + 'T00:00:00');
    const b = new Date(this.today() + 'T00:00:00');
    return Math.round((a - b) / 86400000);
  },

  /* 12-09 */
  md(dateStr){ return dateStr ? dateStr.slice(5) : ''; },

  weekday(dateStr){
    const w = ['周日','周一','周二','周三','周四','周五','周六'];
    const d = new Date(dateStr + 'T00:00:00');
    return isNaN(d) ? '' : w[d.getDay()];
  },

  dueMeta(t){
    if (t.status === 'done') return {cls:'', text:'已完成'};
    if (!t.due) return {cls:'', text:'无截止'};
    const d = this.daysUntil(t.due);
    if (d < 0) return {cls:'is-late', text:'逾期 ' + (-d) + ' 天'};
    if (d === 0) return {cls:'is-today', text:'今天到期'};
    if (d === 1) return {cls:'', text:'明天'};
    return {cls:'', text:this.md(t.due)};
  },

  /* ------------------------------------------------------------ 组会
     一场组会由若干课题的参与行组成，材料挂的是行 id；对外统一用场次 id。 */
  meetHour(m){
    return (m && m.hour) || (RD.data.MEETING && RD.data.MEETING.hour) || '14:00';
  },

  meetOf(periodID){
    if (!periodID) return null;
    const list = RD.data.MEETINGS || [];
    return list.find(m => m.id === periodID) ||
           list.find(m => (m.rows || []).some(r => r.id === periodID)) || null;
  },

  inMeet(m, periodID){
    if (!m || !periodID) return false;
    return m.id === periodID || (m.rows || []).some(r => r.id === periodID);
  },

  nextMeet(pid){
    return (RD.data.MEETINGS || [])
      .filter(m => m.state === 'upcoming' && (!pid || (m.pids || []).indexOf(pid) >= 0))
      .sort((a, b) => (a.date + a.hour).localeCompare(b.date + b.hour))[0] || null;
  },

  /* 组会显示名：日志、课题页、组会页共用 */
  meetLabel(periodID){
    const m = this.meetOf(periodID);
    return m ? m.label + ' · ' + m.date : '未挂组会';
  },

  /* 复制到剪贴板，带 textarea 兜底（非安全上下文也能用） */
  copy(text, okMsg){
    const done = () => RD.ui.toast(okMsg || '已复制');
    const fallback = () => {
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      try {
        document.execCommand('copy');
        done();
      } catch(e){
        RD.ui.toast('复制失败');
      }
      ta.remove();
    };
    if (navigator.clipboard && navigator.clipboard.writeText){
      navigator.clipboard.writeText(text).then(done, fallback);
      return;
    }
    fallback();
  },

  /* 任务行：概览和课题页共用 */
  taskRow(t){
    const d = this.dueMeta(t);
    const isDone = t.status === 'done';
    return `
  <div class="task-row ${isDone ? 'is-done' : ''}" onclick="RD.util.toggleTask('${t.id}')">
    <div class="check"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor"><path d="M20 6L9 17l-5-5"/></svg></div>
    <div class="task-main">
      <div class="task-title">${this.esc(t.title)}</div>
      <div class="task-meta">
        <span class="chip is-line">${this.esc(t.tag || '任务')}</span>
      </div>
    </div>
    <div class="task-right"><span class="due ${d.cls}">${d.text}</span></div>
  </div>`;
  },

  setTheme(id){
    RD.state.theme = id;
    document.documentElement.dataset.theme = id;
    try { localStorage.setItem('rd-theme', id); } catch(e){}
  },

  setProject(id){
    RD.state.proj = id;
    try { localStorage.setItem('rd-proj', id); } catch(e){}
  },

  toggleTask(id){
    RD.api.toggleTask(id).catch(e => RD.ui.toast(e.message));
  }
};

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

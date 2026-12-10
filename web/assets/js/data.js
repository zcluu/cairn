/* ==========================================================================
   data.js —— 静态配置 + 运行时数据容器
   所有业务数据由 /api/bootstrap 填充，这个文件不再存 mock。
   ========================================================================== */

window.RD = window.RD || {};

RD.data = {
  /* 导航：新增一个模块只需要在这里加一条 + 一个 views 文件 + 一个 html */
  NAV: [
    {view:'overview', label:'概览',   href:'#/'},
    {view:'projects', label:'课题',   href:'#/projects', countKey:'projects'},
    {view:'tasks',    label:'任务',   href:'#/tasks',    countKey:'openTasks'},
    {view:'meetings', label:'组会',   href:'#/meetings'},
    {view:'notes',    label:'日志',   href:'#/notes'},
    {view:'decks',    label:'演示',   href:'#/decks'},
    {view:'agent',    label:'Agent',  href:'#/agent',    countKey:'agent'},
    {view:'outputs',  label:'产出',   href:'#/outputs'},
    {view:'settings', label:'设置',   href:'#/settings', group:'系统'}
  ],

  THEMES: [
    {id:'default', name:'白天', color:'#3b5bdb'},
    {id:'night',   name:'夜晚', color:'#7c93f5'}
  ],

  /* 运行时容器，由 api.js 填充 */
  PROJECTS: [],
  TASKS: [],
  MEETINGS: [],
  DECKS: [],
  SESSIONS: [],
  EVENTS: [],
  NOTES: [],
  FILES: [],
  OUTPUTS: [],
  NOTIFY_RULES: [],
  ACTIVITY: [],
  TODAY: '',
  AGENT: 'idle',
  REMOTE: {},
  DATADIR: './data'
};

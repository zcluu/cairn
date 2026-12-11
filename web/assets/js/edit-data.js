/* ==========================================================================
   edit-data.js —— 页编辑器的静态数据与模板
   纯常量，无状态、无副作用；edit.js 通过 RD.editData 取用。
   ========================================================================== */

window.RD = window.RD || {};

RD.editData = {
  /* iframe 里的画布样式，覆盖主题默认边距 */
  EDIT_CSS: [
    "html{overflow:hidden}",
    "html,body{margin:0;padding:0;background:var(--surface)}",
    "body{font-family:var(--sans);font-size:15px;line-height:1.72;color:var(--body)}",
    ".slide{max-width:none;margin:0;padding:44px 56px 60px;min-height:520px;outline:none}",
    ".slide:focus{outline:none}",
    "a{cursor:default}",
    "::selection{background:rgba(59,91,219,.16)}",
    "[data-blk-hover]{outline:1px dashed rgba(59,91,219,.5);outline-offset:8px;border-radius:2px}"
  ].join(""),

  /* 目标面板：哪些标签/类名算文字块，哪些算容器 */
  TEXT_TAGS: { H1: 1, H2: 1, H3: 1, H4: 1, P: 1, LI: 1, TH: 1, TD: 1, FIGCAPTION: 1, CODE: 1, FOOTER: 1 },
  TEXT_CLASSES: ["metric-value", "callout-title", "takeaway", "badge", "quote"],
  BOX_SEL: ".grid, .steps, .timeline, .table-wrap, ul, ol",

  /* 结构面板按钮 */
  TABLE_ACTS: [
    { key: "row+", label: "加行" }, { key: "row-", label: "删行" },
    { key: "col+", label: "加列" }, { key: "col-", label: "删列" },
    { key: "table-", label: "删表", danger: true }
  ],
  ITEM_ACTS: [{ key: "item+", label: "加项" }, { key: "item-", label: "删项", danger: true }],
  IMG_ACTS: [{ key: "img+", label: "换图" }, { key: "img-", label: "删图", danger: true }],

  /* 插入面板模板 */
  TPL: {
    h2: "<h2>小标题</h2>",
    p: "<p>正文内容。</p>",
    ul: "<ul><li>要点一</li><li>要点二</li><li>要点三</li></ul>",
    split: '<div class="split"><div><h3>左栏</h3><p>左栏内容。</p></div><div><h3>右栏</h3><p>右栏内容。</p></div></div>',
    cards: '<div class="grid">' +
      '<div class="card"><h3>卡片一</h3><p>说明。</p></div>' +
      '<div class="card"><h3>卡片二</h3><p>说明。</p></div>' +
      '<div class="card"><h3>卡片三</h3><p>说明。</p></div>' +
      "</div>",
    metrics: '<div class="grid">' +
      '<div class="metric"><p class="metric-label">指标</p><p class="metric-value">00</p><p class="metric-note">说明</p></div>' +
      '<div class="metric"><p class="metric-label">指标</p><p class="metric-value">00</p><p class="metric-note">说明</p></div>' +
      '<div class="metric"><p class="metric-label">指标</p><p class="metric-value">00</p><p class="metric-note">说明</p></div>' +
      "</div>",
    steps: '<div class="steps">' +
      '<div class="step"><span class="no">01</span><h3>第一步</h3><p>说明。</p></div>' +
      '<div class="step"><span class="no">02</span><h3>第二步</h3><p>说明。</p></div>' +
      '<div class="step"><span class="no">03</span><h3>第三步</h3><p>说明。</p></div>' +
      "</div>",
    timeline: '<ul class="timeline">' +
      '<li class="timeline-item"><span class="timeline-date">第一阶段</span><h4>做了什么</h4><p>说明。</p></li>' +
      '<li class="timeline-item"><span class="timeline-date">第二阶段</span><h4>做了什么</h4><p>说明。</p></li>' +
      "</ul>",
    table: '<div class="table-wrap"><table class="table">' +
      "<thead><tr><th>项目</th><th>结果</th></tr></thead>" +
      "<tbody><tr><td>—</td><td>—</td></tr><tr><td>—</td><td>—</td></tr></tbody>" +
      "</table></div>",
    quote: '<blockquote class="quote"><p>引用一句话。</p><footer>—— 出处</footer></blockquote>',
    callout: '<div class="callout"><p class="callout-title">提示</p><p>内容。</p></div>',
    takeaway: '<p class="takeaway">结论一句话。</p>',
    code: '<div class="code"><div class="code-head"><span class="dots"><i></i><i></i><i></i></span><span>文件名</span></div><pre><code>code</code></pre></div>'
  }
};

/* ==========================================================================
   views/decks.js —— 演示：文稿 / 组件库 / 版本对比
   ========================================================================== */

RD.views.decks = function(){
  const tab = (RD.state.deckTab === 'lib') ? 'lib' : 'list';
  const desk = RD.api.isDesktop();

  return `
  <div class="view-inner">
    <div class="page-head">
      <div>
        <div class="page-title">演示</div>
        <div class="page-sub">HTML 汇报页 · 所见即所得编辑${desk ? '' : ' · 手机遥控在 <a href="/mobile">/mobile</a>'}</div>
      </div>
      <div class="spacer"></div>
      ${desk ? '' : '<a class="btn" href="/mobile">手机遥控</a>'}
      <a class="btn is-primary" href="${RD.href('/edit?pid=' + encodeURIComponent(RD.state.proj))}">新建 deck</a>
    </div>

    <div class="tabs">
      <div class="tab ${tab === 'list' ? 'is-active' : ''}" onclick="setDeckTab('list')">文稿</div>
      <div class="tab ${tab === 'lib'  ? 'is-active' : ''}" onclick="setDeckTab('lib')">组件库</div>
    </div>

    ${tab === 'list' ? deckList() : ''}
    ${tab === 'lib'  ? deckLib()  : ''}
  </div>`;
};

function setDeckTab(tab){
  RD.state.deckTab = tab;
  RD.refresh();
}

function deckProjectChange(id, pid){
  RD.api.setDeckProject(id, pid)
    .then(() => RD.ui.toast(pid ? '已改课题' : '已取消课题'))
    .catch(e => RD.ui.toast(e.message));
}

function deckMetaSave(id){
  const U = RD.util;
  const name = ((U.$('#dk-name') || {}).value || '').trim();
  if (!name) return RD.ui.toast('名称不能为空');
  const date = (U.$('#dk-date') || {}).value || '';
  RD.api.updateDeck(id, {name, date})
    .then(() => RD.ui.toast('已保存'))
    .catch(e => RD.ui.toast(e.message));
}

function deckDelete(id){
  if (!confirm('删除这份演示？页面和版本历史会一起删除。')) return;
  RD.api.deleteDeck(id)
    .then(() => { RD.ui.closeModal(); RD.ui.toast('已删除'); })
    .catch(e => RD.ui.toast(e.message));
}

/* ---------------------------------------------------------------- 文稿 */
function deckList(){
  const U = RD.util, D = RD.data;
  const R = D.REMOTE || {};
  const today = U.today();

  return `
  <div class="deck-grid">
    ${D.DECKS.map(d => {
      // 演示日期已经过去的稿子标一下，避免和本周要讲的那份混在一起
      const past = d.date && d.date < today;
      return `
      <div class="deck-card${past ? ' is-past' : ''}" onclick="openDeck('${d.id}')">
        <div class="deck-thumb">
          <div class="dt-eyebrow">组会汇报</div>
          <div class="dt-title">${U.esc(d.name.split(' · ')[0])}</div>
          <div class="dt-lead">${U.esc(d.name.split(' · ')[1] || '')}</div>
          <div class="dt-rule"></div>
          <div class="dt-cards"><i></i><i></i><i></i></div>
        </div>
        <div class="deck-body">
          <div class="deck-name">${U.esc(d.name)}</div>
          <div class="deck-meta">
            <span>${d.pages} 页</span><span>·</span>
            <span>${d.date.slice(5)}</span>
            ${(R.presenting && R.deck_id === d.id)
              ? `<span class="badge is-green" style="margin-left:auto">演示中 · 第 ${R.page} 页</span>`
              : (past ? '<span class="badge" style="margin-left:auto">已过期</span>' : '')}
          </div>
        </div>
      </div>`;
    }).join('')}
  </div>`;
}

/* ---------------------------------------------------------------- 组件库 */
function deckLib(){
  return `
  <div class="callout" style="margin-bottom:16px">
    下面是可复用的汇报组件，切换右上角主题可以验证白天/夜晚两套主题是否一致生效。
  </div>

  <div class="slide-demo">
    <div class="eyebrow">组会汇报 · 示例</div>
    <h1>课题进展</h1>
    <p class="lead">从数据到结论</p>
    <hr class="rule" style="margin:14px 0">

    <div class="grid">
      <div class="card"><div class="label">01 回顾</div><div class="small muted">上次做到哪，遗留什么问题。</div></div>
      <div class="card"><div class="label">02 进展</div><div class="small muted">四步验证，当前卡在第 3 步。</div></div>
      <div class="card"><div class="label">03 下一步</div><div class="small muted">先定位问题，再谈推广。</div></div>
    </div>

    <h2>指标</h2>
    <div class="metric-row">
      <div class="metric"><div class="v">12</div><div class="l">实验组</div></div>
      <div class="metric"><div class="v">0.4%</div><div class="l">误差</div></div>
      <div class="metric"><div class="v">3</div><div class="l">轮验证</div></div>
    </div>

    <h2>流程</h2>
    <div class="steps">
      <div class="step"><span class="n">01</span><div>完成可行性验证</div></div>
      <div class="step"><span class="n">02</span><div>跑通 baseline</div></div>
      <div class="step"><span class="n">03</span><div>定位异常点</div></div>
    </div>

    <div class="recap">
      <div class="recap-label">上次讲到</div>
      <div>完成可行性验证，误差 0.4%。遗留问题：异常点还没有解释清楚。</div>
    </div>

    <div class="quote">把「能跑」变成「知道为什么能跑」，才算做完。</div>

    <div class="takeaway">下一步只做一件事：把曲线画出来，别的都往后排。</div>
  </div>

  <div class="panel">
    <div class="panel-head"><div class="panel-title">可复用组件清单</div></div>
    <div class="panel-body flush">
      <table class="table">
        <thead><tr><th>组件</th><th>类名</th><th>用途</th><th>状态</th></tr></thead>
        <tbody>
          <tr><td>封面</td><td class="mono">.slide / .eyebrow / h1 / .lead</td><td>每次汇报第一页</td><td><span class="badge is-green">可用</span></td></tr>
          <tr><td>三栏卡片</td><td class="mono">.grid / .card / .label</td><td>回顾 · 进展 · 下一步</td><td><span class="badge is-green">可用</span></td></tr>
          <tr><td>指标</td><td class="mono">.metric / .metric-value</td><td>数字结论</td><td><span class="badge is-green">可用</span></td></tr>
          <tr><td>步骤流</td><td class="mono">.steps / .step</td><td>实验流程</td><td><span class="badge is-green">可用</span></td></tr>
          <tr><td>前情回顾</td><td class="mono">.recap</td><td>组会开头</td><td><span class="badge is-green">可用</span></td></tr>
          <tr><td>引用</td><td class="mono">.quote</td><td>观点强调</td><td><span class="badge is-green">可用</span></td></tr>
          <tr><td>结论条</td><td class="mono">.takeaway</td><td>每页收口</td><td><span class="badge is-green">可用</span></td></tr>
          <tr><td>时间线</td><td class="mono">.timeline</td><td>研究进程</td><td><span class="badge is-green">可用</span></td></tr>
          <tr><td>表格</td><td class="mono">.table / .num</td><td>数据与结果</td><td><span class="badge is-green">可用</span></td></tr>
          <tr><td>代码 / 图</td><td class="mono">.code / .figure</td><td>片段与插图</td><td><span class="badge is-green">可用</span></td></tr>
          <tr><td>分栏</td><td class="mono">.split</td><td>对照 / 并列</td><td><span class="badge is-green">可用</span></td></tr>
          <tr><td>提示框</td><td class="mono">.callout</td><td>风险与结论</td><td><span class="badge is-green">可用</span></td></tr>
        </tbody>
      </table>
    </div>
  </div>`;
}

/* ---------------------------------------------------------------- 弹窗 */

// 用 iframe 渲染真实页面，deck.css 不污染外壳
function pageFrame(html, height){
  const theme = document.documentElement.dataset.theme || 'default';
  const doc = `<!DOCTYPE html><html data-theme="${theme}"><head><meta charset="utf-8">
    <link rel="stylesheet" href="/assets/css/tokens.css">
    <link rel="stylesheet" href="/assets/css/deck.css">
    <style>html,body{margin:0;background:var(--surface)}
    .slide{padding:28px 34px 34px;min-height:0}</style>
    </head><body>${html}</body></html>`;
  return `<iframe style="width:100%;height:${height || 300}px;border:0;border-radius:6px;background:var(--surface)"
    srcdoc="${doc.replace(/"/g, '&quot;')}"></iframe>`;
}

function openDeck(id){
  const U = RD.util;
  const d = RD.data.DECKS.find(x => x.id === id);
  if (!d) return;

  const R = RD.data.REMOTE || {};
  const live = R.presenting && R.deck_id === d.id;
  const projOpts = '<option value="">不绑定课题</option>' + (RD.data.PROJECTS || []).map(p =>
    `<option value="${p.id}" ${p.id === d.pid ? 'selected' : ''}>${U.esc(p.name)}</option>`).join('');

  RD.ui.modal(`
    <div class="modal-head">
      <div class="panel-title">${U.esc(d.name)}</div>
      <span class="badge">${d.pages} 页</span>
      ${live ? `<span class="badge is-green">演示中 · 第 ${R.page} 页</span>` : ''}
      <div class="panel-actions">
        ${live
          ? '<a class="btn is-mini is-primary" href="/mobile">跳到遥控器</a>'
          : (RD.api.isDesktop() ? '' : '<a class="btn is-mini" href="/mobile">遥控</a>')}
        <button class="btn is-mini" onclick="openShare('${d.id}')">分享</button>
        <a class="btn is-mini" href="/present?id=${d.id}" target="_parent">放映</a>
        <a class="btn is-mini is-primary" href="/edit?id=${d.id}">打开编辑</a>
        <button class="btn is-mini is-ghost" onclick="deckDelete('${d.id}')">删除</button>
        <button class="btn is-mini is-ghost" onclick="RD.ui.closeModal()">关闭</button>
      </div>
    </div>
    <div class="modal-body">
      <div class="field"><div class="field-label">课题</div>
        <div class="field-ctl"><select class="inp" onchange="deckProjectChange('${d.id}', this.value)">${projOpts}</select></div></div>
      <div class="field"><div class="field-label">名称</div>
        <div class="field-ctl"><input class="inp" id="dk-name" value="${U.esc(d.name)}"></div></div>
      <div class="field"><div class="field-label">日期</div>
        <div class="field-ctl"><input class="inp" id="dk-date" type="date" value="${U.esc(d.date || '')}"></div></div>
      <div style="margin:2px 0 14px"><button class="btn is-mini" onclick="deckMetaSave('${d.id}')">保存名称与日期</button></div>
      <div data-deck-preview>
        <div class="small faint">正在读取页面…</div>
      </div>
    </div>`);

  RD.api.req('/api/decks/' + id + '/doc').then(doc => {
    const box = document.querySelector('[data-deck-preview]');
    if (!box) return;

    const first = (doc.pages && doc.pages[0]) ? doc.pages[0].html : '';
    const notes = (doc.pages && doc.pages[0]) ? doc.pages[0].notes : '';

    box.innerHTML = `
      ${first ? pageFrame(first, 340) : '<div class="empty">这份演示还没有页</div>'}
      <div class="callout" style="margin-top:14px">
        <b>第 1 页</b>${notes ? ' · 讲稿：' + U.esc(notes) : ''}
        ${doc.styles ? ' · 含自定义样式' : ''}
      </div>
      <div class="panel" style="margin-top:14px">
        <div class="panel-head"><div class="panel-title">全部页面</div>
          <div class="panel-actions"><span class="small faint">${doc.pages.length} 页</span></div></div>
        <div class="panel-body">
          <div class="small muted" style="line-height:2">
            ${doc.pages.map((p, i) => `<span class="chip" style="margin:0 6px 6px 0">${String(i + 1).padStart(2, '0')} ${U.esc(pageTitle(p.html))}</span>`).join('')}
          </div>
        </div>
      </div>`;
  }).catch(e => {
    const box = document.querySelector('[data-deck-preview]');
    if (box) box.innerHTML = `<div class="empty">读取失败：${U.esc(e.message)}</div>`;
  });
}

function pageTitle(html){
  const box = document.createElement('div');
  box.innerHTML = html;
  const h = box.querySelector('h1, h2, h3');
  const t = String((h || box).textContent || '').replace(/\s+/g, ' ').trim();
  return t.length > 18 ? t.slice(0, 18) + '…' : (t || '空白页');
}

/* ---------------------------------------------------------------- 分享 */

let shareDeckID = '';
let shareCurrent = null;

function openShare(id){
  const U = RD.util;
  const d = RD.data.DECKS.find(x => x.id === id);
  if (!d) return;

  shareDeckID = id;
  shareCurrent = null;

  RD.ui.modal(`
    <div class="modal-head">
      <div class="panel-title">分享 · ${U.esc(d.name)}</div>
      <span class="badge">链接 + 六位密钥</span>
      <div class="panel-actions">
        <button class="btn is-mini is-ghost" onclick="RD.ui.closeModal()">关闭</button>
      </div>
    </div>
    <div class="modal-body" data-share-body>
      <div class="small faint">正在读取分享状态…</div>
    </div>`);

  RD.api.req('/api/decks/' + encodeURIComponent(id) + '/share')
    .then(info => renderShare(info))
    .catch(e => {
      const box = document.querySelector('[data-share-body]');
      if (box) box.innerHTML = `<div class="empty">读取失败：${U.esc(e.message)}</div>`;
    });
}

function renderShare(info){
  const U = RD.util;
  const box = document.querySelector('[data-share-body]');
  if (!box) return;
  shareCurrent = info;

  if (!info.active){
    box.innerHTML = `
      <div class="field">
        <div class="field-label">有效期</div>
        <div class="field-ctl">
          <select class="inp" data-share-ttl style="max-width:150px">${shareTTLOptions('86400')}</select>
          <button class="btn is-primary" onclick="createShareLink()">生成分享链接</button>
        </div>
      </div>`;
    return;
  }

  const link = shareURL(info);
  const expired = !!info.expired;
  box.innerHTML = `
    <div class="share-key-row">
      <div>
        <div class="share-key" data-share-key>${U.esc(info.key)}</div>
        <div class="small faint">六位密钥</div>
      </div>
      <div class="share-key-side">
        <span class="badge ${expired ? 'is-red' : 'is-green'}">${expired ? '已过期' : '有效'}</span>
        <button class="btn is-mini" onclick="copyShareKey()" ${expired ? 'disabled' : ''}>复制密钥</button>
      </div>
    </div>

    <div class="field">
      <div class="field-label">分享链接</div>
      <div class="field-ctl">
        <input class="inp is-mono" readonly value="${U.esc(link)}" data-share-link>
        <button class="btn is-mini" onclick="copyShareLink()" ${expired ? 'disabled' : ''}>复制链接</button>
      </div>
    </div>

    <div class="field">
      <div class="field-label">有效期</div>
      <div class="field-ctl">
        <span class="small ${expired ? '' : 'muted'}">${U.esc(shareExpiryText(info))}</span>
      </div>
    </div>

    <div class="field">
      <div class="field-label">重新生成</div>
      <div class="field-ctl">
        <select class="inp" data-share-ttl style="max-width:150px">${shareTTLOptions('86400')}</select>
        <button class="btn" onclick="createShareLink()">生成新密钥</button>
        <button class="btn is-danger" onclick="stopShare()">停止分享</button>
      </div>
    </div>`;
}

function shareTTLOptions(selected){
  return [['3600','1 小时'], ['86400','24 小时'], ['604800','7 天'], ['2592000','30 天'], ['0','永久']]
    .map(([v, label]) => `<option value="${v}" ${String(selected) === v ? 'selected' : ''}>${label}</option>`)
    .join('');
}

function shareURL(info){
  const base = String(info.base || location.origin).replace(/\/+$/, '');
  return base + info.path + '?key=' + encodeURIComponent(info.key);
}

function shareExpiryText(info){
  if (!info.expires_at) return '永久有效';
  const t = new Date(info.expires_at);
  if (isNaN(t.getTime())) return info.expires_at;
  const p = n => String(n).padStart(2, '0');
  const s = `${t.getFullYear()}-${p(t.getMonth() + 1)}-${p(t.getDate())} ${p(t.getHours())}:${p(t.getMinutes())}`;
  return info.expired ? `已于 ${s} 过期` : `有效期至 ${s}`;
}

async function createShareLink(){
  const sel = document.querySelector('[data-share-ttl]');
  const ttl = sel ? Number(sel.value) || 0 : 0;
  try {
    const info = await RD.api.post('/api/decks/' + encodeURIComponent(shareDeckID) + '/share', {ttl});
    renderShare(info);
    RD.ui.toast('分享链接已生成');
  } catch(e){
    RD.ui.toast(e.message);
  }
}

async function stopShare(){
  if (!confirm('停止分享后，旧链接会立即失效。继续？')) return;
  try {
    await RD.api.req('/api/decks/' + encodeURIComponent(shareDeckID) + '/share', {method: 'DELETE'});
    const info = await RD.api.req('/api/decks/' + encodeURIComponent(shareDeckID) + '/share');
    renderShare(info);
    RD.ui.toast('分享已关闭');
  } catch(e){
    RD.ui.toast(e.message);
  }
}

function copyShareLink(){
  if (!shareCurrent) return;
  RD.util.copy(shareURL(shareCurrent), '链接已复制');
}

function copyShareKey(){
  if (!shareCurrent) return;
  RD.util.copy(shareCurrent.key, '密钥已复制');
}

/* ==========================================================================
   views/mobile.js —— 手机端
   遥控与状态屏合并成一个页面，两个 tab 共用同一份服务端状态。
   ========================================================================== */

RD.views.mobile = function(){
  return RD.state.mobileTab === 'status' ? mobileStatus() : mobileRemote();
};

/* ---------------------------------------------------------------- 遥控 */
function mobileRemote(){
  const U = RD.util, D = RD.data;
  const R = D.REMOTE || {};
  const d = D.DECKS.find(x => x.id === R.deck_id) || D.DECKS[0];

  if (!d){
    return `<div class="m-pad"><div class="empty">还没有 deck</div></div>`;
  }

  const page = R.page || 1;
  const pages = R.pages || 1;

  return `
  <div class="m-pad">
    <div class="m-label">当前演示</div>
    <div class="m-title">${U.esc(d.name)}</div>
    <div class="m-sub">第 ${page} / ${pages} 页</div>

    <div class="m-slide">
      <div class="m-slide-eyebrow">${U.esc(R.eyebrow || '预览')}</div>
      <div class="m-slide-title">${U.esc(R.title || d.name.split(' · ')[0])}</div>
      <div class="m-slide-body">${U.esc(R.lead || d.name.split(' · ')[1] || '')}</div>
      <div class="m-slide-note">${page} / ${pages}${R.note ? ' · ' + U.esc(R.note) : ''}</div>
    </div>

    <div class="m-ctrl">
      <button class="m-btn" onclick="RD.api.remote('prev')" ${page <= 1 ? 'disabled style="opacity:.45"' : ''}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M15 6l-6 6 6 6"/></svg>
        上一页
      </button>
      <button class="m-btn is-primary" onclick="RD.api.remote('next')" ${page >= pages ? 'disabled style="opacity:.45"' : ''}>
        下一页
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M9 6l6 6-6 6"/></svg>
      </button>
    </div>

    <div class="m-meta">
      <span class="lamp is-done"></span>
      <span>已连接 · SSE</span>
      <span class="m-dot">·</span>
      <span>翻页会同步到桌面端</span>
    </div>
  </div>`;
}

/* ---------------------------------------------------------------- 状态 */
function mobileStatus(){
  const U = RD.util, D = RD.data;
  const open = D.TASKS.filter(t => t.pid === RD.state.proj && t.status !== 'done').slice(0, 3);
  const next = D.MEETINGS.find(m => m.state === 'upcoming' &&
    (!m.pid || !RD.state.proj || m.pid === RD.state.proj));
  const hour = (D.MEETING && D.MEETING.hour) || '14:00';

  return `
  <div class="m-pad">
    <div class="m-agent">
      <span class="lamp ${U.lampClass(D.AGENT)} m-lamp"></span>
      <div>
        <div class="m-agent-state">${U.lampText(D.AGENT)}</div>
        <div class="m-sub">${D.SESSIONS.filter(s => s.state === 'work' || s.state === 'wait').length} 个活跃会话</div>
      </div>
    </div>

    <div class="m-countdown">
      <div class="m-label">下次组会</div>
      <div class="m-cd"><b>${next ? Math.max(0, U.daysUntil(next.date)) : '—'}</b><span>天后</span></div>
      <div class="m-sub">${next ? next.date + ' ' + U.weekday(next.date) + ' ' + hour : '未安排'}</div>
    </div>

    <div class="m-label" style="margin-top:18px">今日待办</div>
    <div class="m-list">
      ${open.map(t => `
        <div class="m-item">
          <span class="m-check"></span>
          <div class="m-item-main">
            <div class="m-item-title">${U.esc(t.title)}</div>
            <div class="m-sub">${U.esc(t.tag)} · ${U.dueMeta(t).text}</div>
          </div>
        </div>`).join('') || '<div class="m-item"><div class="m-item-main"><div class="m-sub">没有待办</div></div></div>'}
    </div>

    <div class="m-label" style="margin-top:18px">最近</div>
    <div class="m-list">
      ${D.ACTIVITY.slice(0, 3).map(a => `
        <div class="m-item">
          <span class="lamp is-idle" style="margin-top:6px"></span>
          <div class="m-item-main">
            <div class="m-item-title">${U.esc(a.obj)}</div>
            <div class="m-sub">${U.esc(a.detail)} · ${U.esc(a.t)}</div>
          </div>
        </div>`).join('') || '<div class="m-item"><div class="m-item-main"><div class="m-sub">还没有记录</div></div></div>'}
    </div>

    <div class="m-foot">数据与桌面端同一份，改这里也会同步过去</div>
  </div>`;
}

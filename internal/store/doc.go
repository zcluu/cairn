package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"researchd/internal/model"
)

/* ==========================================================================
   Deck 整份文档：编辑器一次读、一次写，放映页也读这一份。
   一页就是一段 <section class="slide">…</section>，讲稿存在 data-notes 上，
   文件落盘格式保持统一。
   ========================================================================== */

const maxDeckPages = 200

// wrapSection 保证一页是完整的 <section class="slide">，老数据只存了片段也能渲染。
func wrapSection(html string) string {
	h := strings.TrimSpace(html)
	if h == "" || strings.HasPrefix(h, "<section") {
		return h
	}
	return `<section class="slide">` + h + `</section>`
}

// normalizePages 把编辑器传来的页收拾干净：去空白、补 section 外壳、限页数。
func normalizePages(in []model.DeckPage) ([]model.DeckPage, error) {
	out := make([]model.DeckPage, 0, len(in))
	for _, p := range in {
		html := wrapSection(p.HTML)
		if html == "" {
			continue
		}
		out = append(out, model.DeckPage{
			Ord:   len(out) + 1,
			HTML:  html,
			Notes: strings.TrimSpace(p.Notes),
		})
	}
	if len(out) == 0 {
		return nil, errors.New("至少要有一页")
	}
	if len(out) > maxDeckPages {
		return nil, fmt.Errorf("最多 %d 页", maxDeckPages)
	}
	return out, nil
}

func (s *Store) DeckDoc(id string) (*model.DeckDoc, error) {
	d := &model.DeckDoc{ID: id}
	var date, upd string
	err := s.DB.QueryRow(`SELECT name, COALESCE(note,''), COALESCE(styles,''), rev,
		COALESCE(deck_date,''), updated_at FROM decks WHERE id=?`, id).
		Scan(&d.Name, &d.Note, &d.Styles, &d.Rev, &date, &upd)
	if err != nil {
		return nil, err
	}
	d.Date = date
	if d.Date == "" {
		if t, err := time.Parse(time.RFC3339, upd); err == nil {
			d.Date = t.In(CST).Format("2006-01-02")
		}
	}

	rows, err := s.DB.Query(`SELECT ord, html, COALESCE(notes,'') FROM deck_pages
		WHERE deck_id=? ORDER BY ord`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	d.Pages = []model.DeckPage{}
	for rows.Next() {
		var p model.DeckPage
		if err := rows.Scan(&p.Ord, &p.HTML, &p.Notes); err != nil {
			return nil, err
		}
		p.HTML = wrapSection(p.HTML)
		d.Pages = append(d.Pages, p)
	}
	return d, rows.Err()
}

// SaveDeckDoc 整份覆盖。内容没变就不动版本号，避免刷出一堆空快照。
func (s *Store) SaveDeckDoc(id string, in *model.DeckDoc) (int, error) {
	old, err := s.DeckDoc(id)
	if err != nil {
		return 0, err
	}
	pages, err := normalizePages(in.Pages)
	if err != nil {
		return 0, err
	}

	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "未命名演示文稿"
	}
	styles := strings.ReplaceAll(strings.TrimSpace(in.Styles), "</style", "<\\/style")

	same := name == old.Name &&
		strings.TrimSpace(in.Note) == old.Note &&
		styles == old.Styles &&
		in.Date == old.Date &&
		samePages(old.Pages, pages)
	if same {
		return old.Rev, nil
	}

	rev := old.Rev + 1
	now := Now().Format(time.RFC3339)

	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	// 先把被覆盖的这一版存成快照，改坏了还能退回去。
	// 空 deck（刚建、还没写页）不算一版，存了也恢复不了。
	if len(old.Pages) > 0 {
		snap, _ := json.Marshal(old)
		if _, err := tx.Exec(`INSERT INTO deck_revs(deck_id,rev,pages,note,snapshot,created_at)
			VALUES(?,?,?,?,?,?)`, id, old.Rev, len(old.Pages), old.Note, string(snap), now); err != nil {
			return 0, err
		}
		// 只留最近 50 版，别让历史把库撑大
		if _, err := tx.Exec(`DELETE FROM deck_revs WHERE deck_id=? AND rev <= ?`,
			id, old.Rev-50); err != nil {
			return 0, err
		}
	}

	if _, err := tx.Exec(`UPDATE decks SET name=?, note=?, styles=?, deck_date=?, pages=?, rev=?,
		updated_at=? WHERE id=?`,
		name, strings.TrimSpace(in.Note), styles, in.Date, len(pages), rev, now, id); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`DELETE FROM deck_pages WHERE deck_id=?`, id); err != nil {
		return 0, err
	}
	for _, p := range pages {
		if _, err := tx.Exec(`INSERT INTO deck_pages(deck_id,ord,html,notes) VALUES(?,?,?,?)`,
			id, p.Ord, p.HTML, p.Notes); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return rev, nil
}

// CreateDeckDoc 新建一份，第一次保存时由编辑器调用。
func (s *Store) CreateDeckDoc(pid string, in *model.DeckDoc) (*model.DeckDoc, error) {
	pages, err := normalizePages(in.Pages)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "未命名演示文稿"
	}
	styles := strings.ReplaceAll(strings.TrimSpace(in.Styles), "</style", "<\\/style")

	if pid == "" {
		s.DB.QueryRow(`SELECT id FROM projects ORDER BY created_at LIMIT 1`).Scan(&pid)
	}
	id := NewID("d")
	now := Now().Format(time.RFC3339)

	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`INSERT INTO decks(id,project_id,name,pages,rev,note,styles,deck_date,created_at,updated_at)
		VALUES(?,?,?,?,1,?,?,?,?,?)`,
		id, pid, name, len(pages), strings.TrimSpace(in.Note), styles, in.Date, now, now); err != nil {
		return nil, err
	}
	for _, p := range pages {
		if _, err := tx.Exec(`INSERT INTO deck_pages(deck_id,ord,html,notes) VALUES(?,?,?,?)`,
			id, p.Ord, p.HTML, p.Notes); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.DeckDoc(id)
}

func samePages(a, b []model.DeckPage) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].HTML != b[i].HTML || a[i].Notes != b[i].Notes {
			return false
		}
	}
	return true
}

// DeckRev 是历史列表里的一条：只给元信息，正文要点开才读。
type DeckRev struct {
	Rev   int    `json:"rev"`
	Pages int    `json:"pages"`
	Note  string `json:"note"`
	At    string `json:"at"`
}

// DeckRevs 列出一份 deck 存过的旧版本，新的在前。
func (s *Store) DeckRevs(deckID string) ([]DeckRev, error) {
	rows, err := s.DB.Query(`SELECT rev,pages,COALESCE(note,''),created_at
		FROM deck_revs WHERE deck_id=? ORDER BY rev DESC`, deckID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DeckRev{}
	for rows.Next() {
		var r DeckRev
		var at string
		if err := rows.Scan(&r.Rev, &r.Pages, &r.Note, &at); err != nil {
			return nil, err
		}
		if t, err := time.Parse(time.RFC3339, at); err == nil {
			r.At = t.In(CST).Format("2006-01-02 15:04")
		} else {
			r.At = at
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// DeckRevDoc 读回某一版快照。
func (s *Store) DeckRevDoc(deckID string, rev int) (*model.DeckDoc, error) {
	var raw string
	if err := s.DB.QueryRow(`SELECT snapshot FROM deck_revs WHERE deck_id=? AND rev=?`,
		deckID, rev).Scan(&raw); err != nil {
		return nil, err
	}
	var d model.DeckDoc
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return nil, err
	}
	d.ID = deckID
	return &d, nil
}

// DeckDiff 比较两版：哪些页新增、删除、改写。只报结构，不贴整段 HTML。
func (s *Store) DeckDiff(deckID string, from, to int) (map[string]any, error) {
	a, err := s.DeckRevDoc(deckID, from)
	if err != nil {
		return nil, fmt.Errorf("没有 v%d：%w", from, err)
	}
	var b *model.DeckDoc
	if to <= 0 {
		b, err = s.DeckDoc(deckID)
	} else {
		b, err = s.DeckRevDoc(deckID, to)
	}
	if err != nil {
		return nil, fmt.Errorf("没有 v%d：%w", to, err)
	}

	pages := []map[string]any{}
	n := len(a.Pages)
	if len(b.Pages) > n {
		n = len(b.Pages)
	}
	changed := 0
	for i := 0; i < n; i++ {
		switch {
		case i >= len(a.Pages):
			pages = append(pages, map[string]any{"ord": i + 1, "change": "added"})
			changed++
		case i >= len(b.Pages):
			pages = append(pages, map[string]any{"ord": i + 1, "change": "removed"})
			changed++
		default:
			pa, pb := a.Pages[i], b.Pages[i]
			if pa.HTML != pb.HTML || pa.Notes != pb.Notes {
				what := []string{}
				if pa.HTML != pb.HTML {
					what = append(what, "html")
				}
				if pa.Notes != pb.Notes {
					what = append(what, "notes")
				}
				pages = append(pages, map[string]any{
					"ord": i + 1, "change": "changed", "fields": what,
					"before": excerptText(pa.HTML, 60), "after": excerptText(pb.HTML, 60),
				})
				changed++
			}
		}
	}
	return map[string]any{
		"from": from, "to": b.Rev, "pages_before": len(a.Pages), "pages_after": len(b.Pages),
		"changed": changed, "pages": pages,
		"name": map[string]string{"before": a.Name, "after": b.Name},
	}, nil
}

func excerptText(html string, n int) string {
	text := strings.NewReplacer("<", " ", ">", " ", "\n", " ", "\t", " ").Replace(html)
	r := []rune(strings.Join(strings.Fields(text), " "))
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return string(r)
}

// ---------------------------------------------------------------- 骨架

// Skeleton 是新建演示时可选的结构模板，省得从空白页开始。
type Skeleton struct {
	Name  string   `json:"name"`
	Desc  string   `json:"desc"`
	Pages []string `json:"pages"`
}

func Skeletons() []Skeleton {
	return []Skeleton{
		{
			Name: "组会汇报",
			Desc: "结论先行，再讲证据和下一步",
			Pages: []string{
				`<section class="slide"><p class="eyebrow">组会汇报</p><h1>一句话结论</h1><p class="lead">这周做了什么、拿到什么、下周做什么。</p></section>`,
				`<section class="slide"><p class="eyebrow">01 — 进展</p><h2>本周完成</h2><ul><li>第一件事</li><li>第二件事</li></ul></section>`,
				`<section class="slide"><p class="eyebrow">02 — 数据</p><h2>关键结果</h2><div class="grid"><div class="metric"><p class="metric-label">指标</p><p class="metric-value">00</p><p class="metric-note">对比基线</p></div><div class="metric"><p class="metric-label">指标</p><p class="metric-value">00</p><p class="metric-note">对比基线</p></div></div></section>`,
				`<section class="slide"><p class="eyebrow">03 — 问题</p><h2>卡在哪</h2><div class="callout"><p class="callout-title">风险</p><p>说清楚影响面和需要的支持。</p></div></section>`,
				`<section class="slide"><p class="eyebrow">04 — 下一步</p><h2>下周计划</h2><div class="steps"><div class="step"><span class="no">01</span><h3>第一步</h3><p>说明。</p></div><div class="step"><span class="no">02</span><h3>第二步</h3><p>说明。</p></div></div></section>`,
			},
		},
		{
			Name: "开题答辩",
			Desc: "问题、现状、方法、计划",
			Pages: []string{
				`<section class="slide"><p class="eyebrow">开题答辩</p><h1>课题名称</h1><p class="lead">副标题：一句话说清要解决什么。</p></section>`,
				`<section class="slide"><p class="eyebrow">01 — 背景</p><h2>为什么做这件事</h2><p>领域现状与缺口。</p><blockquote class="quote"><p>引用一句有分量的判断。</p><footer>—— 出处</footer></blockquote></section>`,
				`<section class="slide"><p class="eyebrow">02 — 方法</p><h2>怎么做</h2><div class="split"><div><h3>技术路线</h3><p>关键步骤。</p></div><div><h3>创新点</h3><p>和已有工作的差别。</p></div></div></section>`,
				`<section class="slide"><p class="eyebrow">03 — 计划</p><h2>时间安排</h2><ul class="timeline"><li class="timeline-item"><span class="timeline-date">第一年</span><h4>打基础</h4><p>说明。</p></li><li class="timeline-item"><span class="timeline-date">第二年</span><h4>出结果</h4><p>说明。</p></li></ul></section>`,
			},
		},
		{
			Name: "实验报告",
			Desc: "设置、结果、消融、结论",
			Pages: []string{
				`<section class="slide"><p class="eyebrow">实验报告</p><h1>实验标题</h1><p class="lead">一句话结论。</p></section>`,
				`<section class="slide"><p class="eyebrow">01 — 设置</p><h2>实验设置</h2><div class="table-wrap"><table class="table"><thead><tr><th>项目</th><th>配置</th></tr></thead><tbody><tr><td>数据集</td><td>—</td></tr><tr><td>基线</td><td>—</td></tr></tbody></table></div></section>`,
				`<section class="slide"><p class="eyebrow">02 — 结果</p><h2>主结果</h2><div class="table-wrap"><table class="table"><thead><tr><th>方法</th><th>指标</th></tr></thead><tbody><tr><td>基线</td><td>—</td></tr><tr><td>ours</td><td>—</td></tr></tbody></table></div></section>`,
				`<section class="slide"><p class="eyebrow">03 — 结论</p><h2>结论</h2><p class="takeaway">一句话结论。</p></section>`,
			},
		},
		{
			Name: "文献综述",
			Desc: "按脉络分组，不按时间罗列",
			Pages: []string{
				`<section class="slide"><p class="eyebrow">文献综述</p><h1>主题名称</h1><p class="lead">范围与时间跨度。</p></section>`,
				`<section class="slide"><p class="eyebrow">01 — 脉络</p><h2>三条主线</h2><div class="grid"><div class="card"><h3>方向一</h3><p>代表工作。</p></div><div class="card"><h3>方向二</h3><p>代表工作。</p></div><div class="card"><h3>方向三</h3><p>代表工作。</p></div></div></section>`,
				`<section class="slide"><p class="eyebrow">02 — 缺口</p><h2>还没解决的</h2><ul><li>缺口一</li><li>缺口二</li></ul></section>`,
			},
		},
	}
}

package store

import (
	"database/sql"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"researchd/internal/model"
)

// ---------------------------------------------------------------- 读取

func (s *Store) Bootstrap() (*model.Bootstrap, error) {
	b := &model.Bootstrap{Today: Today()}
	var err error
	if b.Projects, err = s.Projects(); err != nil {
		return nil, err
	}
	if b.Tasks, err = s.Tasks(); err != nil {
		return nil, err
	}
	if b.Meetings, err = s.Meetings(); err != nil {
		return nil, err
	}
	if b.Decks, err = s.Decks(); err != nil {
		return nil, err
	}
	if b.Sessions, err = s.Sessions(); err != nil {
		return nil, err
	}
	if b.Events, err = s.Events(10); err != nil {
		return nil, err
	}
	if b.Notes, err = s.Notes("", 200); err != nil {
		return nil, err
	}
	b.Meeting = s.MeetingConfig()
	if b.Files, err = s.Files(); err != nil {
		return nil, err
	}
	if b.Outputs, err = s.Outputs(); err != nil {
		return nil, err
	}
	if b.Rules, err = s.Rules(); err != nil {
		return nil, err
	}
	if b.Activity, err = s.Activity(50); err != nil {
		return nil, err
	}
	b.Agent = agentState(b.Sessions)
	b.Remote = s.Remote()
	return b, nil
}

// DeckPageHidden 判断一页是否被标记为隐藏。只看 section 起始标签，
// 正文里出现同样的字不算。放映页、手机遥控、导出共用这一套口径。
func DeckPageHidden(html string) bool {
	end := strings.Index(html, ">")
	return end >= 0 && strings.Contains(html[:end], "data-hidden")
}

// visibleDeckPages 按放映顺序取未隐藏的页。
func (s *Store) visibleDeckPages(deckID string) []string {
	if deckID == "" {
		return nil
	}
	rows, err := s.DB.Query(`SELECT html FROM deck_pages WHERE deck_id=? ORDER BY ord`, deckID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var html string
		if err := rows.Scan(&html); err != nil {
			return nil
		}
		if !DeckPageHidden(html) {
			out = append(out, html)
		}
	}
	return out
}

// Remote 读取遥控状态。deck 失效时清空，不回落到最近更新的那份——
// 否则列表页会把「最近改过的 deck」误当成正在放映。
func (s *Store) Remote() model.Remote {
	var r model.Remote
	r.DeckID = s.Setting("remote_deck", "")
	r.From = s.Setting("remote_from", "")
	if r.DeckID != "" {
		var note string
		if err := s.DB.QueryRow(`SELECT name,COALESCE(note,'') FROM decks WHERE id=?`, r.DeckID).
			Scan(&r.Deck, &note); err != nil {
			r.DeckID, r.Deck = "", ""
		} else {
			r.Note = note
		}
	}
	// 隐藏页不进放映，手机端的页数也只算可见页
	vis := s.visibleDeckPages(r.DeckID)
	r.Pages = len(vis)
	if r.Pages < 1 {
		r.Pages = 1
	}
	fmt.Sscanf(s.Setting("remote_page", "1"), "%d", &r.Page)
	if r.Page < 1 {
		r.Page = 1
	}
	if r.Page > r.Pages {
		r.Page = r.Pages
	}
	// 放映心跳：70 秒内没有 ping 就认为放映页已经关了（直接关标签页也能落下来）
	if s.Setting("remote_live", "0") == "1" {
		var at int64
		if _, err := fmt.Sscanf(s.Setting("remote_at", "0"), "%d", &at); err == nil {
			r.Presenting = time.Now().Unix()-at < 70
		}
	}
	// 当前页的标题与导语按可见页取；有隐藏页时也不能错位
	if r.Page <= len(vis) {
		html := vis[r.Page-1]
		r.Eyebrow = tagText(html, "eyebrow")
		r.Title = h1Text(html)
		r.Lead = tagText(html, "lead")
	}
	return r
}

var (
	reClass = regexp.MustCompile(`(?is)<([a-z0-9]+)[^>]*class="([^"]*)"[^>]*>(.*?)</[a-z0-9]+>`)
	reH1    = regexp.MustCompile(`(?is)<h1[^>]*>(.*?)</h1>`)
)

// tagText 从页面 HTML 里抠出带指定 class 的元素的纯文本。
func tagText(html, class string) string {
	for _, m := range reClass.FindAllStringSubmatch(html, -1) {
		if strings.Contains(m[2], class) {
			return strings.TrimSpace(stripTags(m[3]))
		}
	}
	return ""
}

func h1Text(html string) string {
	if m := reH1.FindStringSubmatch(html); len(m) > 1 {
		return strings.TrimSpace(stripTags(m[1]))
	}
	return ""
}

func stripTags(s string) string {
	var b strings.Builder
	depth := 0
	for _, c := range s {
		switch c {
		case '<':
			depth++
		case '>':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				b.WriteRune(c)
			}
		}
	}
	return b.String()
}

// SetRemote 处理上一页/下一页/跳页，越界就夹住，返回最新状态。
// close 只关掉「正在放映」标记，保留 deck 方便手机端下次继续控制；
// ping 是放映页的心跳，只续时间。
func (s *Store) SetRemote(action string, page int, deckID, from string) (model.Remote, error) {
	r := s.Remote()
	live := "1"
	switch action {
	case "close":
		live = "0"
		r.Page = 1
	case "ping":
		// 只续心跳，不动页码
	case "next":
		r.Page++
	case "prev":
		r.Page--
	case "goto":
		r.Page = page
	case "open":
		// 放映页打开某份 deck：换 deck 并回到第一页
		if deckID != "" {
			r.DeckID = deckID
		}
		if page > 0 {
			r.Page = page
		} else {
			r.Page = 1
		}
	}
	if err := s.SetSetting("remote_deck", r.DeckID); err != nil {
		return r, err
	}
	// 换 deck 之后页数变了，重新取一次上限；隐藏页不计入
	pages := len(s.visibleDeckPages(r.DeckID))
	if pages < 1 {
		pages = 1
	}
	if r.Page < 1 {
		r.Page = 1
	}
	if r.Page > pages {
		r.Page = pages
	}
	if err := s.SetSetting("remote_page", fmt.Sprintf("%d", r.Page)); err != nil {
		return r, err
	}
	// 心跳不改来源：不然放映页自己的 from 会被清掉，SSE 里认不出自己
	if action != "ping" {
		if err := s.SetSetting("remote_from", from); err != nil {
			return r, err
		}
	}
	if err := s.SetSetting("remote_live", live); err != nil {
		return r, err
	}
	if live == "1" {
		if err := s.SetSetting("remote_at", fmt.Sprintf("%d", time.Now().Unix())); err != nil {
			return r, err
		}
	}
	return s.Remote(), nil
}

func agentState(list []model.Session) string {
	rank := map[string]int{"work": 4, "wait": 3, "err": 2, "done": 1, "idle": 0}
	best := "idle"
	for _, s := range list {
		if rank[s.State] > rank[best] {
			best = s.State
		}
	}
	return best
}

func (s *Store) Projects() ([]model.Project, error) {
	rows, err := s.DB.Query(`SELECT id,name,stage,role,progress FROM projects ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Project{}
	for rows.Next() {
		var p model.Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Stage, &p.Role, &p.Progress); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) Tasks() ([]model.Task, error) { return s.tasks(false) }

// TasksAll 连归档任务一起读，MCP 的 include_archived 用。
func (s *Store) TasksAll() ([]model.Task, error) { return s.tasks(true) }

func (s *Store) tasks(includeArchived bool) ([]model.Task, error) {
	// 组会开完就自动收尾：跟着组会走的任务，挂的时段已经过去就标记完成。
	if err := s.closePastMeetingTasks(); err != nil {
		return nil, err
	}
	where := "WHERE COALESCE(archived,0)=0"
	if includeArchived {
		where = ""
	}
	rows, err := s.DB.Query(`SELECT id,project_id,title,status,due,tag,
		COALESCE(priority,1),COALESCE(detail,''),COALESCE(archived,0),
		COALESCE(period_id,''),COALESCE(auto,0)
		FROM tasks ` + where + ` ORDER BY status, due`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	today := Today()
	out := []model.Task{}
	for rows.Next() {
		var t model.Task
		var archived, auto int
		if err := rows.Scan(&t.ID, &t.PID, &t.Title, &t.Status, &t.Due, &t.Tag,
			&t.Priority, &t.Detail, &archived, &t.PeriodID, &auto); err != nil {
			return nil, err
		}
		t.Archived = archived == 1
		t.Auto = auto == 1
		t.Late = t.Status != "done" && t.Due != "" && t.Due < today
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) Meetings() ([]model.Meeting, error) {
	hour := s.MeetingConfig().Hour
	now := Now()
	// 日期升序：前端「下一次」取第一个 upcoming 就是最近的，不是最远的。
	rows, err := s.DB.Query(`SELECT id,COALESCE(project_id,''),label,at,state FROM periods ORDER BY at ASC`)
	if err != nil {
		return nil, err
	}
	out := []model.Meeting{}
	for rows.Next() {
		var m model.Meeting
		if err := rows.Scan(&m.ID, &m.PID, &m.Label, &m.Date, &m.State); err != nil {
			rows.Close()
			return nil, err
		}
		// 显式状态优先：paused / skipped 是用户主动设的，别被日期覆盖。
		// 否则按时间判定：开完的归档，还没开的待进行（当天过点也算开完）。
		if m.State != "paused" && m.State != "skipped" {
			if meetingEndedAt(m.Date, hour, now) {
				m.State = "archived"
			} else {
				m.State = "upcoming"
			}
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	// 先关掉游标再查子项：连接池只有一个连接，嵌套查询会死锁
	rows.Close()

	for i := range out {
		out[i].Items = s.periodItems(out[i].ID)
	}
	return out, nil
}

func (s *Store) periodItems(periodID string) []string {
	var decks, logs, files, tasks int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM decks WHERE period_id=?`, periodID).Scan(&decks)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM notes WHERE period_id=?`, periodID).Scan(&logs)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM files WHERE period_id=?`, periodID).Scan(&files)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM tasks WHERE period_id=? AND COALESCE(archived,0)=0`, periodID).Scan(&tasks)

	items := []string{}
	if decks > 0 {
		items = append(items, fmt.Sprintf("deck %d 份", decks))
	}
	if logs > 0 {
		items = append(items, fmt.Sprintf("日志 %d 篇", logs))
	}
	if tasks > 0 {
		items = append(items, fmt.Sprintf("任务 %d 项", tasks))
	}
	if files > 0 {
		items = append(items, fmt.Sprintf("附件 %d 个", files))
	}
	return items
}

func (s *Store) Decks() ([]model.Deck, error) {
	rows, err := s.DB.Query(`SELECT id,name,pages,rev,COALESCE(note,''),
		COALESCE(deck_date,''), updated_at, COALESCE(period_id,'') FROM decks ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Deck{}
	for rows.Next() {
		var d model.Deck
		var deckDate, upd string
		if err := rows.Scan(&d.ID, &d.Name, &d.Pages, &d.Rev, &d.Note, &deckDate, &upd, &d.PeriodID); err != nil {
			return nil, err
		}
		// 汇报日期优先，没填就用最后更新时间
		d.Date = deckDate
		if d.Date == "" {
			if t, err := time.Parse(time.RFC3339, upd); err == nil {
				d.Date = t.In(CST).Format("2006-01-02")
			}
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) Sessions() ([]model.Session, error) {
	rows, err := s.DB.Query(`SELECT id,tool,name,cmd,state,tokens,duration,started_at,COALESCE(ended_at,'')
		FROM agent_sessions
		ORDER BY CASE state WHEN 'work' THEN 0 WHEN 'wait' THEN 1 WHEN 'err' THEN 2 ELSE 3 END, started_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Session{}
	for rows.Next() {
		var x model.Session
		var tool, started, ended string
		if err := rows.Scan(&x.ID, &tool, &x.Name, &x.Cmd, &x.State, &x.Tokens, &x.Dur, &started, &ended); err != nil {
			return nil, err
		}
		// 最后一次上报时间；老数据没有 ended_at 就退回开始时间
		ref := ended
		if ref == "" {
			ref = started
		}
		x.Last = relTimeSec(ref)
		// 心跳断了就不该再显示成"在跑"：默认窗口里也不会有它，
		// 列表里留个永久的 RUNNING 只会让人以为它还活着。
		if x.State == "work" || x.State == "wait" {
			if at, perr := time.Parse(time.RFC3339, ref); perr == nil && Now().Sub(at.In(CST)) > liveTTL {
				x.State = "done"
			}
		}
		out = append(out, x)
	}
	// 有的行是在读的时候才降级成 done 的，重新排一次，别让它顶在最前面
	rank := map[string]int{"work": 0, "wait": 1, "err": 2, "done": 3}
	sort.SliceStable(out, func(i, j int) bool {
		return rank[out[i].State] < rank[out[j].State]
	})
	return out, rows.Err()
}

func (s *Store) Events(limit int) ([]model.Event, error) {
	// Agent 调度心跳不是事件，人工日志已迁到 notes；两者都不进「科研动态」。
	rows, err := s.DB.Query(`SELECT id,text,cls,created_at FROM events
		WHERE kind NOT IN ('agent','log') ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Event{}
	for rows.Next() {
		var e model.Event
		var at string
		if err := rows.Scan(&e.ID, &e.Text, &e.Cls, &at); err != nil {
			return nil, err
		}
		e.T = relTimeSec(at)
		out = append(out, e)
	}
	return out, rows.Err()
}

// EventByID 读一条活动日志，read_item 用。
func (s *Store) EventByID(id int64) (*model.Event, error) {
	var e model.Event
	var at string
	if err := s.DB.QueryRow(`SELECT id,text,cls,created_at FROM events WHERE id=?`, id).
		Scan(&e.ID, &e.Text, &e.Cls, &at); err != nil {
		return nil, err
	}
	e.T = relTimeSec(at)
	return &e, nil
}

func (s *Store) Files() ([]model.File, error) {
	rows, err := s.DB.Query(`SELECT id,name,kind,size,mount,source,created_at,COALESCE(period_id,'') FROM files ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.File{}
	for rows.Next() {
		var f model.File
		var at string
		if err := rows.Scan(&f.ID, &f.Name, &f.Kind, &f.Size, &f.Mount, &f.From, &at, &f.PeriodID); err != nil {
			return nil, err
		}
		f.Date = relTime(at)
		f.URL = "/api/files/" + f.ID
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) Outputs() ([]model.Output, error) {
	rows, err := s.DB.Query(`SELECT id,kind,title,venue,state,pct FROM outputs`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Output{}
	for rows.Next() {
		var o model.Output
		if err := rows.Scan(&o.ID, &o.Type, &o.Title, &o.Venue, &o.State, &o.Pct); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) Rules() ([]model.Rule, error) {
	rows, err := s.DB.Query(`SELECT id,name,trigger,at,channels,enabled FROM notify_rules`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Rule{}
	for rows.Next() {
		var r model.Rule
		var ch string
		var on int
		if err := rows.Scan(&r.ID, &r.Name, &r.Trigger, &r.At, &ch, &on); err != nil {
			return nil, err
		}
		r.Ch = splitCSV(ch)
		r.On = on == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) Activity(limit int) ([]model.Activity, error) {
	rows, err := s.DB.Query(`SELECT kind,obj,detail,source,created_at FROM activity ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Activity{}
	for rows.Next() {
		var a model.Activity
		var at string
		if err := rows.Scan(&a.Type, &a.Obj, &a.Detail, &a.From, &at); err != nil {
			return nil, err
		}
		a.T = relTime(at)
		out = append(out, a)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- 写入

func (s *Store) ToggleTask(id string) (string, string, error) {
	var status, title string
	if err := s.DB.QueryRow(`SELECT status,title FROM tasks WHERE id=?`, id).Scan(&status, &title); err != nil {
		return "", "", err
	}
	next := "done"
	if status == "done" {
		next = "todo"
	}
	_, err := s.DB.Exec(`UPDATE tasks SET status=?, updated_at=? WHERE id=?`,
		next, Now().Format(time.RFC3339), id)
	return next, title, err
}

func (s *Store) SetTaskStatus(id, status string) error {
	_, err := s.DB.Exec(`UPDATE tasks SET status=?, updated_at=? WHERE id=?`,
		status, Now().Format(time.RFC3339), id)
	return err
}

// TaskTitle 用于活动日志：拿不到标题时退回 id。
func (s *Store) TaskTitle(id string) string {
	var title string
	if err := s.DB.QueryRow(`SELECT title FROM tasks WHERE id=?`, id).Scan(&title); err != nil {
		return id
	}
	return title
}

// DeckName 用于活动日志：拿不到名称时退回 id。
func (s *Store) DeckName(id string) string {
	var name string
	if err := s.DB.QueryRow(`SELECT name FROM decks WHERE id=?`, id).Scan(&name); err != nil {
		return id
	}
	return name
}

// CreateTask 新建任务。bind=true 时挂到本课题下一次组会：
// 截止日跟着组会走，状态直接算进行中；组会开完会自动收尾。
func (s *Store) CreateTask(pid, title, due, tag string, bind bool) (*model.Task, error) {
	id := NewID("t")
	now := Now().Format(time.RFC3339)
	if tag == "" {
		tag = "其他"
	}
	status := "todo"
	periodID := ""
	auto := 0
	if bind {
		if p, ok := s.NextPeriod(pid); ok {
			periodID, due, auto, status = p.ID, p.Date, 1, "doing"
		}
	}
	if due == "" {
		due = Today()
	}
	_, err := s.DB.Exec(`INSERT INTO tasks(id,project_id,title,status,due,tag,period_id,auto,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)`, id, pid, title, status, due, tag, periodID, auto, now, now)
	if err != nil {
		return nil, err
	}
	return &model.Task{
		ID: id, PID: pid, Title: title, Status: status, Due: due, Tag: tag,
		PeriodID: periodID, Auto: auto == 1,
	}, nil
}

func (s *Store) CreateProject(name, stage, role string) (*model.Project, error) {
	id := NewID("p")
	if stage == "" {
		stage = "调研"
	}
	if role == "" {
		role = "主研"
	}
	_, err := s.DB.Exec(`INSERT INTO projects(id,name,stage,role,progress,created_at)
		VALUES(?,?,?,?,0,?)`, id, name, stage, role, Now().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	return &model.Project{ID: id, Name: name, Stage: stage, Role: role}, nil
}

func (s *Store) CreateDeck(pid, name string) (*model.Deck, error) {
	id := NewID("d")
	now := Now().Format(time.RFC3339)
	_, err := s.DB.Exec(`INSERT INTO decks(id,project_id,name,pages,rev,note,created_at,updated_at)
		VALUES(?,?,?,0,1,'',?,?)`, id, pid, name, now, now)
	if err != nil {
		return nil, err
	}
	return &model.Deck{ID: id, Name: name, Pages: 0, Rev: 1}, nil
}

func (s *Store) AddDeckPage(deckID, html, notes string) error {
	var ord int
	if err := s.DB.QueryRow(`SELECT COALESCE(MAX(ord),0)+1 FROM deck_pages WHERE deck_id=?`, deckID).Scan(&ord); err != nil {
		return err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO deck_pages(deck_id,ord,html,notes) VALUES(?,?,?,?)`,
		deckID, ord, html, notes); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE decks SET pages=(SELECT COUNT(*) FROM deck_pages WHERE deck_id=?),
		rev=rev+1, updated_at=? WHERE id=?`, deckID, Now().Format(time.RFC3339), deckID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ToggleRule(id string) (bool, error) {
	var on int
	if err := s.DB.QueryRow(`SELECT enabled FROM notify_rules WHERE id=?`, id).Scan(&on); err != nil {
		return false, err
	}
	next := 0
	if on == 0 {
		next = 1
	}
	_, err := s.DB.Exec(`UPDATE notify_rules SET enabled=? WHERE id=?`, next, id)
	return next == 1, err
}

func (s *Store) AddEvent(kind, ref, text, actor, cls string) error {
	_, err := s.DB.Exec(`INSERT INTO events(kind,ref,text,actor,cls,created_at) VALUES(?,?,?,?,?,?)`,
		kind, ref, text, actor, cls, Now().Format(time.RFC3339))
	return err
}

func (s *Store) AddActivity(kind, obj, detail, source string) error {
	_, err := s.DB.Exec(`INSERT INTO activity(kind,obj,detail,source,created_at) VALUES(?,?,?,?,?)`,
		kind, obj, detail, source, Now().Format(time.RFC3339))
	return err
}

// 旧 hook 没有外部 ID，只在同工具的旧会话里按名称匹配。
func (s *Store) UpsertSession(tool, externalID, name, cmd, state, tokens, device string) (*model.Session, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	now := Now().Format(time.RFC3339)
	var id, previous string
	if externalID != "" {
		err = tx.QueryRow(`SELECT id,state FROM agent_sessions WHERE tool=? AND external_id=?`, tool, externalID).Scan(&id, &previous)
		if err == sql.ErrNoRows {
			// 同一段对话从旧 hook 换到带外部 ID 的 hook 时，先认领还热着的同名记录，
			// 否则它会以两条会话的形式各记一半。
			if legacyID, legacyState, ok := adoptLegacy(tx, tool, name, externalID); ok {
				id, previous, err = legacyID, legacyState, nil
			}
		}
	} else {
		err = tx.QueryRow(`SELECT id,state FROM agent_sessions WHERE tool=? AND external_id='' AND name=?`, tool, name).Scan(&id, &previous)
		if err == sql.ErrNoRows {
			// 同一段对话里有的 hook 事件不带外部 ID，别为它再开一条：
			// 同名会话只要还在心跳，就按同一段对话处理。
			if liveID, liveState, ok := liveByID(tx, tool, name); ok {
				id, previous, err = liveID, liveState, nil
			}
		}
	}
	if err == sql.ErrNoRows {
		id = NewID("s")
		_, err = tx.Exec(`INSERT INTO agent_sessions(id,tool,external_id,name,cmd,state,started_at,tokens,duration,device)
			VALUES(?,?,?,?,?,?,?,?,'',?)`, id, tool, externalID, name, cmd, state, now, tokens, device)
	} else if err == nil {
		// ended_at 一律写当前时间：
		// 终态时它是完成时间，活跃时它是心跳——浮窗靠它判断这条会话还活着没有。
		end := now
		// device 由老 hook 升级上来时可能是空的，别把已有的机器名冲掉
		_, err = tx.Exec(`UPDATE agent_sessions SET state=?, ended_at=?, tokens=?, name=?,
			device=CASE WHEN ?='' THEN device ELSE ? END WHERE id=?`,
			state, end, tokens, name, device, device, id)
	}
	if err != nil {
		return nil, err
	}
	if previous != state && (state == "wait" || state == "err" || state == "done") {
		if _, err := tx.Exec(`INSERT INTO agent_alerts(session_id,name,tool,state) VALUES(?,?,?,?)`, id, name, tool, state); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &model.Session{ID: id, Name: name, Cmd: cmd, State: state, Tokens: tokens}, nil
}

// 旧版 hook 只能按工具 + 名称记录，落在 external_id=” 的行上。
// 升级后第一次带外部 ID 上报时，如果这条记录还在心跳，就把外部 ID 补上。
func adoptLegacy(tx *sql.Tx, tool, name, externalID string) (string, string, bool) {
	var id, state, heard string
	err := tx.QueryRow(`SELECT id,state,COALESCE(NULLIF(ended_at,''),started_at)
		FROM agent_sessions WHERE tool=? AND external_id='' AND name=?
		ORDER BY COALESCE(NULLIF(ended_at,''),started_at) DESC LIMIT 1`, tool, name).Scan(&id, &state, &heard)
	if err != nil {
		return "", "", false
	}
	at, perr := time.Parse(time.RFC3339, heard)
	if perr != nil || Now().Sub(at.In(CST)) > adoptTTL {
		return "", "", false
	}
	if _, err := tx.Exec(`UPDATE agent_sessions SET external_id=? WHERE id=?`, externalID, id); err != nil {
		return "", "", false
	}
	return id, state, true
}

// liveByID 找同名、带外部 ID、而且还在心跳的会话；没有就是没有。
func liveByID(tx *sql.Tx, tool, name string) (string, string, bool) {
	var id, state, heard string
	err := tx.QueryRow(`SELECT id,state,COALESCE(NULLIF(ended_at,''),started_at)
		FROM agent_sessions WHERE tool=? AND name=? AND external_id<>''
		ORDER BY COALESCE(NULLIF(ended_at,''),started_at) DESC LIMIT 1`, tool, name).Scan(&id, &state, &heard)
	if err != nil {
		return "", "", false
	}
	at, perr := time.Parse(time.RFC3339, heard)
	if perr != nil || Now().Sub(at.In(CST)) > adoptTTL {
		return "", "", false
	}
	return id, state, true
}

func (s *Store) AddFile(f model.File, bytes int64, sha, path, periodID string) (string, error) {
	id := NewID("f")
	_, err := s.DB.Exec(`INSERT INTO files(id,name,kind,size,bytes,sha,mount,source,period_id,path,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		id, f.Name, f.Kind, humanSize(bytes), bytes, sha, f.Mount, f.From, periodID, path,
		Now().Format(time.RFC3339))
	return id, err
}

func (s *Store) FilePath(id string) (name, path string, err error) {
	err = s.DB.QueryRow(`SELECT name,path FROM files WHERE id=?`, id).Scan(&name, &path)
	return
}

func (s *Store) DeckPages(deckID string) ([]map[string]any, error) {
	rows, err := s.DB.Query(`SELECT ord,html,notes FROM deck_pages WHERE deck_id=? ORDER BY ord`, deckID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var ord int
		var html, notes string
		if err := rows.Scan(&ord, &html, &notes); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"ord": ord, "html": html, "notes": notes})
	}
	return out, rows.Err()
}

func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return []string{}
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

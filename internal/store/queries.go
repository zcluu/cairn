package store

import (
	"fmt"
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

func (s *Store) Projects() ([]model.Project, error) {
	rows, err := s.DB.Query(`SELECT id,name,stage,role,progress,
		COALESCE(meeting_days,''),COALESCE(meeting_hour,'') FROM projects ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Project{}
	for rows.Next() {
		var p model.Project
		var days, hour string
		if err := rows.Scan(&p.ID, &p.Name, &p.Stage, &p.Role, &p.Progress, &days, &hour); err != nil {
			return nil, err
		}
		p.MeetingDays = parseDays(days)
		p.MeetingHour = hour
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
	globalHour := s.MeetingConfig().Hour
	now := Now()
	// 日期升序：前端「下一次」取第一个 upcoming 就是最近的，不是最远的。
	rows, err := s.DB.Query(`SELECT id,COALESCE(project_id,''),label,at,COALESCE(hour,''),state
		FROM periods ORDER BY at ASC, hour ASC`)
	if err != nil {
		return nil, err
	}
	type part struct{ id, pid, label, at, hour, state string }
	parts := []part{}
	for rows.Next() {
		var p part
		if err := rows.Scan(&p.id, &p.pid, &p.label, &p.at, &p.hour, &p.state); err != nil {
			rows.Close()
			return nil, err
		}
		if p.hour == "" {
			p.hour = globalHour
		} else {
			p.hour = normalizeHour(p.hour)
		}
		parts = append(parts, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	// 先关掉游标再查子项：连接池只有一个连接，嵌套查询会死锁
	rows.Close()

	names := map[string]string{}
	if ps, err := s.Projects(); err == nil {
		for _, p := range ps {
			names[p.ID] = p.Name
		}
	}

	order := []string{}
	groups := map[string]*model.Meeting{}
	states := map[string][]string{}
	for _, p := range parts {
		sid := SessionID(p.at, p.hour)
		m := groups[sid]
		if m == nil {
			m = &model.Meeting{
				ID: sid, Date: p.at, Hour: p.hour, Label: p.label,
				PIDs: []string{}, Projects: []model.MeetingProject{}, Rows: []model.MeetingRow{},
			}
			groups[sid] = m
			order = append(order, sid)
		}
		m.Rows = append(m.Rows, model.MeetingRow{ID: p.id, PID: p.pid})
		if !hasString(m.PIDs, p.pid) {
			m.PIDs = append(m.PIDs, p.pid)
			name := names[p.pid]
			if name == "" {
				name = "未归属"
			}
			m.Projects = append(m.Projects, model.MeetingProject{ID: p.pid, Name: name})
		}
		// 显式状态优先：paused / skipped 是用户主动设的，别被日期覆盖。
		// 否则按时间判定：开完的归档，还没开的待进行（当天过点也算开完）。
		st := p.state
		if st != "paused" && st != "skipped" {
			if meetingEndedAt(p.at, p.hour, now) {
				st = "archived"
			} else {
				st = "upcoming"
			}
		}
		states[sid] = append(states[sid], st)
	}

	out := []model.Meeting{}
	for _, sid := range order {
		m := groups[sid]
		if len(m.PIDs) > 0 {
			m.PID = m.PIDs[0]
		}
		m.State = aggregateMeetingState(states[sid])
		ids := make([]string, 0, len(m.Rows))
		for _, r := range m.Rows {
			ids = append(ids, r.ID)
		}
		m.Items = s.periodItems(ids)
		out = append(out, *m)
	}
	return out, nil
}

func hasString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func aggregateMeetingState(list []string) string {
	if len(list) == 0 {
		return "upcoming"
	}
	allSkipped, allArchived := true, true
	for _, st := range list {
		if st == "paused" {
			return "paused"
		}
		if st != "skipped" {
			allSkipped = false
		}
		if st != "archived" {
			allArchived = false
		}
	}
	if allSkipped {
		return "skipped"
	}
	if allArchived {
		return "archived"
	}
	return "upcoming"
}

func (s *Store) periodItems(ids []string) []string {
	items := []string{}
	if len(ids) == 0 {
		return items
	}
	q := `SELECT COUNT(*) FROM %s WHERE period_id IN (?` + strings.Repeat(",?", len(ids)-1) + `)%s`
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	var decks, logs, files, tasks int
	_ = s.DB.QueryRow(fmt.Sprintf(q, "decks", ""), args...).Scan(&decks)
	_ = s.DB.QueryRow(fmt.Sprintf(q, "notes", ""), args...).Scan(&logs)
	_ = s.DB.QueryRow(fmt.Sprintf(q, "files", ""), args...).Scan(&files)
	_ = s.DB.QueryRow(fmt.Sprintf(q, "tasks", " AND COALESCE(archived,0)=0"), args...).Scan(&tasks)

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
	rows, err := s.DB.Query(`SELECT id,name,kind,size,mount,source,created_at,
		COALESCE(period_id,''),COALESCE(project_id,'') FROM files ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.File{}
	for rows.Next() {
		var f model.File
		var at string
		if err := rows.Scan(&f.ID, &f.Name, &f.Kind, &f.Size, &f.Mount, &f.From, &at, &f.PeriodID, &f.PID); err != nil {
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
	title, err := scalar[string](s.DB, `SELECT title FROM tasks WHERE id=?`, id)
	if err != nil {
		return id
	}
	return title
}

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
			periodID, due, auto, status = p.RowID, p.Date, 1, "doing"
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

// UpdateProject 改课题信息；只改传进来的字段，nil 保持原值。
func (s *Store) UpdateProject(id string, name, stage, role *string, progress *int, days *string, hour *string) error {
	sets := []string{}
	args := []any{}
	add := func(col string, v any) {
		sets = append(sets, col+"=?")
		args = append(args, v)
	}
	if name != nil {
		add("name", strings.TrimSpace(*name))
	}
	if stage != nil {
		add("stage", *stage)
	}
	if role != nil {
		add("role", *role)
	}
	if progress != nil {
		add("progress", *progress)
	}
	if days != nil {
		add("meeting_days", *days)
	}
	if hour != nil {
		add("meeting_hour", normalizeHour(*hour))
		if *hour == "" {
			args[len(args)-1] = ""
		}
	}
	if len(sets) == 0 {
		return nil
	}
	args = append(args, id)
	_, err := s.DB.Exec(`UPDATE projects SET `+strings.Join(sets, ",")+` WHERE id=?`, args...)
	return err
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

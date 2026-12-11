package store

import (
	"fmt"
	"strings"
	"time"

	"researchd/internal/model"
)

// TaskPatch 只改传进来的字段，nil 表示保持原值。
type TaskPatch struct {
	Title    *string
	PID      *string
	Due      *string
	Tag      *string
	Priority *int
	Detail   *string
	Status   *string
}

func (s *Store) TaskByID(id string) (*model.Task, error) {
	var t model.Task
	var archived, auto int
	err := s.DB.QueryRow(`SELECT id,project_id,title,status,due,tag,
		COALESCE(priority,1),COALESCE(detail,''),COALESCE(archived,0),
		COALESCE(period_id,''),COALESCE(auto,0) FROM tasks WHERE id=?`, id).
		Scan(&t.ID, &t.PID, &t.Title, &t.Status, &t.Due, &t.Tag, &t.Priority, &t.Detail, &archived,
			&t.PeriodID, &auto)
	if err != nil {
		return nil, err
	}
	t.Archived = archived == 1
	t.Auto = auto == 1
	t.Late = t.Status != "done" && t.Due != "" && t.Due < Today()
	return &t, nil
}

// TaskNotes 读任务的进展时间线，最新的在前。
func (s *Store) TaskNotes(id string) ([]model.Note, error) {
	rows, err := s.DB.Query(`SELECT text, created_at FROM task_events
		WHERE task_id=? ORDER BY id DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []model.Note{}
	for rows.Next() {
		var text, at string
		if err := rows.Scan(&text, &at); err != nil {
			return nil, err
		}
		out = append(out, model.Note{T: shortStamp(at), Text: text})
	}
	return out, rows.Err()
}

func (s *Store) AddTaskNote(id, text string) error {
	_, err := s.DB.Exec(`INSERT INTO task_events(task_id,text,created_at) VALUES(?,?,?)`,
		id, text, Now().Format(time.RFC3339))
	return err
}

// CreateTaskEx 供 MCP 使用：due / tag 可以留空。
// 没给截止日就挂到本课题下一次组会，组会开完自动收尾。
func (s *Store) CreateTaskEx(pid, title, due, tag, detail string, priority int) (*model.Task, error) {
	now := Now().Format(time.RFC3339)
	id := NewID("t")
	status := "todo"
	periodID := ""
	auto := 0
	if due == "" {
		if p, ok := s.NextPeriod(pid); ok {
			periodID, due, auto, status = p.ID, p.Date, 1, "doing"
		}
	}
	_, err := s.DB.Exec(`INSERT INTO tasks(id,project_id,title,status,due,tag,priority,detail,period_id,auto,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, pid, title, status, due, tag, priority, detail, periodID, auto, now, now)
	if err != nil {
		return nil, err
	}
	return s.TaskByID(id)
}

func (s *Store) UpdateTaskFields(id string, p TaskPatch) error {
	sets := []string{"updated_at=?"}
	args := []any{Now().Format(time.RFC3339)}

	add := func(col string, v any) {
		sets = append(sets, col+"=?")
		args = append(args, v)
	}
	if p.Title != nil {
		add("title", strings.TrimSpace(*p.Title))
	}
	if p.PID != nil {
		add("project_id", *p.PID)
	}
	if p.Due != nil {
		add("due", *p.Due)
	}
	if p.Tag != nil {
		add("tag", *p.Tag)
	}
	if p.Priority != nil {
		add("priority", *p.Priority)
	}
	if p.Detail != nil {
		add("detail", *p.Detail)
	}
	if p.Status != nil {
		add("status", *p.Status)
	}
	args = append(args, id)
	_, err := s.DB.Exec(`UPDATE tasks SET `+strings.Join(sets, ",")+` WHERE id=?`, args...)
	return err
}

func (s *Store) ArchiveTask(id string, on bool) error {
	v := 0
	if on {
		v = 1
	}
	_, err := s.DB.Exec(`UPDATE tasks SET archived=?, updated_at=? WHERE id=?`,
		v, Now().Format(time.RFC3339), id)
	return err
}

func (s *Store) DeleteFile(id string) error {
	_, err := s.DB.Exec(`DELETE FROM files WHERE id=?`, id)
	return err
}

func (s *Store) DeleteDeck(id string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`DELETE FROM deck_pages WHERE deck_id=?`,
		`DELETE FROM deck_revs WHERE deck_id=?`,
		`DELETE FROM deck_shares WHERE deck_id=?`,
		`DELETE FROM decks WHERE id=?`,
	} {
		if _, err := tx.Exec(q, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UpdateDeckMeta 只改封面信息，不动页面和版本号。
func (s *Store) UpdateDeckMeta(id, name, note, date string) error {
	sets := []string{"updated_at=?"}
	args := []any{Now().Format(time.RFC3339)}
	if name != "" {
		sets = append(sets, "name=?")
		args = append(args, name)
	}
	if note != "" {
		sets = append(sets, "note=?")
		args = append(args, note)
	}
	if date != "" {
		sets = append(sets, "deck_date=?")
		args = append(args, date)
	}
	args = append(args, id)
	_, err := s.DB.Exec(`UPDATE decks SET `+strings.Join(sets, ",")+` WHERE id=?`, args...)
	return err
}

func (s *Store) SetPeriodState(id, state string) error {
	_, err := s.DB.Exec(`UPDATE periods SET state=? WHERE id=?`, state, id)
	return err
}

func (s *Store) SetPeriodAt(id, at string) error {
	_, err := s.DB.Exec(`UPDATE periods SET at=?, state='upcoming' WHERE id=?`, at, id)
	return err
}

// shortStamp 把 RFC3339 收成「01-02 15:04」，时间线里够用。
func shortStamp(rfc3339 string) string {
	if len(rfc3339) >= 16 {
		return rfc3339[5:10] + " " + rfc3339[11:16]
	}
	return rfc3339
}

// SetDeckPeriod 把一份 deck 挂到某次组会。
func (s *Store) SetDeckPeriod(id, periodID string) error {
	_, err := s.DB.Exec(`UPDATE decks SET period_id=? WHERE id=?`, periodID, id)
	return err
}

// SetFilePeriod 把文件挂到某次组会。
func (s *Store) SetFilePeriod(id, periodID string) error {
	_, err := s.DB.Exec(`UPDATE files SET period_id=? WHERE id=?`, periodID, id)
	return err
}

// FilesByPeriod 读一次组会挂着的材料。
func (s *Store) FilesByPeriod(periodID string) ([]model.File, error) {
	rows, err := s.DB.Query(`SELECT id,name,kind,size,mount,source,created_at FROM files
		WHERE period_id=? ORDER BY created_at DESC`, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.File{}
	for rows.Next() {
		var f model.File
		var at string
		if err := rows.Scan(&f.ID, &f.Name, &f.Kind, &f.Size, &f.Mount, &f.From, &at); err != nil {
			return nil, err
		}
		f.Date = shortStamp(at)
		f.URL = "/api/files/" + f.ID
		out = append(out, f)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- 任务 × 组会

// meetingEndedAt 判断某场组会是否已经开完：日期过了，或者就是今天但已过开会时间。
// 只按日期算的话，当天开完会新建的任务会被绑回已经结束的那一场。
func meetingEndedAt(at, hour string, now time.Time) bool {
	today := now.Format("2006-01-02")
	if at < today {
		return true
	}
	if at > today {
		return false
	}
	hh, mm := 14, 0
	fmt.Sscanf(hour, "%d:%d", &hh, &mm)
	return now.Hour() > hh || (now.Hour() == hh && now.Minute() >= mm)
}

// NextPeriod 取某课题下一次还没开的组会：优先本课题，其次所有课题共用的。
func (s *Store) NextPeriod(pid string) (model.Meeting, bool) {
	return s.queryPeriod(Today(), pid)
}

// NextPeriodAfter 取某天之后的下一次组会，顺延任务用。
func (s *Store) NextPeriodAfter(pid, date string) (model.Meeting, bool) {
	return s.queryPeriod(date, pid)
}

// queryPeriod 从 from 起往后找第一场还没结束的组会。
func (s *Store) queryPeriod(from, pid string) (model.Meeting, bool) {
	hour := s.MeetingConfig().Hour
	now := Now()
	rows, err := s.DB.Query(`SELECT id,COALESCE(project_id,''),label,at FROM periods
		WHERE at>=? AND state NOT IN ('paused','skipped') AND (project_id=? OR project_id='')
		ORDER BY at ASC`, from, pid)
	if err != nil {
		return model.Meeting{}, false
	}
	defer rows.Close()
	for rows.Next() {
		var m model.Meeting
		if err := rows.Scan(&m.ID, &m.PID, &m.Label, &m.Date); err != nil {
			return model.Meeting{}, false
		}
		if meetingEndedAt(m.Date, hour, now) {
			continue
		}
		return m, true
	}
	return model.Meeting{}, false
}

// RolloverTasks 组会被跳过/暂停后，把它挂着的任务顺延到同课题的下一次组会。
// 截止日跟着组会走的任务一起改；手动定过截止日的只换组会，不动日期。
func (s *Store) RolloverTasks(periodID string) error {
	var pid, date string
	if err := s.DB.QueryRow(`SELECT COALESCE(project_id,''),at FROM periods WHERE id=?`, periodID).
		Scan(&pid, &date); err != nil {
		return err
	}
	next, ok := s.NextPeriodAfter(pid, date)
	if !ok {
		return nil
	}
	_, err := s.DB.Exec(`UPDATE tasks
		SET period_id=?, due=CASE WHEN COALESCE(auto,0)=1 THEN ? ELSE due END, updated_at=?
		WHERE period_id=? AND status<>'done'`,
		next.ID, next.Date, Now().Format(time.RFC3339), periodID)
	return err
}

// closePastMeetingTasks 组会开完，跟着组会走的任务自动收尾。
// 只动 auto=1 的任务：手动定过截止日的任务仍归用户自己控制。
func (s *Store) closePastMeetingTasks() error {
	hour := s.MeetingConfig().Hour
	now := Now()
	rows, err := s.DB.Query(`SELECT id,at FROM periods WHERE state NOT IN ('paused','skipped')`)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var id, at string
		if err := rows.Scan(&id, &at); err != nil {
			rows.Close()
			return err
		}
		if meetingEndedAt(at, hour, now) {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if len(ids) == 0 {
		return nil
	}
	q := `UPDATE tasks SET status='done', updated_at=? WHERE COALESCE(auto,0)=1 AND status<>'done' AND period_id IN (?` +
		strings.Repeat(",?", len(ids)-1) + `)`
	args := []any{now.Format(time.RFC3339)}
	for _, id := range ids {
		args = append(args, id)
	}
	_, err = s.DB.Exec(q, args...)
	return err
}

// AttachToPeriod 把 deck / 任务 / 文件挂到某次组会。
func (s *Store) AttachToPeriod(kind, id, periodID string) error {
	switch kind {
	case "deck":
		_, err := s.DB.Exec(`UPDATE decks SET period_id=? WHERE id=?`, periodID, id)
		return err
	case "file":
		_, err := s.DB.Exec(`UPDATE files SET period_id=? WHERE id=?`, periodID, id)
		return err
	case "task":
		var date string
		if err := s.DB.QueryRow(`SELECT at FROM periods WHERE id=?`, periodID).Scan(&date); err != nil {
			return err
		}
		_, err := s.DB.Exec(`UPDATE tasks
			SET period_id=?, due=CASE WHEN COALESCE(auto,0)=1 THEN ? ELSE due END, updated_at=?
			WHERE id=?`, periodID, date, Now().Format(time.RFC3339), id)
		return err
	}
	return fmt.Errorf("不支持的类型：%s", kind)
}

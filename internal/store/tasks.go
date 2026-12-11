package store

import (
	"fmt"
	"strconv"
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
			periodID, due, auto, status = p.RowID, p.Date, 1, "doing"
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

// SetPeriodState 改组会状态。场次 id 会改同一天同一时刻的所有课题行。
func (s *Store) SetPeriodState(id, state string) error {
	if at, hour, ok := ParseSessionID(id); ok {
		_, err := s.DB.Exec(`UPDATE periods SET state=? WHERE at=? AND hour=?`, state, at, hour)
		return err
	}
	_, err := s.DB.Exec(`UPDATE periods SET state=? WHERE id=?`, state, id)
	return err
}

// SetPeriodAt 改组会日期，返回新的场次 id。场次 id 会改整场。
func (s *Store) SetPeriodAt(id, at string) (string, error) {
	if oldAt, hour, ok := ParseSessionID(id); ok {
		_, err := s.DB.Exec(`UPDATE periods SET at=?, state='upcoming' WHERE at=? AND hour=?`, at, oldAt, hour)
		return SessionID(at, hour), err
	}
	var hour string
	_ = s.DB.QueryRow(`SELECT COALESCE(hour,'') FROM periods WHERE id=?`, id).Scan(&hour)
	if hour == "" {
		hour = s.MeetingConfig().Hour
	}
	_, err := s.DB.Exec(`UPDATE periods SET at=?, state='upcoming' WHERE id=?`, at, id)
	return SessionID(at, hour), err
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

// SetDeckProject 把 deck 归到某课题。
func (s *Store) SetDeckProject(id, projectID string) error {
	_, err := s.DB.Exec(`UPDATE decks SET project_id=?, updated_at=? WHERE id=?`,
		projectID, Now().Format(time.RFC3339), id)
	return err
}

// SetFileProject 把文件归到某课题。
func (s *Store) SetFileProject(id, projectID string) error {
	_, err := s.DB.Exec(`UPDATE files SET project_id=? WHERE id=?`, projectID, id)
	return err
}

// SetFilePeriod 把文件挂到某次组会。
func (s *Store) SetFilePeriod(id, periodID string) error {
	_, err := s.DB.Exec(`UPDATE files SET period_id=? WHERE id=?`, periodID, id)
	return err
}

// FilesByPeriod 读一场组会挂着的材料（场次 id 会汇总所有课题行）。
func (s *Store) FilesByPeriod(periodID string) ([]model.File, error) {
	ids, err := s.periodRowIDs(periodID)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []model.File{}, nil
	}
	q := `SELECT id,name,kind,size,mount,source,created_at,COALESCE(period_id,''),COALESCE(project_id,'')
		FROM files WHERE period_id IN (?` + strings.Repeat(",?", len(ids)-1) + `) ORDER BY created_at DESC`
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.DB.Query(q, args...)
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

// NextPeriod 取某课题下一次还没开的组会。
func (s *Store) NextPeriod(pid string) (model.Meeting, bool) {
	return s.queryPeriod(Today(), pid)
}

// NextPeriodAfter 取某天之后的下一次组会，顺延任务用。
func (s *Store) NextPeriodAfter(pid, date string) (model.Meeting, bool) {
	return s.queryPeriod(date, pid)
}

// queryPeriod 从 from 起往后找第一场还没结束的组会。
// 返回场次级 Meeting，同时带 RowID：任务要绑到本课题的参与行上。
func (s *Store) queryPeriod(from, pid string) (model.Meeting, bool) {
	now := Now()
	fallbackHour := s.MeetingConfigFor(pid).Hour
	rows, err := s.DB.Query(`SELECT id,COALESCE(project_id,''),label,at,COALESCE(hour,'') FROM periods
		WHERE at>=? AND state NOT IN ('paused','skipped') AND COALESCE(project_id,'')=?
		ORDER BY at ASC, hour ASC`, from, pid)
	if err != nil {
		return model.Meeting{}, false
	}
	defer rows.Close()
	for rows.Next() {
		var rowID, rowPID, label, at, hour string
		if err := rows.Scan(&rowID, &rowPID, &label, &at, &hour); err != nil {
			return model.Meeting{}, false
		}
		if hour == "" {
			hour = fallbackHour
		}
		if meetingEndedAt(at, hour, now) {
			continue
		}
		return model.Meeting{
			ID: SessionID(at, hour), RowID: rowID, PID: rowPID,
			Date: at, Hour: hour, Label: label, State: "upcoming",
			PIDs: []string{rowPID}, Rows: []model.MeetingRow{{ID: rowID, PID: rowPID}},
		}, true
	}
	return model.Meeting{}, false
}

// RolloverTasks 组会被跳过/暂停后，把它挂着的任务顺延到同课题的下一次组会。
// 场次 id 会逐课题处理；截止日跟着组会走的任务一起改，手动定过的不动日期。
func (s *Store) RolloverTasks(periodID string) error {
	rows, err := s.SessionRows(periodID)
	if err != nil {
		return err
	}
	for _, r := range rows {
		var date string
		if err := s.DB.QueryRow(`SELECT at FROM periods WHERE id=?`, r.ID).Scan(&date); err != nil {
			continue
		}
		next, ok := s.NextPeriodAfter(r.PID, date)
		if !ok || next.RowID == "" {
			continue
		}
		if _, err := s.DB.Exec(`UPDATE tasks
			SET period_id=?, due=CASE WHEN COALESCE(auto,0)=1 THEN ? ELSE due END, updated_at=?
			WHERE period_id=? AND status<>'done'`,
			next.RowID, next.Date, Now().Format(time.RFC3339), r.ID); err != nil {
			return err
		}
	}
	return nil
}

// closePastMeetingTasks 组会开完，跟着组会走的任务自动收尾。
// 只动 auto=1 的任务：手动定过截止日的任务仍归用户自己控制。
func (s *Store) closePastMeetingTasks() error {
	now := Now()
	fallbackHour := s.MeetingConfig().Hour
	rows, err := s.DB.Query(`SELECT id,at,COALESCE(hour,'') FROM periods WHERE state NOT IN ('paused','skipped')`)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var id, at, hour string
		if err := rows.Scan(&id, &at, &hour); err != nil {
			rows.Close()
			return err
		}
		if hour == "" {
			hour = fallbackHour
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

// AttachToPeriod 把 deck / 任务 / 文件挂到某场组会。
// 材料本身有课题就挂到该课题的参与行；没有就补一行，确保联合组会不会丢材料。
func (s *Store) AttachToPeriod(kind, id, periodID string) error {
	at, hour, ok := ParseSessionID(periodID)
	if !ok {
		// 兼容旧的单行 id：转成场次再处理
		if err := s.DB.QueryRow(`SELECT at,COALESCE(hour,'') FROM periods WHERE id=?`, periodID).
			Scan(&at, &hour); err != nil {
			return err
		}
		if hour == "" {
			hour = s.MeetingConfig().Hour
			if _, err := s.DB.Exec(`UPDATE periods SET hour=? WHERE id=?`, hour, periodID); err != nil {
				return err
			}
		}
		periodID = SessionID(at, hour)
	}
	at, hour, _ = ParseSessionID(periodID)

	var pid string
	switch kind {
	case "deck":
		_ = s.DB.QueryRow(`SELECT COALESCE(project_id,'') FROM decks WHERE id=?`, id).Scan(&pid)
	case "file":
		_ = s.DB.QueryRow(`SELECT COALESCE(project_id,'') FROM files WHERE id=?`, id).Scan(&pid)
	case "task":
		_ = s.DB.QueryRow(`SELECT COALESCE(project_id,'') FROM tasks WHERE id=?`, id).Scan(&pid)
	case "note":
		if nid, err := strconv.ParseInt(id, 10, 64); err == nil {
			_ = s.DB.QueryRow(`SELECT COALESCE(project_id,'') FROM notes WHERE id=?`, nid).Scan(&pid)
		}
	default:
		return fmt.Errorf("不支持的类型：%s", kind)
	}
	if pid == "" {
		_ = s.DB.QueryRow(`SELECT id FROM projects ORDER BY created_at LIMIT 1`).Scan(&pid)
	}
	if pid != "" {
		if err := s.EnsureParticipation(periodID, pid); err != nil {
			return err
		}
	}

	var rowID string
	if err := s.DB.QueryRow(`SELECT id FROM periods WHERE at=? AND hour=? AND COALESCE(project_id,'')=?
		ORDER BY id LIMIT 1`, at, hour, pid).Scan(&rowID); err != nil {
		return err
	}

	switch kind {
	case "deck":
		_, err := s.DB.Exec(`UPDATE decks SET period_id=? WHERE id=?`, rowID, id)
		return err
	case "file":
		_, err := s.DB.Exec(`UPDATE files SET period_id=? WHERE id=?`, rowID, id)
		return err
	case "note":
		nid, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return err
		}
		_, err = s.DB.Exec(`UPDATE notes SET period_id=?, updated_at=? WHERE id=?`,
			rowID, Now().Format(time.RFC3339), nid)
		return err
	case "task":
		_, err := s.DB.Exec(`UPDATE tasks
			SET period_id=?, due=CASE WHEN COALESCE(auto,0)=1 THEN ? ELSE due END, updated_at=?
			WHERE id=?`, rowID, at, Now().Format(time.RFC3339), id)
		return err
	}
	return fmt.Errorf("不支持的类型：%s", kind)
}

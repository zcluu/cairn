package store

import (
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
	var archived int
	err := s.DB.QueryRow(`SELECT id,project_id,title,status,due,tag,
		COALESCE(priority,1),COALESCE(detail,''),COALESCE(archived,0) FROM tasks WHERE id=?`, id).
		Scan(&t.ID, &t.PID, &t.Title, &t.Status, &t.Due, &t.Tag, &t.Priority, &t.Detail, &archived)
	if err != nil {
		return nil, err
	}
	t.Archived = archived == 1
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

// CreateTaskEx 供 MCP 使用：due / tag 可以留空，不再自动填今天。
func (s *Store) CreateTaskEx(pid, title, due, tag, detail string, priority int) (*model.Task, error) {
	now := Now().Format(time.RFC3339)
	id := NewID("t")
	_, err := s.DB.Exec(`INSERT INTO tasks(id,project_id,title,status,due,tag,priority,detail,created_at,updated_at)
		VALUES(?,?,?,'todo',?,?,?,?,?,?)`,
		id, pid, title, due, tag, priority, detail, now, now)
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

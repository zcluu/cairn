package store

import (
	"time"

	"researchd/internal/model"
)

// ReminderTime 是提醒时刻的存储格式，北京时间。
const ReminderTime = "2006-01-02 15:04"

func (s *Store) CreateReminder(content, fireAt, repeat, taskID string) (*model.Reminder, error) {
	if repeat == "" {
		repeat = "once"
	}
	id := NewID("r")
	_, err := s.DB.Exec(`INSERT INTO reminders(id,content,fire_at,repeat,task_id,status,created_at)
		VALUES(?,?,?,?,?,'pending',?)`,
		id, content, fireAt, repeat, taskID, Now().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	return &model.Reminder{
		ID: id, Content: content, FireAt: fireAt,
		Repeat: repeat, TaskID: taskID, Status: "pending",
	}, nil
}

func (s *Store) Reminders(status string) ([]model.Reminder, error) {
	q := `SELECT id,content,fire_at,repeat,COALESCE(task_id,''),status FROM reminders`
	args := []any{}
	if status != "" {
		q += ` WHERE status=?`
		args = append(args, status)
	}
	q += ` ORDER BY fire_at`

	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []model.Reminder{}
	for rows.Next() {
		var r model.Reminder
		if err := rows.Scan(&r.ID, &r.Content, &r.FireAt, &r.Repeat, &r.TaskID, &r.Status); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CancelReminder(id string) error {
	_, err := s.DB.Exec(`UPDATE reminders SET status='cancelled' WHERE id=?`, id)
	return err
}

// DueReminders 取所有已到点且还没发过的提醒。
func (s *Store) DueReminders(now string) ([]model.Reminder, error) {
	rows, err := s.DB.Query(`SELECT id,content,fire_at,repeat,COALESCE(task_id,''),status
		FROM reminders WHERE status='pending' AND fire_at<=? ORDER BY fire_at`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []model.Reminder{}
	for rows.Next() {
		var r model.Reminder
		if err := rows.Scan(&r.ID, &r.Content, &r.FireAt, &r.Repeat, &r.TaskID, &r.Status); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AdvanceReminder 把提醒推到下一次；next 为空表示结束。
func (s *Store) AdvanceReminder(id, status, next string) error {
	if next == "" {
		_, err := s.DB.Exec(`UPDATE reminders SET status=? WHERE id=?`, status, id)
		return err
	}
	_, err := s.DB.Exec(`UPDATE reminders SET fire_at=?, status='pending' WHERE id=?`, next, id)
	return err
}

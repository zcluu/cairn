package store

import (
	"strings"
	"time"

	"researchd/internal/model"
)

// Notes 读取人工日志。periodID 为空返回全部，按更新时间倒序。
func (s *Store) Notes(periodID string, limit int) ([]model.Journal, error) {
	q := `SELECT id,period_id,title,content,created_at FROM notes`
	args := []any{}
	if periodID != "" {
		q += ` WHERE period_id=?`
		args = append(args, periodID)
	}
	q += ` ORDER BY created_at DESC`
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Journal{}
	for rows.Next() {
		var n model.Journal
		var at string
		if err := rows.Scan(&n.ID, &n.PeriodID, &n.Title, &n.Content, &at); err != nil {
			return nil, err
		}
		n.T = relTime(at)
		out = append(out, n)
	}
	return out, rows.Err()
}

// NoteByID 按数字 id 读一条日志。
func (s *Store) NoteByID(id int64) (*model.Journal, error) {
	var n model.Journal
	var at string
	err := s.DB.QueryRow(`SELECT id,period_id,title,content,created_at FROM notes WHERE id=?`, id).
		Scan(&n.ID, &n.PeriodID, &n.Title, &n.Content, &at)
	if err != nil {
		return nil, err
	}
	n.T = relTime(at)
	return &n, nil
}

// AddNote 新建一条日志，返回新 id。
func (s *Store) AddNote(periodID, title, content string) (int64, error) {
	now := Now().Format(time.RFC3339)
	res, err := s.DB.Exec(`INSERT INTO notes(period_id,title,content,created_at,updated_at) VALUES(?,?,?,?,?)`,
		periodID, strings.TrimSpace(title), content, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateNote 改日志正文/标题/所属组会。
func (s *Store) UpdateNote(id int64, periodID, title, content string) error {
	_, err := s.DB.Exec(`UPDATE notes SET period_id=?,title=?,content=?,updated_at=? WHERE id=?`,
		periodID, strings.TrimSpace(title), content, Now().Format(time.RFC3339), id)
	return err
}

// DeleteNote 删除一条日志。
func (s *Store) DeleteNote(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM notes WHERE id=?`, id)
	return err
}

// SetNotePeriod 只改日志归属的组会时段。
func (s *Store) SetNotePeriod(id int64, periodID string) error {
	_, err := s.DB.Exec(`UPDATE notes SET period_id=?,updated_at=? WHERE id=?`,
		periodID, Now().Format(time.RFC3339), id)
	return err
}

package store

import (
	"strings"
	"time"

	"researchd/internal/model"
)

// Notes 读取人工日志。periodID 为空返回全部，否则按组会（场次 id 也行）过滤。
func (s *Store) Notes(periodID string, limit int) ([]model.Journal, error) {
	q := `SELECT id,COALESCE(period_id,''),COALESCE(project_id,''),title,content,created_at FROM notes`
	args := []any{}
	if periodID != "" {
		ids, err := s.periodRowIDs(periodID)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			return []model.Journal{}, nil
		}
		q += ` WHERE period_id IN (?` + strings.Repeat(",?", len(ids)-1) + `)`
		for _, id := range ids {
			args = append(args, id)
		}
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
		if err := rows.Scan(&n.ID, &n.PeriodID, &n.PID, &n.Title, &n.Content, &at); err != nil {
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
	err := s.DB.QueryRow(`SELECT id,COALESCE(period_id,''),COALESCE(project_id,''),title,content,created_at
		FROM notes WHERE id=?`, id).
		Scan(&n.ID, &n.PeriodID, &n.PID, &n.Title, &n.Content, &at)
	if err != nil {
		return nil, err
	}
	n.T = relTime(at)
	return &n, nil
}

// resolvePeriodRow 把场次 id 落到具体参与行上：接口对外只认 s_2026-12-14_1400 这种场次，
// 材料表里仍然存行 id。课题不在这一场时顺手补一行参与记录。
func (s *Store) resolvePeriodRow(periodID, pid string) (string, error) {
	if periodID == "" {
		return "", nil
	}
	at, hour, ok := ParseSessionID(periodID)
	if !ok {
		return periodID, nil
	}
	if pid == "" {
		var rowID string
		if err := s.DB.QueryRow(`SELECT id FROM periods WHERE at=? AND hour=? ORDER BY project_id LIMIT 1`,
			at, hour).Scan(&rowID); err != nil {
			return "", nil
		}
		return rowID, nil
	}
	if err := s.EnsureParticipation(periodID, pid); err != nil {
		return "", err
	}
	var rowID string
	if err := s.DB.QueryRow(`SELECT id FROM periods WHERE at=? AND hour=? AND project_id=?`,
		at, hour, pid).Scan(&rowID); err != nil {
		return "", err
	}
	return rowID, nil
}

// AddNote 新建一条日志，返回新 id。projectID 为空时归第一个课题。
func (s *Store) AddNote(periodID, projectID, title, content string) (int64, error) {
	if projectID == "" {
		projectID, _ = scalar[string](s.DB, `SELECT id FROM projects ORDER BY created_at LIMIT 1`)
	}
	rowID, err := s.resolvePeriodRow(periodID, projectID)
	if err != nil {
		return 0, err
	}
	now := Now().Format(time.RFC3339)
	res, err := s.DB.Exec(`INSERT INTO notes(period_id,project_id,title,content,created_at,updated_at)
		VALUES(?,?,?,?,?,?)`, rowID, projectID, strings.TrimSpace(title), content, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateNote 改日志正文/标题/所属组会/课题。
func (s *Store) UpdateNote(id int64, periodID, projectID, title, content string) error {
	if projectID == "" {
		projectID, _ = scalar[string](s.DB, `SELECT COALESCE(project_id,'') FROM notes WHERE id=?`, id)
	}
	rowID, err := s.resolvePeriodRow(periodID, projectID)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`UPDATE notes SET period_id=?,project_id=?,title=?,content=?,updated_at=? WHERE id=?`,
		rowID, projectID, strings.TrimSpace(title), content, Now().Format(time.RFC3339), id)
	return err
}

// SetNoteProject 只改日志归属的课题。
func (s *Store) SetNoteProject(id int64, projectID string) error {
	_, err := s.DB.Exec(`UPDATE notes SET project_id=?,updated_at=? WHERE id=?`,
		projectID, Now().Format(time.RFC3339), id)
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

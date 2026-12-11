package store

import (
	"fmt"
	"strconv"
	"time"
)

// DeleteTask 真删任务，连同进展记录和解绑提醒。
func (s *Store) DeleteTask(id string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM task_events WHERE task_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE reminders SET task_id='' WHERE task_id=?`, id); err != nil {
		return err
	}
	res, err := tx.Exec(`DELETE FROM tasks WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("任务不存在")
	}
	return tx.Commit()
}

// CountProjectMaterials 统计一个课题下还挂着的资料。删课题前用来做保护。
func (s *Store) CountProjectMaterials(id string) (int, error) {
	n := 0
	for _, table := range []string{"tasks", "notes", "decks", "files", "outputs"} {
		var c int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE project_id=?`, id).Scan(&c); err != nil {
			return 0, err
		}
		n += c
	}
	return n, nil
}

// DeleteProject 只在课题没有资料时删除，避免误删一堆东西。
func (s *Store) DeleteProject(id string) error {
	n, err := s.CountProjectMaterials(id)
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("这个课题下还有 %d 项资料，先移走再删除", n)
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM periods WHERE project_id=?`, id); err != nil {
		return err
	}
	res, err := tx.Exec(`DELETE FROM projects WHERE id=?`, id)
	if err != nil {
		return err
	}
	if cnt, _ := res.RowsAffected(); cnt == 0 {
		return fmt.Errorf("课题不存在")
	}
	return tx.Commit()
}

// DeleteMeeting 删除整场组会；只要还有材料挂着就拒绝。
func (s *Store) DeleteMeeting(id string) error {
	rows, err := s.SessionRows(id)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return fmt.Errorf("组会不存在")
	}
	for _, r := range rows {
		for _, table := range []string{"decks", "notes", "files", "tasks"} {
			var c int
			if err := s.DB.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE period_id=?`, r.ID).Scan(&c); err != nil {
				return err
			}
			if c > 0 {
				return fmt.Errorf("这场组会还有 %d 项资料，先移走再删除", c)
			}
		}
	}
	if at, hour, ok := ParseSessionID(id); ok {
		_, err = s.DB.Exec(`DELETE FROM periods WHERE at=? AND hour=?`, at, hour)
		return err
	}
	_, err = s.DB.Exec(`DELETE FROM periods WHERE id=?`, id)
	return err
}

// DetachFromPeriod 把一份材料从组会上摘下来，但保留它的课题归属。
func (s *Store) DetachFromPeriod(kind, id string) error {
	switch kind {
	case "deck":
		_, err := s.DB.Exec(`UPDATE decks SET period_id='' WHERE id=?`, id)
		return err
	case "file":
		_, err := s.DB.Exec(`UPDATE files SET period_id='' WHERE id=?`, id)
		return err
	case "task":
		_, err := s.DB.Exec(`UPDATE tasks SET period_id='', updated_at=? WHERE id=?`,
			Now().Format(time.RFC3339), id)
		return err
	case "note":
		nid, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return err
		}
		_, err = s.DB.Exec(`UPDATE notes SET period_id='', updated_at=? WHERE id=?`,
			Now().Format(time.RFC3339), nid)
		return err
	}
	return fmt.Errorf("不支持的类型：%s", kind)
}

// FileRef 用于按文件名/挂载点找旧文件，删除时顺带清理磁盘。
type FileRef struct {
	ID   string
	Path string
}

func (s *Store) FindFiles(name, mount string) ([]FileRef, error) {
	rows, err := s.DB.Query(`SELECT id, COALESCE(path,'') FROM files WHERE name=? AND mount=?`, name, mount)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FileRef{}
	for rows.Next() {
		var f FileRef
		if err := rows.Scan(&f.ID, &f.Path); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// PathInUse 判断磁盘上的这个文件是否还被别的文件记录引用（内容是按 sha 命名的，可能共用）。
func (s *Store) PathInUse(path string) (bool, error) {
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM files WHERE path=?`, path).Scan(&n)
	return n > 0, err
}

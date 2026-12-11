package store

import (
	"researchd/internal/model"
	"time"
)

func (s *Store) AddFile(f model.File, bytes int64, sha, path, periodID, projectID string) (string, error) {
	id := NewID("f")
	if projectID == "" {
		projectID, _ = scalar[string](s.DB, `SELECT id FROM projects ORDER BY created_at LIMIT 1`)
	}
	_, err := s.DB.Exec(`INSERT INTO files(id,name,kind,size,bytes,sha,mount,source,period_id,project_id,path,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, f.Name, f.Kind, humanSize(bytes), bytes, sha, f.Mount, f.From, periodID, projectID, path,
		Now().Format(time.RFC3339))
	return id, err
}

func (s *Store) FilePath(id string) (name, path string, err error) {
	err = s.DB.QueryRow(`SELECT name,path FROM files WHERE id=?`, id).Scan(&name, &path)
	return
}

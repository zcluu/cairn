package store

import (
	"researchd/internal/model"
	"strings"
	"time"
)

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

func (s *Store) Decks() ([]model.Deck, error) {
	rows, err := s.DB.Query(`SELECT id,COALESCE(project_id,''),name,pages,rev,COALESCE(note,''),
		COALESCE(deck_date,''), updated_at, COALESCE(period_id,'') FROM decks ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Deck{}
	for rows.Next() {
		var d model.Deck
		var deckDate, upd string
		if err := rows.Scan(&d.ID, &d.PID, &d.Name, &d.Pages, &d.Rev, &d.Note, &deckDate, &upd, &d.PeriodID); err != nil {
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

// DeckName 用于活动日志：拿不到名称时退回 id。
func (s *Store) DeckName(id string) string {
	name, err := scalar[string](s.DB, `SELECT name FROM decks WHERE id=?`, id)
	if err != nil {
		return id
	}
	return name
}

// CreateTask 新建任务。bind=true 时挂到本课题下一次组会：
// 截止日跟着组会走，状态直接算进行中；组会开完会自动收尾。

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

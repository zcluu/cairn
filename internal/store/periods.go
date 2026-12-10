package store

import (
	"fmt"
	"strings"
	"time"

	"researchd/internal/model"
)

// MeetingConfig 读组会安排。days 是周几（0=周日..6=周六），hour 是 24 小时制的 "15:04"。
// 存在 settings 里，默认周一(1)、周四(4) 14:00；paused=1 表示整体暂停自动排期。
func (s *Store) MeetingConfig() model.MeetingConfig {
	dayStr := s.Setting("meeting_days", "1,4")
	hour := s.Setting("meeting_hour", "14:00")
	days := []int{}
	for _, p := range strings.Split(dayStr, ",") {
		var d int
		if _, err := fmt.Sscanf(strings.TrimSpace(p), "%d", &d); err == nil && d >= 0 && d <= 6 {
			days = append(days, d)
		}
	}
	if len(days) == 0 {
		days = []int{1, 4}
	}
	if len(hour) != 5 {
		hour = "14:00"
	}
	return model.MeetingConfig{Days: days, Hour: hour, Paused: s.Setting("meeting_paused", "0") == "1"}
}

// EnsurePeriods 按当前组会安排给每个课题补齐未来的时段：已存在的日期不重复建，
// 历史的、挂着资料的时段一律不动。每次改组会设置或新建课题后调用一次即可。
func (s *Store) EnsurePeriods() error {
	cfg := s.MeetingConfig()
	// 整体暂停时不再补新时段；已有的不动（用户主动设的状态全部保留）。
	if cfg.Paused {
		return nil
	}
	// 老库里的共用时段先归到第一个课题，避免和课题自己的时段重复。
	if err := s.migratePeriodProjects(); err != nil {
		return err
	}

	projects, err := s.Projects()
	if err != nil {
		return err
	}
	pids := []string{}
	for _, p := range projects {
		pids = append(pids, p.ID)
	}
	if len(pids) == 0 {
		pids = []string{""}
	}

	now := Now()
	for _, pid := range pids {
		if err := s.ensurePeriodsFor(pid, cfg, now); err != nil {
			return err
		}
	}
	return nil
}

// migratePeriodProjects 把没有课题归属的老时段一次性挂到第一个课题下。
// 没有课题时先不动，等用户建了课题再迁。
func (s *Store) migratePeriodProjects() error {
	if s.Setting("periods_project_migrated", "") == "1" {
		return nil
	}
	list, err := s.Projects()
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return nil
	}
	if _, err := s.DB.Exec(`UPDATE periods SET project_id=? WHERE COALESCE(project_id,'')=''`, list[0].ID); err != nil {
		return err
	}
	return s.SetSetting("periods_project_migrated", "1")
}

func (s *Store) ensurePeriodsFor(pid string, cfg model.MeetingConfig, now time.Time) error {
	existing := map[string]bool{}
	rows, err := s.DB.Query(`SELECT at FROM periods WHERE COALESCE(project_id,'')=?`, pid)
	if err != nil {
		return err
	}
	for rows.Next() {
		var at string
		_ = rows.Scan(&at)
		existing[at] = true
	}
	rows.Close()

	// 只补齐最近 4 个未来边界，避免历史列表被一堆未来时段刷屏。
	count := 0
	for i := 0; i < 40 && count < 4; i++ {
		day := now.AddDate(0, 0, i)
		hit := false
		for _, d := range cfg.Days {
			if int(day.Weekday()) == d {
				hit = true
				break
			}
		}
		if !hit {
			continue
		}
		at := day.Format("2006-01-02")
		if existing[at] {
			count++
			continue
		}
		label := fmt.Sprintf("%02d-%02d 组会", day.Month(), day.Day())
		if _, err := s.DB.Exec(`INSERT INTO periods(id,project_id,label,at,state) VALUES(?,?,?,?,?)`,
			NewID("m"), pid, label, at, "upcoming"); err != nil {
			return err
		}
		existing[at] = true
		count++
	}
	return nil
}

// PeriodMaterials 汇总某时段挂着的全部资料（deck / 日志 / 文件），
// 供做 PPT 或组会简报时一次性取用。
func (s *Store) PeriodMaterials(periodID string) (map[string]any, error) {
	decks, err := s.DecksByPeriod(periodID)
	if err != nil {
		return nil, err
	}
	notes, err := s.Notes(periodID, 200)
	if err != nil {
		return nil, err
	}
	files, err := s.FilesByPeriod(periodID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"decks": decks, "notes": notes, "files": files}, nil
}

// DecksByPeriod 读某时段下的演示文稿。
func (s *Store) DecksByPeriod(periodID string) ([]model.Deck, error) {
	rows, err := s.DB.Query(`SELECT id,name,pages,rev,COALESCE(deck_date,''),COALESCE(note,'') FROM decks WHERE period_id=? ORDER BY deck_date DESC`, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Deck{}
	for rows.Next() {
		var d model.Deck
		if err := rows.Scan(&d.ID, &d.Name, &d.Pages, &d.Rev, &d.Date, &d.Note); err != nil {
			return nil, err
		}
		d.PeriodID = periodID
		out = append(out, d)
	}
	return out, rows.Err()
}

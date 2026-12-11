package store

import (
	"fmt"
	"strings"
	"time"

	"researchd/internal/model"
)

// MeetingConfig 读全局组会安排。days 是周几（0=周日..6=周六），hour 是 24 小时制的 "15:04"。
// 存在 settings 里，默认周一(1)、周四(4) 14:00；paused=1 表示整体暂停自动排期。
func (s *Store) MeetingConfig() model.MeetingConfig {
	days := parseDays(s.Setting("meeting_days", "1,4"))
	if len(days) == 0 {
		days = []int{1, 4}
	}
	hour := normalizeHour(s.Setting("meeting_hour", "14:00"))
	return model.MeetingConfig{Days: days, Hour: hour, Paused: s.Setting("meeting_paused", "0") == "1"}
}

// MeetingConfigFor 课题自己的排期优先，没设就继承全局。
func (s *Store) MeetingConfigFor(pid string) model.MeetingConfig {
	cfg := s.MeetingConfig()
	if pid == "" {
		return cfg
	}
	var daysStr, hour string
	if err := s.DB.QueryRow(`SELECT COALESCE(meeting_days,''),COALESCE(meeting_hour,'') FROM projects WHERE id=?`, pid).
		Scan(&daysStr, &hour); err != nil {
		return cfg
	}
	if d := parseDays(daysStr); len(d) > 0 {
		cfg.Days = d
	}
	if hour != "" {
		cfg.Hour = normalizeHour(hour)
	}
	return cfg
}

func parseDays(str string) []int {
	days := []int{}
	for _, p := range strings.Split(str, ",") {
		var d int
		if _, err := fmt.Sscanf(strings.TrimSpace(p), "%d", &d); err == nil && d >= 0 && d <= 6 {
			days = append(days, d)
		}
	}
	return days
}

func normalizeHour(h string) string {
	h = strings.TrimSpace(h)
	if len(h) != 5 || h[2] != ':' {
		return "14:00"
	}
	var hh, mm int
	if _, err := fmt.Sscanf(h, "%d:%d", &hh, &mm); err != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return "14:00"
	}
	return fmt.Sprintf("%02d:%02d", hh, mm)
}

// SessionID 是组会场次的确定性 id：同一天同一时刻的所有课题共用一场。
func SessionID(at, hour string) string {
	return "s_" + at + "_" + strings.ReplaceAll(normalizeHour(hour), ":", "")
}

// ParseSessionID 把 s_2026-12-14_1400 拆回日期和时刻。
func ParseSessionID(id string) (at, hour string, ok bool) {
	if !strings.HasPrefix(id, "s_") {
		return "", "", false
	}
	body := strings.TrimPrefix(id, "s_")
	i := strings.LastIndex(body, "_")
	if i <= 0 || i == len(body)-1 {
		return "", "", false
	}
	at, hhmm := body[:i], body[i+1:]
	if len(hhmm) != 4 {
		return "", "", false
	}
	var hh, mm int
	if _, err := fmt.Sscanf(hhmm, "%02d%02d", &hh, &mm); err != nil || hh > 23 || mm > 59 {
		return "", "", false
	}
	if _, err := time.ParseInLocation("2006-01-02", at, CST); err != nil {
		return "", "", false
	}
	return at, fmt.Sprintf("%02d:%02d", hh, mm), true
}

// SessionRows 读一场组会里所有课题的参与行；不是场次 id 时按单行处理。
func (s *Store) SessionRows(id string) ([]model.MeetingRow, error) {
	at, hour, ok := ParseSessionID(id)
	q := `SELECT id,COALESCE(project_id,'') FROM periods WHERE id=?`
	args := []any{id}
	if ok {
		q = `SELECT id,COALESCE(project_id,'') FROM periods WHERE at=? AND hour=? ORDER BY project_id`
		args = []any{at, hour}
	}
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.MeetingRow{}
	for rows.Next() {
		var r model.MeetingRow
		if err := rows.Scan(&r.ID, &r.PID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) periodRowIDs(sessionID string) ([]string, error) {
	rows, err := s.SessionRows(sessionID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	return ids, nil
}

// EnsureParticipation 把课题加进某场组会：没有它的参与行就补一行。
func (s *Store) EnsureParticipation(sessionID, pid string) error {
	at, hour, ok := ParseSessionID(sessionID)
	if !ok {
		return fmt.Errorf("组会 id 不对：%s", sessionID)
	}
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM periods WHERE at=? AND hour=? AND project_id=?`,
		at, hour, pid).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	label := meetingLabel(at)
	_, err := s.DB.Exec(`INSERT INTO periods(id,project_id,label,at,hour,state) VALUES(?,?,?,?,?,?)`,
		NewID("m"), pid, label, at, hour, "upcoming")
	return err
}

// CreateMeeting 手动建一场组会，参与的课题各建一行。
func (s *Store) CreateMeeting(at, hour string, pids []string) (string, error) {
	at = strings.TrimSpace(at)
	if _, err := time.ParseInLocation("2006-01-02", at, CST); err != nil {
		return "", fmt.Errorf("日期格式要 YYYY-MM-DD")
	}
	hour = normalizeHour(hour)
	if len(pids) == 0 {
		return "", fmt.Errorf("至少选一个课题")
	}
	for _, pid := range pids {
		var exists int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM projects WHERE id=?`, pid).Scan(&exists); err != nil {
			return "", err
		}
		if exists == 0 {
			return "", fmt.Errorf("课题不存在：%s", pid)
		}
	}
	label := meetingLabel(at)
	for _, pid := range pids {
		var n int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM periods WHERE at=? AND hour=? AND project_id=?`,
			at, hour, pid).Scan(&n); err != nil {
			return "", err
		}
		if n > 0 {
			continue
		}
		if _, err := s.DB.Exec(`INSERT INTO periods(id,project_id,label,at,hour,state) VALUES(?,?,?,?,?,?)`,
			NewID("m"), pid, label, at, hour, "upcoming"); err != nil {
			return "", err
		}
	}
	return SessionID(at, hour), nil
}

func meetingLabel(at string) string {
	if t, err := time.ParseInLocation("2006-01-02", at, CST); err == nil {
		return fmt.Sprintf("%02d-%02d 组会", t.Month(), t.Day())
	}
	return at + " 组会"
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
		if err := s.ensurePeriodsFor(pid, s.MeetingConfigFor(pid), now); err != nil {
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
	rows, err := s.DB.Query(`SELECT at,COALESCE(hour,'') FROM periods WHERE COALESCE(project_id,'')=?`, pid)
	if err != nil {
		return err
	}
	for rows.Next() {
		var at, hour string
		_ = rows.Scan(&at, &hour)
		existing[at+"|"+normalizeHour(hour)] = true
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
		key := at + "|" + cfg.Hour
		if existing[key] {
			count++
			continue
		}
		// 同一课题同一天已经有一场还没开的，改时刻而不是再建一场
		var oldID string
		if err := s.DB.QueryRow(`SELECT id FROM periods
			WHERE COALESCE(project_id,'')=? AND at=? AND state='upcoming' LIMIT 1`, pid, at).Scan(&oldID); err == nil {
			if _, err := s.DB.Exec(`UPDATE periods SET hour=?,label=? WHERE id=?`,
				cfg.Hour, meetingLabel(at), oldID); err != nil {
				return err
			}
			existing[key] = true
			count++
			continue
		}
		if _, err := s.DB.Exec(`INSERT INTO periods(id,project_id,label,at,hour,state) VALUES(?,?,?,?,?,?)`,
			NewID("m"), pid, meetingLabel(at), at, cfg.Hour, "upcoming"); err != nil {
			return err
		}
		existing[key] = true
		count++
	}
	return nil
}

// RemoveParticipation 把课题从某场组会移走；这场里还有它的资料就不让移。
func (s *Store) RemoveParticipation(sessionID, pid string) error {
	at, hour, ok := ParseSessionID(sessionID)
	if !ok {
		return fmt.Errorf("组会 id 不对：%s", sessionID)
	}
	var rowID string
	if err := s.DB.QueryRow(`SELECT id FROM periods WHERE at=? AND hour=? AND project_id=?`,
		at, hour, pid).Scan(&rowID); err != nil {
		return nil
	}
	var n int
	for _, table := range []string{"decks", "notes", "files", "tasks"} {
		var c int
		_ = s.DB.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE period_id=?`, rowID).Scan(&c)
		n += c
	}
	if n > 0 {
		return fmt.Errorf("这个课题在这场还有 %d 项资料，先移走再移除课题", n)
	}
	_, err := s.DB.Exec(`DELETE FROM periods WHERE id=?`, rowID)
	return err
}

// PeriodMaterials 汇总某场组会挂着的全部资料（deck / 日志 / 文件），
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

// DecksByPeriod 读某场组会下的演示文稿（场次 id 会汇总所有课题行）。
func (s *Store) DecksByPeriod(periodID string) ([]model.Deck, error) {
	ids, err := s.periodRowIDs(periodID)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []model.Deck{}, nil
	}
	q := `SELECT id,COALESCE(project_id,''),name,pages,rev,COALESCE(deck_date,''),COALESCE(note,''),COALESCE(period_id,'')
		FROM decks WHERE period_id IN (?` + strings.Repeat(",?", len(ids)-1) + `) ORDER BY deck_date DESC`
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Deck{}
	for rows.Next() {
		var d model.Deck
		if err := rows.Scan(&d.ID, &d.PID, &d.Name, &d.Pages, &d.Rev, &d.Date, &d.Note, &d.PeriodID); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

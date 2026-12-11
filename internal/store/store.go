package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// CST 固定东八区，不依赖系统时区，也不读 tzdata。
var CST = time.FixedZone("CST", 8*3600)

func Now() time.Time { return time.Now().In(CST) }

func Today() string { return Now().Format("2006-01-02") }

func Day(offset int) string {
	return Now().AddDate(0, 0, offset).Format("2006-01-02")
}

type Store struct {
	DB       *sql.DB
	DataDir  string
	FilesDir string
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	filesDir := filepath.Join(dataDir, "files")
	if err := os.MkdirAll(filesDir, 0o755); err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", filepath.Join(dataDir, "research.db")+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	s := &Store{DB: db, DataDir: dataDir, FilesDir: filesDir}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.DB.Close() }

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS projects(
			id TEXT PRIMARY KEY, name TEXT NOT NULL, stage TEXT DEFAULT '',
			role TEXT DEFAULT '', progress INTEGER DEFAULT 0, due TEXT DEFAULT '',
			created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS tasks(
			id TEXT PRIMARY KEY, project_id TEXT NOT NULL, title TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'todo', due TEXT DEFAULT '', tag TEXT DEFAULT '',
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS task_events(
			id INTEGER PRIMARY KEY AUTOINCREMENT, task_id TEXT NOT NULL,
			text TEXT NOT NULL, created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS periods(
			id TEXT PRIMARY KEY, project_id TEXT NOT NULL, label TEXT NOT NULL,
			at TEXT NOT NULL, state TEXT NOT NULL DEFAULT 'upcoming')`,
		`CREATE TABLE IF NOT EXISTS decks(
			id TEXT PRIMARY KEY, project_id TEXT NOT NULL, period_id TEXT DEFAULT '',
			name TEXT NOT NULL, pages INTEGER DEFAULT 0, rev INTEGER DEFAULT 1,
			note TEXT DEFAULT '', styles TEXT DEFAULT '',
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS deck_pages(
			id INTEGER PRIMARY KEY AUTOINCREMENT, deck_id TEXT NOT NULL,
			ord INTEGER NOT NULL, html TEXT NOT NULL, notes TEXT DEFAULT '')`,
		`CREATE TABLE IF NOT EXISTS deck_revs(
			id INTEGER PRIMARY KEY AUTOINCREMENT, deck_id TEXT NOT NULL,
			rev INTEGER NOT NULL, pages INTEGER NOT NULL, note TEXT DEFAULT '',
			snapshot TEXT DEFAULT '', created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS deck_shares(
			deck_id TEXT PRIMARY KEY, key TEXT NOT NULL,
			expires_at TEXT DEFAULT '', created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS files(
			id TEXT PRIMARY KEY, name TEXT NOT NULL, kind TEXT DEFAULT '',
			size TEXT DEFAULT '', bytes INTEGER DEFAULT 0, sha TEXT DEFAULT '',
			mount TEXT DEFAULT '', source TEXT DEFAULT '', period_id TEXT DEFAULT '',
			path TEXT DEFAULT '', created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS outputs(
			id TEXT PRIMARY KEY, project_id TEXT DEFAULT '', kind TEXT NOT NULL,
			title TEXT NOT NULL, venue TEXT DEFAULT '', state TEXT DEFAULT '',
			pct INTEGER DEFAULT 0)`,
		`CREATE TABLE IF NOT EXISTS events(
			id INTEGER PRIMARY KEY AUTOINCREMENT, kind TEXT NOT NULL, ref TEXT DEFAULT '',
			text TEXT NOT NULL, actor TEXT DEFAULT '', cls TEXT DEFAULT '',
			created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS notes(
			id INTEGER PRIMARY KEY AUTOINCREMENT, period_id TEXT DEFAULT '',
			title TEXT DEFAULT '', content TEXT NOT NULL,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS activity(
			id INTEGER PRIMARY KEY AUTOINCREMENT, kind TEXT NOT NULL, obj TEXT DEFAULT '',
			detail TEXT DEFAULT '', source TEXT DEFAULT '', created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS notify_rules(
			id TEXT PRIMARY KEY, name TEXT NOT NULL, trigger TEXT DEFAULT '',
			at TEXT DEFAULT '', channels TEXT DEFAULT '', enabled INTEGER DEFAULT 1)`,
		`CREATE TABLE IF NOT EXISTS agent_alerts(id INTEGER PRIMARY KEY AUTOINCREMENT,
            session_id TEXT NOT NULL, name TEXT NOT NULL, tool TEXT NOT NULL, state TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS agent_sessions(
			id TEXT PRIMARY KEY, tool TEXT DEFAULT '', name TEXT NOT NULL,
			cmd TEXT DEFAULT '', state TEXT NOT NULL DEFAULT 'idle',
			started_at TEXT NOT NULL, ended_at TEXT DEFAULT '',
			tokens TEXT DEFAULT '', duration TEXT DEFAULT '')`,
		`CREATE TABLE IF NOT EXISTS reminders(
			id TEXT PRIMARY KEY, content TEXT NOT NULL, fire_at TEXT NOT NULL,
			repeat TEXT NOT NULL DEFAULT 'once', task_id TEXT DEFAULT '',
			status TEXT NOT NULL DEFAULT 'pending', created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS settings(
			key TEXT PRIMARY KEY, value TEXT DEFAULT '')`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_pid ON tasks(project_id)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_deck_shares_key ON deck_shares(key)`,
		`CREATE INDEX IF NOT EXISTS idx_events_time ON events(created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_notes_period ON notes(period_id)`,
		`CREATE INDEX IF NOT EXISTS idx_activity_time ON activity(created_at)`,
	}
	for _, q := range stmts {
		if _, err := s.DB.Exec(q); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	// 老库补列：加过就跳过
	for _, c := range []struct{ table, col, def string }{
		{"agent_sessions", "external_id", "TEXT NOT NULL DEFAULT ''"},
		{"agent_sessions", "device", "TEXT NOT NULL DEFAULT ''"},
		{"tasks", "priority", "INTEGER DEFAULT 1"},
		{"tasks", "detail", "TEXT DEFAULT ''"},
		{"tasks", "archived", "INTEGER DEFAULT 0"},
		{"tasks", "period_id", "TEXT DEFAULT ''"},
		{"tasks", "auto", "INTEGER DEFAULT 0"},
		{"decks", "styles", "TEXT DEFAULT ''"},
		{"decks", "deck_date", "TEXT DEFAULT ''"},
		{"deck_revs", "snapshot", "TEXT DEFAULT ''"},
	} {
		s.DB.Exec(`ALTER TABLE ` + c.table + ` ADD COLUMN ` + c.col + ` ` + c.def)
	}
	_, err := s.DB.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_agent_external ON agent_sessions(tool,external_id) WHERE external_id<>''`)
	if err != nil {
		return err
	}
	// 依赖新列的索引放在补列之后建
	if _, err := s.DB.Exec(`CREATE INDEX IF NOT EXISTS idx_tasks_period ON tasks(period_id)`); err != nil {
		return err
	}
	if err := s.ensureRules(); err != nil {
		return err
	}
	// 按组会安排补齐未来时段（默认周一/周四 14:00）。历史时段不动。
	if err := s.EnsurePeriods(); err != nil {
		return err
	}
	// 一次性把旧版记在 events 里的人工日志搬进 notes（不删旧行，可回溯）。
	return s.migrateLogEvents()
}

// migrateLogEvents 把历史 log 事件搬到 notes 表。用 settings 标记保证只跑一次，
// 旧事件行保留不删：万一迁移结果不对，原始数据还在。
func (s *Store) migrateLogEvents() error {
	if s.Setting("migrated_log_events", "") == "1" {
		return nil
	}
	rows, err := s.DB.Query(`SELECT text,created_at FROM events WHERE kind='log' ORDER BY id`)
	if err != nil {
		return err
	}
	type oldLog struct{ text, at string }
	var old []oldLog
	for rows.Next() {
		var o oldLog
		if err := rows.Scan(&o.text, &o.at); err != nil {
			rows.Close()
			return err
		}
		old = append(old, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, o := range old {
		// 标题取第一行，正文保留全文。
		title := o.text
		if i := strings.IndexAny(o.text, "\r\n"); i > 0 {
			title = o.text[:i]
		}
		if len([]rune(title)) > 60 {
			title = string([]rune(title)[:60])
		}
		if _, err := s.DB.Exec(`INSERT INTO notes(period_id,title,content,created_at,updated_at) VALUES('',?,?,?,?)`,
			title, o.text, o.at, o.at); err != nil {
			return err
		}
	}
	return s.SetSetting("migrated_log_events", "1")
}

// ensureRules 只在规则表为空时补上默认项，老库已有规则就不动。
func (s *Store) ensureRules() error {
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM notify_rules`).Scan(&n); err != nil || n > 0 {
		return err
	}
	// 汇总类默认关着，想要再打开；Agent 完成是即时提醒，默认开。
	rules := []struct {
		id, name, trigger, at, ch string
		on                        int
	}{
		{"r_daily", "每日汇总", "每天 08:30", "08:30", "钉钉,邮件", 0},
		{"r_week", "每周汇总", "每周一 09:00", "09:00", "钉钉,邮件", 0},
		{"r_agent", "Agent 完成", "会话结束或出错时", "即时", "钉钉,邮件", 1},
	}
	for _, r := range rules {
		if _, err := s.DB.Exec(`INSERT INTO notify_rules(id,name,trigger,at,channels,enabled)
			VALUES(?,?,?,?,?,?)`, r.id, r.name, r.trigger, r.at, r.ch, r.on); err != nil {
			return err
		}
	}
	return nil
}

func NewID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func (s *Store) Setting(key, def string) string {
	var v string
	err := s.DB.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if err != nil {
		return def
	}
	return v
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.DB.Exec(`INSERT INTO settings(key,value) VALUES(?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

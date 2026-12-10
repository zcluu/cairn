package store

import (
	"strings"
	"testing"
	"time"
)

func TestMigrateLogEventsToNotesOnce(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// 模拟老库：两条 log 事件 + 一堆 agent 心跳 + 一条 task 事件
	at := Now().Format(time.RFC3339)
	_, _ = st.DB.Exec(`INSERT INTO events(kind,ref,text,actor,cls,created_at) VALUES
		('log','','【组会】补录实验', 'MCP','',?)`, at)
	_, _ = st.DB.Exec(`INSERT INTO events(kind,ref,text,actor,cls,created_at) VALUES
		('log','','第二行正文', 'MCP','',?)`, at)
	_, _ = st.DB.Exec(`INSERT INTO events(kind,ref,text,actor,cls,created_at) VALUES
		('agent','','开始工作', 'codebuddy','',?)`, at)
	_, _ = st.DB.Exec(`INSERT INTO events(kind,ref,text,actor,cls,created_at) VALUES
		('task','','新建任务', '我','',?)`, at)
	// Open() 在空库上已写过迁移标记，这里重置以模拟「带老数据的旧库首次启动」
	_ = st.SetSetting("migrated_log_events", "")

	if err := st.migrateLogEvents(); err != nil {
		t.Fatal(err)
	}
	notes, err := st.Notes("", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 2 {
		t.Fatalf("want 2 migrated notes, got %d", len(notes))
	}
	if notes[0].Title != "【组会】补录实验" || !strings.Contains(notes[0].Content, "补录实验") {
		t.Fatalf("note content lost: %+v", notes[0])
	}

	// 再跑一次不能重复搬
	if err := st.migrateLogEvents(); err != nil {
		t.Fatal(err)
	}
	notes, _ = st.Notes("", 100)
	if len(notes) != 2 {
		t.Fatalf("migration ran twice, got %d notes", len(notes))
	}

	// 「科研动态」不再混进 agent / log
	events, err := st.Events(50)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		if strings.Contains(e.Text, "开始工作") || strings.Contains(e.Text, "补录实验") {
			t.Fatalf("event stream still polluted: %+v", e)
		}
	}
}

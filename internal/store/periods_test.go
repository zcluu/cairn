package store

import (
	"testing"
)

func TestMeetingsOrderAndState(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// 清掉 EnsurePeriods 自动补的，构造可控数据
	_, _ = st.DB.Exec(`DELETE FROM periods`)
	_, _ = st.DB.Exec(`INSERT INTO periods(id,project_id,label,at,state) VALUES
		('m_far','','远期','2027-02-01','upcoming'),
		('m_past','','过去','2026-12-01','upcoming'),
		('m_near','','近期','2026-12-14','upcoming'),
		('m_paused','','暂停','2026-12-17','paused'),
		('m_skip','','跳过','2026-12-21','skipped')`)

	ms, err := st.Meetings()
	if err != nil {
		t.Fatal(err)
	}
	// 升序：过去 → 近期 → 暂停 → 跳过 → 远期
	if len(ms) < 5 || ms[0].ID != "m_past" || ms[1].ID != "m_near" || ms[len(ms)-1].ID != "m_far" {
		t.Fatalf("bad order: %+v", ms)
	}
	byID := map[string]string{}
	for _, m := range ms {
		byID[m.ID] = m.State
	}
	if byID["m_past"] != "archived" || byID["m_near"] != "upcoming" {
		t.Fatalf("date-derived state wrong: %+v", byID)
	}
	if byID["m_paused"] != "paused" || byID["m_skip"] != "skipped" {
		t.Fatalf("explicit state overwritten: %+v", byID)
	}

	// 下一次 = 第一个 upcoming = m_near，不是最远的 m_far
	var next string
	for _, m := range ms {
		if m.State == "upcoming" {
			next = m.ID
			break
		}
	}
	if next != "m_near" {
		t.Fatalf("next should be m_near, got %s", next)
	}
}

func TestEnsurePeriodsRespectsPause(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_ = st.SetSetting("meeting_paused", "1")
	_, _ = st.DB.Exec(`DELETE FROM periods`)
	if err := st.EnsurePeriods(); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = st.DB.QueryRow(`SELECT COUNT(*) FROM periods`).Scan(&n)
	if n != 0 {
		t.Fatalf("paused should not add periods, got %d", n)
	}

	_ = st.SetSetting("meeting_paused", "0")
	if err := st.EnsurePeriods(); err != nil {
		t.Fatal(err)
	}
	_ = st.DB.QueryRow(`SELECT COUNT(*) FROM periods`).Scan(&n)
	if n == 0 || n > 4 {
		t.Fatalf("expected 1..4 upcoming periods, got %d", n)
	}
}

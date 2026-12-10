package store

import (
	"testing"
	"time"
)

// 当天开完会之后，这一场就算过去了：新建任务要落到下一场。
func TestMeetingEndedAt(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 12, 10, h, m, 0, 0, time.UTC) }
	cases := []struct {
		date, hour string
		now        time.Time
		want       bool
	}{
		{"2026-12-09", "14:00", at(9, 0), true},
		{"2026-12-10", "14:00", at(13, 59), false},
		{"2026-12-10", "14:00", at(14, 0), true},
		{"2026-12-10", "14:00", at(19, 30), true},
		{"2026-12-11", "14:00", at(23, 0), false},
	}
	for _, c := range cases {
		if got := meetingEndedAt(c.date, c.hour, c.now); got != c.want {
			t.Fatalf("%s %s at %s: got %v want %v", c.date, c.hour, c.now, got, c.want)
		}
	}
}

// 任务默认挂到本课题下一次组会；组会跳过就顺延，开完就自动收尾。
func TestTaskFollowsMeeting(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_ = st.SetSetting("meeting_paused", "0")
	_, _ = st.DB.Exec(`DELETE FROM periods`)
	_, _ = st.DB.Exec(`INSERT INTO projects(id,name,stage,role,progress,created_at)
		VALUES('p1','课题一','','',0,'')`)
	_, _ = st.DB.Exec(`INSERT INTO periods(id,project_id,label,at,state) VALUES
		('m_mon','p1','周一','2099-01-05','upcoming'),
		('m_thu','p1','周四','2099-01-08','upcoming')`)

	task, err := st.CreateTask("p1", "写实验记录", "", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if task.PeriodID != "m_mon" || task.Due != "2099-01-05" {
		t.Fatalf("task should bind to the next meeting: %+v", task)
	}
	if task.Status != "doing" || !task.Auto {
		t.Fatalf("bound task should start as doing/auto: %+v", task)
	}

	// 周一这次跳过 → 顺延到周四
	_ = st.SetPeriodState("m_mon", "skipped")
	if err := st.RolloverTasks("m_mon"); err != nil {
		t.Fatal(err)
	}
	got, err := st.TaskByID(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.PeriodID != "m_thu" || got.Due != "2099-01-08" {
		t.Fatalf("task should roll over to the next meeting: %+v", got)
	}

	// 周四开完 → 自动完成
	_, _ = st.DB.Exec(`UPDATE periods SET at='2020-01-01' WHERE id='m_thu'`)
	list, err := st.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Status != "done" {
		t.Fatalf("task should be closed after the meeting: %+v", list)
	}
}

// 手动定过截止日的任务只换组会，不改日期，也不会被自动收尾。
func TestManualTaskKeepsDue(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_ = st.SetSetting("meeting_paused", "0")
	_, _ = st.DB.Exec(`DELETE FROM periods`)
	_, _ = st.DB.Exec(`INSERT INTO periods(id,project_id,label,at,state) VALUES
		('m1','','周一','2099-01-05','upcoming'),
		('m2','','周四','2099-01-08','upcoming')`)

	// bind=false：纯手动任务，不挂组会
	task, err := st.CreateTask("", "手动任务", "2099-02-01", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if task.PeriodID != "" || task.Auto || task.Status != "todo" {
		t.Fatalf("manual task should stay unbound/todo: %+v", task)
	}

	// 手动挂到组会：只换归属，不改截止日
	if err := st.AttachToPeriod("task", task.ID, "m1"); err != nil {
		t.Fatal(err)
	}
	got, _ := st.TaskByID(task.ID)
	if got.PeriodID != "m1" || got.Due != "2099-02-01" {
		t.Fatalf("manual due should survive attach: %+v", got)
	}
}

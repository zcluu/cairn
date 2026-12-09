package store

import (
	"strconv"
	"testing"
	"time"
)

func TestAlertCursor(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	start, err := s.AgentAlerts(-1)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range [][2]string{{"A", "wait"}, {"B", "wait"}, {"B", "wait"}, {"B", "done"}, {"B", "idle"}, {"A", "err"}} {
		if _, err := s.UpsertSession("tool", p[0], "same", "", p[1], "", ""); err != nil {
			t.Fatal(err)
		}
	}
	b, err := s.AgentAlerts(start.Cursor)
	if err != nil || len(b.Events) != 4 {
		t.Fatalf("expected four distinct transitions: %+v %v", b, err)
	}
	if b.Events[0].SessionID == b.Events[1].SessionID || b.Events[2].SessionID != b.Events[1].SessionID || b.Events[2].State != "done" {
		t.Fatal(b)
	}
	next, err := s.AgentAlerts(b.Cursor)
	if err != nil || len(next.Events) != 0 {
		t.Fatal(next, err)
	}
}

func TestSessionIdentity(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ids := map[string]bool{}
	for _, key := range [][2]string{{"one", "a"}, {"one", "b"}, {"two", "a"}, {"three", ""}} {
		row, err := s.UpsertSession(key[0], key[1], "same project", "", "work", "", "")
		if err != nil || ids[row.ID] {
			t.Fatalf("identity collision: %v", err)
		}
		ids[row.ID] = true
		again, err := s.UpsertSession(key[0], key[1], "same project", "", "done", "", "")
		if err != nil || again.ID != row.ID {
			t.Fatalf("unstable identity: %v", err)
		}
	}
}

func TestAdoptsLegacySessionOnFirstExternalID(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	legacy, err := s.UpsertSession("codebuddy", "", "same project", "", "work", "", "")
	if err != nil {
		t.Fatal(err)
	}
	row, err := s.UpsertSession("codebuddy", "ext-1", "same project", "", "work", "", "")
	if err != nil || row.ID != legacy.ID {
		t.Fatalf("legacy row not adopted: %v %v", row, err)
	}
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM agent_sessions`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("expected a single session, got %d (%v)", n, err)
	}

	// 心跳断掉的旧记录不该被认领，否则新对话会挂在几天前的会话上。
	if _, err := s.DB.Exec(`UPDATE agent_sessions SET external_id='', ended_at=? WHERE id=?`,
		Now().Add(-time.Hour).Format(time.RFC3339), legacy.ID); err != nil {
		t.Fatal(err)
	}
	next, err := s.UpsertSession("codebuddy", "ext-2", "same project", "", "work", "", "")
	if err != nil || next.ID == legacy.ID {
		t.Fatalf("stale legacy row must not be adopted: %v %v", next, err)
	}
}

func TestAnonymousEventJoinsLiveSession(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	row, err := s.UpsertSession("codebuddy", "ext-1", "same project", "", "work", "", "")
	if err != nil {
		t.Fatal(err)
	}
	// 同一段对话里不带 ID 的事件要回到这条会话上，而不是另起一条
	again, err := s.UpsertSession("codebuddy", "", "same project", "", "wait", "", "")
	if err != nil || again.ID != row.ID {
		t.Fatalf("anonymous event opened a second session: %v %v", again, err)
	}
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM agent_sessions`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("expected a single session, got %d (%v)", n, err)
	}
}

func TestStaleWorkIsNotRunning(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	row, err := s.UpsertSession("codebuddy", "", "forgotten", "", "work", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`UPDATE agent_sessions SET ended_at=? WHERE id=?`,
		Now().Add(-time.Hour).Format(time.RFC3339), row.ID); err != nil {
		t.Fatal(err)
	}
	list, err := s.Sessions()
	if err != nil || len(list) != 1 || list[0].State != "done" {
		t.Fatalf("silent session still looks active: %+v %v", list, err)
	}
}

func TestRecentCompletionWhileOtherSessionsWait(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.DB.Close()
	for i := 0; i < 25; i++ {
		if _, err := s.UpsertSession("test", "", strconv.Itoa(i), "", "wait", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, state := range []string{"work", "done"} {
		if _, err := s.UpsertSession("test", "", "finished", "", state, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	live := s.AgentLive()
	if live.State != "wait" || len(live.Completed) != 1 || live.Completed[0] != "finished" {
		t.Fatalf("state=%s, completed=%v", live.State, live.Completed)
	}
	if _, err := s.DB.Exec(`UPDATE agent_sessions SET ended_at=? WHERE name='finished'`, Now().Add(-time.Minute).Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if done := s.AgentLive().Completed; len(done) != 0 {
		t.Fatalf("expired completion still present: %v", done)
	}
}

func TestLiveKeepsDevicesApart(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.UpsertSession("codebuddy", "a", "same project", "", "work", "", "laptop"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpsertSession("codebuddy", "b", "same project", "", "wait", "", "desk"); err != nil {
		t.Fatal(err)
	}
	live := s.AgentLive()
	dev := live.ProviderDevices["codebuddy"]
	if dev["laptop"] != "work" || dev["desk"] != "wait" {
		t.Fatalf("devices collapsed: %v", live.ProviderDevices)
	}
	if live.DeviceSeen["codebuddy"]["laptop"] == 0 {
		t.Fatalf("missing report time: %v", live.DeviceSeen)
	}
}

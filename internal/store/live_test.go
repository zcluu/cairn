package store

import (
	"strconv"
	"testing"
	"time"
)

func TestSessionIdentity(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ids := map[string]bool{}
	for _, key := range [][2]string{{"one", "a"}, {"one", "b"}, {"two", "a"}, {"one", ""}} {
		row, err := s.UpsertSession(key[0], key[1], "same project", "", "work", "")
		if err != nil || ids[row.ID] {
			t.Fatalf("identity collision: %v", err)
		}
		ids[row.ID] = true
		again, err := s.UpsertSession(key[0], key[1], "same project", "", "done", "")
		if err != nil || again.ID != row.ID {
			t.Fatalf("unstable identity: %v", err)
		}
	}
}

func TestRecentCompletionWhileOtherSessionsWait(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.DB.Close()
	for i := 0; i < 25; i++ {
		if _, err := s.UpsertSession("test", "", strconv.Itoa(i), "", "wait", ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, state := range []string{"work", "done"} {
		if _, err := s.UpsertSession("test", "", "finished", "", state, ""); err != nil {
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

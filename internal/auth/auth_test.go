package auth

import (
	"testing"
	"time"

	"researchd/internal/store"
)

func newAuth(t *testing.T) (*Auth, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	a, _, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	return a, st
}

func TestTicketRoundTripAndExpiry(t *testing.T) {
	a, _ := newAuth(t)

	tok, exp := a.SignTicket("论文.pdf", "文献", time.Minute)
	if exp.Before(time.Now()) {
		t.Fatal("ticket already expired")
	}
	name, mount, err := a.VerifyTicket(tok)
	if err != nil || name != "论文.pdf" || mount != "文献" {
		t.Fatalf("verify: %q %q %v", name, mount, err)
	}

	// 改一个字符就必须失败
	bad := tok[:len(tok)-1] + "0"
	if bad == tok {
		bad = tok[:len(tok)-1] + "1"
	}
	if _, _, err := a.VerifyTicket(bad); err == nil {
		t.Fatal("tampered ticket accepted")
	}

	old, _ := a.SignTicket("x.txt", "未分类", -time.Second)
	if _, _, err := a.VerifyTicket(old); err == nil {
		t.Fatal("expired ticket accepted")
	}

	// 换令牌后旧票据作废
	tok2, _ := a.SignTicket("a.txt", "未分类", time.Minute)
	if _, err := a.Rotate(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.VerifyTicket(tok2); err == nil {
		t.Fatal("ticket survived rotation")
	}
}

func TestRotatePersistsAndInvalidates(t *testing.T) {
	a, st := newAuth(t)
	old := a.Token()

	fresh, err := a.Rotate()
	if err != nil {
		t.Fatal(err)
	}
	if fresh == old || len(fresh) != 32 {
		t.Fatalf("unexpected token %q", fresh)
	}
	if a.Token() != fresh {
		t.Fatal("in-memory token not updated")
	}
	if st.Setting("token", "") != fresh {
		t.Fatal("token not persisted")
	}

	// 重启后还是新的那个
	a2, _, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	if a2.Token() != fresh {
		t.Fatal("token changed across restart")
	}
}

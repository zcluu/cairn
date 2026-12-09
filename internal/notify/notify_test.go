package notify

import (
	"testing"

	"researchd/internal/store"
)

func TestUnconfiguredChannelIsSkipped(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	n := New(st)

	if res := n.Test(); res["提示"] == "" {
		t.Fatalf("no channel configured should say so, got %v", res)
	}

	if err := st.SetSetting("dingtalk_webhook", "http://127.0.0.1:1/hook"); err != nil {
		t.Fatal(err)
	}
	res := n.Test()
	if _, ok := res["邮件"]; ok {
		t.Fatalf("email is not configured but was reported: %v", res)
	}
	if _, ok := res["钉钉"]; !ok {
		t.Fatalf("dingtalk is configured but was skipped: %v", res)
	}
}

func TestSMTPServerMayCarryPort(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	n := New(st)
	st.SetSetting("smtp_host", "127.0.0.1:1")
	st.SetSetting("smtp_user", "a@b.c")
	st.SetSetting("smtp_pass", "x")
	st.SetSetting("smtp_to", "d@e.f")

	// 端口写进服务器里也要认，且连不上时只报发送失败，而不是"未配置"
	if got := n.mail("t", "b"); got == "未配置 SMTP" || got == "未配置收件人" {
		t.Fatalf("port in host was not understood: %s", got)
	}
}

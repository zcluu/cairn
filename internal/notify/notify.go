package notify

import (
	"log"
	"net/http"
	"strings"
	"time"

	"researchd/internal/digest"
	"researchd/internal/store"
)

type Notifier struct {
	st     *store.Store
	client *http.Client
}

func New(st *store.Store) *Notifier {
	return &Notifier{st: st, client: &http.Client{Timeout: 10 * time.Second}}
}

// Send 把一条消息发到所有可用的渠道，返回每个渠道的结果。
// 没填配置的渠道直接跳过——两个渠道有一个能用就该能发，不该被另一个拖住。

func (n *Notifier) Start(stop <-chan struct{}) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			n.tick()
		}
	}
}

func (n *Notifier) tick() {
	now := store.Now()
	hm := now.Format("15:04")
	today := now.Format("2006-01-02")

	rules, err := n.st.Rules()
	if err != nil {
		return
	}

	for _, r := range rules {
		if !r.On || r.At != hm {
			continue
		}
		// 每周汇总只在周一发，不然它会跟着每天的时间点一起触发
		if r.Name == "每周汇总" && now.Weekday() != time.Monday {
			continue
		}
		key := "lastsent_" + r.ID
		if n.st.Setting(key, "") == today {
			continue
		}

		b, err := n.st.Bootstrap()
		if err != nil {
			continue
		}
		d := digest.Build(b, "today")
		if r.Name == "每周汇总" {
			d = digest.Build(b, "week")
		}
		body := digest.Markdown(d)

		res := n.Send(r.Ch, r.Name, body)
		if err := n.st.SetSetting(key, today); err != nil {
			log.Printf("notify: 记录发送时间失败: %v", err)
		}
		n.st.AddActivity("notify", r.Name, summary(res), "系统")
	}

	n.tickReminders(now)
}

// tickReminders 每分钟看一次到点的提醒，发完把周期推到下一次。
func (n *Notifier) tickReminders(now time.Time) {
	due, err := n.st.DueReminders(now.Format(store.ReminderTime))
	if err != nil {
		return
	}
	for _, r := range due {
		body := r.Content
		if r.TaskID != "" {
			body += "\n\n任务：" + n.st.TaskTitle(r.TaskID)
		}
		res := n.Send([]string{"钉钉", "邮件"}, "提醒", body)
		n.st.AddActivity("reminder", r.Content, summary(res), "系统")
		n.st.AddEvent("reminder", r.ID, "提醒："+r.Content, "系统", "")
		n.st.AdvanceReminder(r.ID, "done", nextFire(r.FireAt, r.Repeat, now))
	}
}

// nextFire 按周期算下一次触发时刻；一次性提醒返回空串。
func nextFire(fireAt, repeat string, now time.Time) string {
	t, err := time.ParseInLocation(store.ReminderTime, fireAt, store.CST)
	if err != nil {
		return ""
	}
	if repeat != "daily" && repeat != "weekly" && repeat != "monthly" {
		return ""
	}
	step := func(t time.Time) time.Time {
		switch repeat {
		case "daily":
			return t.AddDate(0, 0, 1)
		case "weekly":
			return t.AddDate(0, 0, 7)
		}
		return t.AddDate(0, 1, 0)
	}
	for !t.After(now) {
		t = step(t)
	}
	return t.Format(store.ReminderTime)
}

func summary(res map[string]string) string {
	parts := make([]string, 0, len(res))
	for k, v := range res {
		parts = append(parts, k+" "+v)
	}
	return strings.Join(parts, " · ")
}

// NotifyAgentEvent 供 hook 调用：Agent 结束或失败时按「即时」规则推送。
func (n *Notifier) NotifyAgentEvent(state, name string) {
	if state != "done" && state != "err" {
		return
	}
	rules, err := n.st.Rules()
	if err != nil {
		return
	}
	for _, r := range rules {
		if !r.On || r.At != "即时" {
			continue
		}
		title := "Agent 已完成"
		if state == "err" {
			title = "Agent 出错"
		}
		n.Send(r.Ch, title, name+"\n\n状态："+state)
		return
	}
}

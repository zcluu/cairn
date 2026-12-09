// Package notify 是通知引擎：一张规则表 + 一套渠道配置。
// 定时提醒和组会推送都在这里。
package notify

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/smtp"
	"net/url"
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
func (n *Notifier) Send(channels []string, title, body string) map[string]string {
	res := map[string]string{}
	for _, ch := range channels {
		if !n.Ready(ch) {
			continue
		}
		switch ch {
		case "钉钉":
			res[ch] = n.dingTalk(title, body)
		case "邮件":
			res[ch] = n.mail(title, body)
		case "托盘":
			res[ch] = "跳过（桌面端在线时由 SSE 直接推送）"
		default:
			res[ch] = "未知渠道"
		}
	}
	return res
}

// Ready 判断渠道有没有配全。钉钉要 webhook，邮件要服务器和收件人；
// 缺一个就当这个渠道没启用，而不是发出去再报"未配置"。
func (n *Notifier) Ready(ch string) bool {
	switch ch {
	case "钉钉":
		return n.st.Setting("dingtalk_webhook", "") != ""
	case "邮件":
		return n.st.Setting("smtp_host", "") != "" && n.st.Setting("smtp_to", "") != ""
	case "托盘":
		return true
	}
	return false
}

func (n *Notifier) dingTalk(title, body string) string {
	hook := n.st.Setting("dingtalk_webhook", "")
	if hook == "" {
		return "未配置 webhook"
	}
	if secret := n.st.Setting("dingtalk_secret", ""); secret != "" {
		ts := fmt.Sprintf("%d", time.Now().UnixMilli())
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(ts + "\n" + secret))
		sign := url.QueryEscape(base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		sep := "?"
		if strings.Contains(hook, "?") {
			sep = "&"
		}
		hook = hook + sep + "timestamp=" + ts + "&sign=" + sign
	}

	payload := map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"title": title,
			"text":  "### " + title + "\n\n" + body,
		},
	}
	b, _ := json.Marshal(payload)
	resp, err := n.client.Post(hook, "application/json", strings.NewReader(string(b)))
	if err != nil {
		return "发送失败：" + err.Error()
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Sprintf("钉钉返回 %d", resp.StatusCode)
	}
	return "已送达"
}

func (n *Notifier) mail(title, body string) string {
	host := n.st.Setting("smtp_host", "")
	if host == "" {
		return "未配置 SMTP"
	}
	port := n.st.Setting("smtp_port", "")
	// 允许把端口写在服务器里（smtp.qq.com:465），省得两个框对不上
	if i := strings.LastIndex(host, ":"); i > 0 && !strings.Contains(host[i:], "]") {
		host, port = host[:i], host[i+1:]
	}
	if port == "" {
		port = "465"
	}
	user := n.st.Setting("smtp_user", "")
	pass := n.st.Setting("smtp_pass", "")
	to := n.st.Setting("smtp_to", "")
	if to == "" {
		return "未配置收件人"
	}

	msg := strings.Join([]string{
		"From: " + user,
		"To: " + to,
		"Subject: " + mimeHeader(title),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		body,
	}, "\r\n")

	auth := smtp.PlainAuth("", user, pass, host)
	// 465 是隐式 TLS，net/smtp 的 SendMail 只会用 STARTTLS，直接连会被服务器断掉。
	if port == "465" {
		return n.mailTLS(host, port, auth, user, to, []byte(msg))
	}
	if err := smtp.SendMail(host+":"+port, auth, user, strings.Split(to, ","), []byte(msg)); err != nil {
		return "发送失败：" + err.Error()
	}
	return "已送达"
}

func (n *Notifier) mailTLS(host, port string, auth smtp.Auth, from, to string, msg []byte) string {
	conn, err := tls.Dial("tcp", host+":"+port, &tls.Config{ServerName: host})
	if err != nil {
		return "发送失败：" + err.Error()
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		conn.Close()
		return "发送失败：" + err.Error()
	}
	defer c.Close()
	if ok, _ := c.Extension("AUTH"); ok {
		if err := c.Auth(auth); err != nil {
			return "发送失败：" + err.Error()
		}
	}
	if err := c.Mail(from); err != nil {
		return "发送失败：" + err.Error()
	}
	for _, rcpt := range strings.Split(to, ",") {
		if err := c.Rcpt(strings.TrimSpace(rcpt)); err != nil {
			return "发送失败：" + err.Error()
		}
	}
	w, err := c.Data()
	if err != nil {
		return "发送失败：" + err.Error()
	}
	if _, err := w.Write(msg); err != nil {
		return "发送失败：" + err.Error()
	}
	if err := w.Close(); err != nil {
		return "发送失败：" + err.Error()
	}
	c.Quit()
	return "已送达"
}

func mimeHeader(s string) string {
	return "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(s)) + "?="
}

// Test 给所有已配置的渠道发一条测试消息。
func (n *Notifier) Test() map[string]string {
	channels := []string{}
	for _, ch := range []string{"钉钉", "邮件"} {
		if n.Ready(ch) {
			channels = append(channels, ch)
		}
	}
	if len(channels) == 0 {
		return map[string]string{"提示": "还没配渠道：钉钉 Webhook 和 SMTP 填一个就能发"}
	}
	return n.Send(channels, "测试推送",
		"这是一条来自 ResearchDashboard 的测试消息。\n\n收到说明渠道配置正确。")
}

// Start 启动定时器：每分钟检查一次规则表，到点且今天没发过就发。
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

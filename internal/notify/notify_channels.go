package notify

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/smtp"
	"net/url"
	"strings"
	"time"
)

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

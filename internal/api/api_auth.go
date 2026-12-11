package api

import (
	"net/http"
)

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if !decodeJSON(w, r, &body, 4096) {
		return
	}
	if body.Token != s.auth.Token() {
		writeErr(w, http.StatusUnauthorized, "令牌不对")
		return
	}
	s.auth.SetCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.auth.ClearCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------- 读接口

// handleTokenRotate 换令牌：调用方必须已经用旧令牌通过鉴权。
func (s *Server) handleTokenRotate(w http.ResponseWriter, r *http.Request) {
	token, err := s.auth.Rotate()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"token": token,
		"note":  "旧令牌已失效：浏览器要重新登录，桌面端要重填 token",
	})
}

// handlePeriodState 手动控制一次组会：upcoming / paused / skipped / archived。
func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	keys := []string{"dingtalk_webhook", "dingtalk_secret", "smtp_host", "smtp_port",
		"smtp_user", "smtp_pass", "smtp_to", "storage_dir", "public_url",
		"meeting_days", "meeting_hour", "meeting_paused"}
	out := map[string]string{}
	for _, k := range keys {
		out[k] = s.st.Setting(k, "")
	}
	// 令牌本身要能看得到：手机、桌面、MCP 都靠它接入
	out["token"] = s.auth.Token()
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var body map[string]string
	if !decodeJSON(w, r, &body, 64<<10) {
		return
	}
	allowed := map[string]bool{
		"dingtalk_webhook": true, "dingtalk_secret": true,
		"smtp_host": true, "smtp_port": true, "smtp_user": true,
		"smtp_pass": true, "smtp_to": true, "public_url": true,
		"meeting_days": true, "meeting_hour": true, "meeting_paused": true,
	}
	meetingChanged := false
	if _, ok := body["meeting_days"]; ok {
		meetingChanged = true
	}
	if _, ok := body["meeting_hour"]; ok {
		meetingChanged = true
	}
	for k, v := range body {
		if !allowed[k] {
			continue
		}
		if err := s.st.SetSetting(k, v); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if meetingChanged {
		if err := s.st.EnsurePeriods(); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.hub.Broadcast("meetings")
	}
	s.st.AddActivity("edit", "设置", "更新配置", "Web")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------- 工具

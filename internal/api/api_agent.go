package api

import (
	"net/http"
	"researchd/internal/store"
	"strconv"
)

func (s *Server) handleAgentLive(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	live := s.st.AgentLive()
	if r.URL.Query().Has("after") {
		batch, ok := s.readAlerts(w, r)
		if !ok {
			return
		}
		live.Alerts = &batch
	}
	writeJSON(w, http.StatusOK, live)
}

func (s *Server) readAlerts(w http.ResponseWriter, r *http.Request) (store.AlertBatch, bool) {
	cursor, err := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	if err != nil || cursor < -1 {
		writeErr(w, 400, "无效的事件游标")
		return store.AlertBatch{}, false
	}
	batch, err := s.st.AgentAlerts(cursor)
	if err != nil {
		writeErr(w, 500, "无法读取提醒")
		return store.AlertBatch{}, false
	}
	return batch, true
}

func (s *Server) handleAgentAlerts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if batch, ok := s.readAlerts(w, r); ok {
		writeJSON(w, 200, batch)
	}
}

func (s *Server) handleGetRemote(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.st.Remote())
}

func (s *Server) handleRemote(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Action string `json:"action"`
		Page   int    `json:"page"`
		DeckID string `json:"deck_id"`
		From   string `json:"from"`
	}
	if !decodeJSON(w, r, &body, 8<<10) {
		return
	}
	remote, err := s.st.SetRemote(body.Action, body.Page, body.DeckID, body.From)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// 心跳不算状态变化，不用叫醒所有页面
	if body.Action != "ping" {
		s.hub.Broadcast("remote")
	}
	writeJSON(w, http.StatusOK, remote)
}
func (s *Server) handleAgentHook(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tool      string `json:"tool"`
		SessionID string `json:"session_id"`
		Name      string `json:"name"`
		Cmd       string `json:"cmd"`
		State     string `json:"state"`
		Tokens    string `json:"tokens"`
		Device    string `json:"device"`
	}
	if !decodeJSON(w, r, &body, 64<<10) {
		return
	}
	if body.Name == "" {
		writeErr(w, http.StatusBadRequest, "缺少会话名")
		return
	}
	if body.State == "" {
		body.State = "work"
	}

	if _, err := s.st.UpsertSession(body.Tool, body.SessionID, body.Name, body.Cmd, body.State, body.Tokens, body.Device); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Agent 调度只用于展示「谁在工作」，写进 sessions 由 agent 页呈现。
	// 不写 events：调度心跳不是事件，避免和人工/组会日志混在一条流里。
	s.hub.Broadcast("agent")

	if body.State == "done" || body.State == "err" {
		go s.notifier.NotifyAgentEvent(body.State, body.Name)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleToggleRule(w http.ResponseWriter, r *http.Request) {
	on, err := s.st.ToggleRule(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "规则不存在")
		return
	}
	s.hub.Broadcast("rules")
	writeJSON(w, http.StatusOK, map[string]bool{"on": on})
}

func (s *Server) handleNotifyTest(w http.ResponseWriter, r *http.Request) {
	res := s.notifier.Test()
	writeJSON(w, http.StatusOK, res)
}

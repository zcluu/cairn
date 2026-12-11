package api

import (
	"net/http"
	"strings"
)

// ---------------------------------------------------------------- 写接口

func (s *Server) handleToggleTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	status, title, err := s.st.ToggleTask(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "任务不存在")
		return
	}
	s.st.AddActivity("task", title, "状态改为 "+status, "Web")
	s.hub.Broadcast("tasks")
	writeJSON(w, http.StatusOK, map[string]string{"status": status})
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PID   string `json:"pid"`
		Title string `json:"title"`
		Due   string `json:"due"`
		Tag   string `json:"tag"`
		Bind  *bool  `json:"bind"`
	}
	if !decodeJSON(w, r, &body, 64<<10) {
		return
	}
	if strings.TrimSpace(body.Title) == "" {
		writeErr(w, http.StatusBadRequest, "标题不能为空")
		return
	}
	if body.PID == "" {
		writeErr(w, http.StatusBadRequest, "缺少课题")
		return
	}
	// 默认挂到本课题下一次组会：截止日跟着组会走，组会开完自动收尾
	bind := body.Bind == nil || *body.Bind
	t, err := s.st.CreateTask(body.PID, body.Title, body.Due, body.Tag, bind)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.st.AddEvent("task", t.Title, "新建任务："+t.Title, "我", "")
	s.st.AddActivity("task", t.Title, "新建任务", "Web")
	s.hub.Broadcast("tasks")
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name  string `json:"name"`
		Stage string `json:"stage"`
		Role  string `json:"role"`
	}
	if !decodeJSON(w, r, &body, 64<<10) {
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeErr(w, http.StatusBadRequest, "名称不能为空")
		return
	}
	p, err := s.st.CreateProject(body.Name, body.Stage, body.Role)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.st.AddActivity("edit", p.Name, "新建课题", "Web")
	// 新课题也要有自己的组会排期
	_ = s.st.EnsurePeriods()
	s.hub.Broadcast("projects")
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Name        *string `json:"name"`
		Stage       *string `json:"stage"`
		Role        *string `json:"role"`
		Progress    *int    `json:"progress"`
		MeetingDays *string `json:"meeting_days"`
		MeetingHour *string `json:"meeting_hour"`
	}
	if !decodeJSON(w, r, &body, 64<<10) {
		return
	}
	if err := s.st.UpdateProject(id, body.Name, body.Stage, body.Role, body.Progress, body.MeetingDays, body.MeetingHour); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// 改了组会排期就补未来时段；同一时刻的课题会自动并成一场。
	_ = s.st.EnsurePeriods()
	s.hub.Broadcast("projects")
	s.hub.Broadcast("meetings")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeckProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProjectID string `json:"project_id"`
	}
	if !decodeJSON(w, r, &body, 4<<10) {
		return
	}
	if body.ProjectID == "" {
		writeErr(w, http.StatusBadRequest, "缺少课题")
		return
	}
	if err := s.st.SetDeckProject(r.PathValue("id"), body.ProjectID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.hub.Broadcast("decks")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleFileProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProjectID string `json:"project_id"`
	}
	if !decodeJSON(w, r, &body, 4<<10) {
		return
	}
	if body.ProjectID == "" {
		writeErr(w, http.StatusBadRequest, "缺少课题")
		return
	}
	if err := s.st.SetFileProject(r.PathValue("id"), body.ProjectID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.hub.Broadcast("files")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

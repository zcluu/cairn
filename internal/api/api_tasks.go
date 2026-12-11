package api

import (
	"net/http"
	"strings"

	"researchd/internal/store"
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

// handleUpdateTask 改任务信息：标题、课题、标签、状态、所属组会。
func (s *Server) handleUpdateTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Title     *string `json:"title"`
		ProjectID *string `json:"project_id"`
		Tag       *string `json:"tag"`
		Status    *string `json:"status"`
		PeriodID  *string `json:"period_id"`
	}
	if !decodeJSON(w, r, &body, 64<<10) {
		return
	}
	if body.Status != nil {
		st := *body.Status
		if st != "todo" && st != "doing" && st != "done" {
			writeErr(w, http.StatusBadRequest, "status 只能是 todo / doing / done")
			return
		}
	}
	p := store.TaskPatch{Title: body.Title, PID: body.ProjectID, Tag: body.Tag, Status: body.Status}
	if err := s.st.UpdateTaskFields(id, p); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// 改了课题但没指定组会：旧的组会属于原课题，先摘掉
	if body.PeriodID == nil && body.ProjectID != nil {
		_ = s.st.DetachFromPeriod("task", id)
	}
	if body.PeriodID != nil {
		if strings.TrimSpace(*body.PeriodID) == "" {
			if err := s.st.DetachFromPeriod("task", id); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
		} else if err := s.st.AttachToPeriod("task", id, *body.PeriodID); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	t, err := s.st.TaskByID(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "任务不存在")
		return
	}
	s.st.AddActivity("task", t.Title, "修改任务", "Web")
	s.hub.Broadcast("tasks")
	s.hub.Broadcast("meetings")
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	title := s.st.TaskTitle(id)
	if err := s.st.DeleteTask(id); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.st.AddActivity("task", title, "删除任务", "Web")
	s.hub.Broadcast("tasks")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.st.DeleteProject(id); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.st.AddActivity("edit", id, "删除课题", "Web")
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
	// 原来挂的组会是旧课题的场次，换课题就一起摘掉
	_ = s.st.DetachFromPeriod("deck", r.PathValue("id"))
	s.hub.Broadcast("decks")
	s.hub.Broadcast("meetings")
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
	// 组会挂在旧课题的场次上，换课题就一起摘掉
	_ = s.st.DetachFromPeriod("file", r.PathValue("id"))
	s.hub.Broadcast("files")
	s.hub.Broadcast("meetings")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

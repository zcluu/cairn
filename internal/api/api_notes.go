package api

import (
	"net/http"
	"strconv"
	"strings"
)

func (s *Server) handleNotes(w http.ResponseWriter, r *http.Request) {
	periodID := r.URL.Query().Get("period")
	list, err := s.st.Notes(periodID, 500)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateNote(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title     string `json:"title"`
		Content   string `json:"content"`
		PeriodID  string `json:"period_id"`
		ProjectID string `json:"project_id"`
	}
	if !decodeJSON(w, r, &body, 8<<20) {
		return
	}
	if strings.TrimSpace(body.Content) == "" {
		writeErr(w, http.StatusBadRequest, "日志内容不能为空")
		return
	}
	id, err := s.st.AddNote(body.PeriodID, body.ProjectID, body.Title, body.Content)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.st.AddActivity("edit", "日志", body.Title, "Web")
	s.hub.Broadcast("notes")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (s *Server) handleUpdateNote(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "日志 id 错误")
		return
	}
	var body struct {
		Title     string `json:"title"`
		Content   string `json:"content"`
		PeriodID  string `json:"period_id"`
		ProjectID string `json:"project_id"`
	}
	if !decodeJSON(w, r, &body, 8<<20) {
		return
	}
	if err := s.st.UpdateNote(id, body.PeriodID, body.ProjectID, body.Title, body.Content); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.hub.Broadcast("notes")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteNote(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "日志 id 错误")
		return
	}
	if err := s.st.DeleteNote(id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.hub.Broadcast("notes")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

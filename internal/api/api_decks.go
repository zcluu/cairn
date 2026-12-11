package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"researchd/internal/model"
	"researchd/internal/store"
	"strings"
)

func (s *Server) handleCreateDeck(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PID  string `json:"pid"`
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &body, 64<<10) {
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeErr(w, http.StatusBadRequest, "名称不能为空")
		return
	}
	d, err := s.st.CreateDeck(body.PID, body.Name)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.st.AddActivity("deck", d.Name, "新建 deck", "Web")
	s.hub.Broadcast("decks")
	writeJSON(w, http.StatusOK, d)
}

// handleUpdateDeck 改演示封面信息、课题归属和组会归属。
func (s *Server) handleUpdateDeck(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Name      *string `json:"name"`
		Note      *string `json:"note"`
		Date      *string `json:"date"`
		ProjectID *string `json:"project_id"`
		PeriodID  *string `json:"period_id"`
	}
	if !decodeJSON(w, r, &body, 64<<10) {
		return
	}
	name, note, date := "", "", ""
	if body.Name != nil {
		name = strings.TrimSpace(*body.Name)
		if name == "" {
			writeErr(w, http.StatusBadRequest, "名称不能为空")
			return
		}
	}
	if body.Note != nil {
		note = *body.Note
	}
	if body.Date != nil {
		date = *body.Date
	}
	if err := s.st.UpdateDeckMeta(id, name, note, date); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if body.ProjectID != nil {
		if err := s.st.SetDeckProject(id, *body.ProjectID); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if body.PeriodID != nil {
		if strings.TrimSpace(*body.PeriodID) == "" {
			if err := s.st.DetachFromPeriod("deck", id); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
		} else if err := s.st.AttachToPeriod("deck", id, *body.PeriodID); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	s.hub.Broadcast("decks")
	s.hub.Broadcast("meetings")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteDeck(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name := s.st.DeckName(id)
	if err := s.st.DeleteDeck(id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.st.AddActivity("deck", name, "删除演示", "Web")
	s.hub.Broadcast("decks")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAddDeckPage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		HTML  string `json:"html"`
		Notes string `json:"notes"`
	}
	if !decodeJSON(w, r, &body, 1<<20) {
		return
	}
	if strings.TrimSpace(body.HTML) == "" {
		writeErr(w, http.StatusBadRequest, "页面内容不能为空")
		return
	}
	if err := s.st.AddDeckPage(id, body.HTML, body.Notes); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.st.AddEvent("deck", s.st.DeckName(id), "新增一页，快照版本 +1", "我", "is-done")
	s.st.AddActivity("deck", s.st.DeckName(id), "新增页面", "Web")
	s.hub.Broadcast("decks")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------- 编辑器

func (s *Server) handleDeckDoc(w http.ResponseWriter, r *http.Request) {
	doc, err := s.st.DeckDoc(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "演示不存在")
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) handleSaveDeckDoc(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var doc model.DeckDoc
	r.Body = http.MaxBytesReader(w, r.Body, 24<<20)
	if err := json.NewDecoder(r.Body).Decode(&doc); err != nil {
		writeErr(w, http.StatusBadRequest, "内容太大或格式不对")
		return
	}
	rev, err := s.st.SaveDeckDoc(id, &doc)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.st.AddEvent("deck", s.st.DeckName(id), "保存编辑，版本 v"+fmt.Sprint(rev), "我", "is-done")
	s.st.AddActivity("deck", s.st.DeckName(id), "保存编辑 → v"+fmt.Sprint(rev), "Web")
	s.hub.Broadcast("decks")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rev": rev})
}

func (s *Server) handleCreateDeckDoc(w http.ResponseWriter, r *http.Request) {
	var body struct {
		model.DeckDoc
		ProjectID string `json:"project_id"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 24<<20)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "内容太大或格式不对")
		return
	}
	doc, err := s.st.CreateDeckDoc(body.ProjectID, &body.DeckDoc)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.st.AddActivity("deck", doc.Name, "新建演示", "Web")
	s.hub.Broadcast("decks")
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) handleSkeletons(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"skeletons": store.Skeletons()})
}

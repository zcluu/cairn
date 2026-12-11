package api

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"researchd/internal/digest"
	"strings"
)

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	b, err := s.st.Bootstrap()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	b.DataDir = s.dataDir
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) handleDigest(w http.ResponseWriter, r *http.Request) {
	b, err := s.st.Bootstrap()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, digest.Build(b, r.URL.Query().Get("range")))
}

func (s *Server) handleDigestMarkdown(w http.ResponseWriter, r *http.Request) {
	b, err := s.st.Bootstrap()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	d := digest.Build(b, r.URL.Query().Get("range"))
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="digest.md"`)
	io.WriteString(w, digest.Markdown(d))
}

func (s *Server) handleActivity(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.Activity(200)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// handleCreateMeeting 手动建一场组会：选日期、时刻和参与课题。
func (s *Server) handleCreateMeeting(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Date     string   `json:"date"`
		Hour     string   `json:"hour"`
		Projects []string `json:"projects"`
	}
	if !decodeJSON(w, r, &body, 8<<10) {
		return
	}
	id, err := s.st.CreateMeeting(body.Date, body.Hour, body.Projects)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.hub.Broadcast("meetings")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

// handleMeetingProjects 给一场组会加/减课题。
func (s *Server) handleMeetingProjects(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Add    []string `json:"add"`
		Remove []string `json:"remove"`
	}
	if !decodeJSON(w, r, &body, 8<<10) {
		return
	}
	for _, pid := range body.Add {
		if err := s.st.EnsureParticipation(id, pid); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	for _, pid := range body.Remove {
		if err := s.st.RemoveParticipation(id, pid); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	s.hub.Broadcast("meetings")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handlePeriodState 手动控制一次组会：upcoming / paused / skipped / archived。
func (s *Server) handlePeriodState(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		State string `json:"state"`
	}
	if !decodeJSON(w, r, &body, 4<<10) {
		return
	}
	valid := map[string]bool{"upcoming": true, "paused": true, "skipped": true, "archived": true}
	if !valid[body.State] {
		writeErr(w, http.StatusBadRequest, "state 只能是 upcoming / paused / skipped / archived")
		return
	}
	if err := s.st.SetPeriodState(id, body.State); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// 这次组会不开了：挂在上面的任务顺延到同课题的下一次
	if body.State == "skipped" || body.State == "paused" {
		if err := s.st.RolloverTasks(id); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.hub.Broadcast("tasks")
	}
	s.hub.Broadcast("meetings")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handlePeriodAttach 把 deck / 任务 / 文件挂到某次组会。
func (s *Server) handlePeriodAttach(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
	}
	if !decodeJSON(w, r, &body, 4<<10) {
		return
	}
	if body.ID == "" {
		writeErr(w, http.StatusBadRequest, "缺少 id")
		return
	}
	if err := s.st.AttachToPeriod(body.Kind, body.ID, id); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.hub.Broadcast("meetings")
	s.hub.Broadcast(body.Kind + "s")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handlePeriodDetach 把一份材料从组会摘下来，保留课题归属。
func (s *Server) handlePeriodDetach(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	id := r.URL.Query().Get("id")
	if kind == "" || id == "" {
		writeErr(w, http.StatusBadRequest, "缺少 kind 或 id")
		return
	}
	if err := s.st.DetachFromPeriod(kind, id); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.hub.Broadcast("meetings")
	s.hub.Broadcast(kind + "s")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteMeeting(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteMeeting(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.hub.Broadcast("meetings")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handlePeriodArchive 把一次组会挂着的材料打成一个 zip。
func (s *Server) handlePeriodArchive(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	files, err := s.st.FilesByPeriod(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if len(files) == 0 {
		writeErr(w, http.StatusNotFound, "这次组会还没有材料")
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="meeting-`+id+`.zip"`)
	zw := zip.NewWriter(w)
	seen := map[string]int{}
	for _, f := range files {
		_, p, err := s.st.FilePath(f.ID)
		if err != nil || p == "" {
			continue
		}
		name := f.Name
		// 同名文件加序号，免得 zip 里互相覆盖
		if seen[name] > 0 {
			ext := filepath.Ext(name)
			name = strings.TrimSuffix(name, ext) + "-" + fmt.Sprint(seen[name]) + ext
		}
		seen[f.Name]++
		fw, err := zw.Create(name)
		if err != nil {
			continue
		}
		fh, err := os.Open(p)
		if err != nil {
			continue
		}
		io.Copy(fw, fh)
		fh.Close()
	}
	zw.Close()
}

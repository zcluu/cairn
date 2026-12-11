package api

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"researchd/internal/auth"
	"researchd/internal/store"
	"strings"
)

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "上传失败："+err.Error())
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "缺少文件")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, 64<<20))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取失败")
		return
	}

	mount := r.FormValue("mount")
	if mount == "" {
		mount = "未分类"
	}
	id, err := s.writeUpload(header.Filename, mount, r.FormValue("source"), r.FormValue("project_id"), data)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.st.AddEvent("file", header.Filename, "上传 "+header.Filename, "我", "")
	s.st.AddActivity("upload", header.Filename, humanBytes(int64(len(data)))+" · 挂到「"+mount+"」", "Web")
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

// writeUpload 落盘 + 入库，网页上传、票据上传和 MCP 共用这一套规则。
func (s *Server) writeUpload(name, mount, source, projectID string, data []byte) (string, error) {
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
	kind := ext
	if kind == "" {
		kind = "bin"
	}
	dst := filepath.Join(s.st.FilesDir, sha+"."+kind)
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		return "", err
	}
	if mount == "" {
		mount = "未分类"
	}
	id, err := s.st.AddFile(fileMeta(name, kind, mount, source), int64(len(data)), sha, dst, "", projectID)
	if err != nil {
		return "", err
	}
	s.hub.Broadcast("files")
	return id, nil
}

// replaceExport 同一个 deck 反复导出时覆盖上一份，避免文件库堆同名文件。
func (s *Server) replaceExport(name string, data []byte) (string, error) {
	old, err := s.st.FindFiles(name, "导出")
	if err != nil {
		return "", err
	}
	id, err := s.saveFile(name, "导出", data)
	if err != nil {
		return "", err
	}
	for _, f := range old {
		_ = s.st.DeleteFile(f.ID)
		if f.Path == "" {
			continue
		}
		if inUse, _ := s.st.PathInUse(f.Path); !inUse {
			_ = os.Remove(f.Path)
		}
	}
	s.hub.Broadcast("files")
	return id, nil
}

func (s *Server) handleDeleteFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name, path, err := s.st.FilePath(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "文件不存在")
		return
	}
	if err := s.st.DeleteFile(id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if path != "" {
		if inUse, _ := s.st.PathInUse(path); !inUse {
			_ = os.Remove(path)
		}
	}
	s.st.AddActivity("upload", name, "删除文件", "Web")
	s.hub.Broadcast("files")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleUploadTicket 签一张 10 分钟有效的上传票据：模型只把 curl 交给用户，
// 文件字节不经过模型，大文件也不怕。
func (s *Server) handleUploadTicket(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name  string `json:"name"`
		Mount string `json:"mount"`
	}
	if !decodeJSON(w, r, &body, 4096) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		writeErr(w, http.StatusBadRequest, "name 必填")
		return
	}
	mount := strings.TrimSpace(body.Mount)
	if mount == "" {
		mount = "未分类"
	}
	ticket, exp := s.auth.SignTicket(name, mount, auth.TicketTTL)
	base := requestBase(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"url":        base + "/api/upload?ticket=" + ticket,
		"expires_at": exp.In(store.CST).Format("2006-01-02 15:04"),
		"expires_in": int(auth.TicketTTL.Seconds()),
	})
}

// handleTicketUpload 接收票据对应的 PUT，原始字节直接落盘。
func (s *Server) handleTicketUpload(w http.ResponseWriter, r *http.Request) {
	name, mount, err := s.auth.VerifyTicket(r.URL.Query().Get("ticket"))
	if err != nil {
		writeErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取失败")
		return
	}
	if len(data) == 0 {
		writeErr(w, http.StatusBadRequest, "请求体为空")
		return
	}
	id, err := s.writeUpload(name, mount, "MCP", "", data)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.st.AddEvent("file", name, "上传 "+name, "MCP", "")
	s.st.AddActivity("upload", name, humanBytes(int64(len(data)))+" · 挂到「"+mount+"」", "MCP")
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "url": "/api/files/" + id})
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name, p, err := s.st.FilePath(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if r.URL.Query().Get("dl") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	}
	http.ServeFile(w, r, p)
}

// 桌面壳每秒轮询这个：只要一个灯色和一行字

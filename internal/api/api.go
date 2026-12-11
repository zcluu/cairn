package api

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"time"

	"researchd/internal/auth"
	"researchd/internal/model"
	"researchd/internal/notify"
	"researchd/internal/store"
)

type Server struct {
	st       *store.Store
	auth     *auth.Auth
	notifier *notify.Notifier
	hub      *Hub
	web      fs.FS
	dataDir  string
	assetVer string // 每次启动换一个，用来给 css/js 打破缓存
}

func New(st *store.Store, a *auth.Auth, n *notify.Notifier, web fs.FS, dataDir string) *Server {
	return &Server{
		st: st, auth: a, notifier: n, hub: NewHub(), web: web, dataDir: dataDir,
		assetVer: strconv.FormatInt(time.Now().Unix(), 36),
	}
}

// Handler 组装所有路由。静态资源走 embed，接口走 /api。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// 鉴权
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.handleLogout)

	// 读
	mux.HandleFunc("GET /api/bootstrap", s.handleBootstrap)
	mux.HandleFunc("GET /api/digest", s.handleDigest)
	mux.HandleFunc("GET /api/digest.md", s.handleDigestMarkdown)
	mux.HandleFunc("GET /api/activity", s.handleActivity)
	mux.HandleFunc("GET /api/events/stream", s.handleStream)

	// 人工日志（独立于 events，可挂组会）
	mux.HandleFunc("GET /api/notes", s.handleNotes)
	mux.HandleFunc("POST /api/notes", s.handleCreateNote)
	mux.HandleFunc("PUT /api/notes/{id}", s.handleUpdateNote)
	mux.HandleFunc("DELETE /api/notes/{id}", s.handleDeleteNote)

	// 写
	mux.HandleFunc("POST /api/tasks", s.handleCreateTask)
	mux.HandleFunc("POST /api/tasks/{id}/toggle", s.handleToggleTask)
	mux.HandleFunc("PUT /api/tasks/{id}", s.handleUpdateTask)
	mux.HandleFunc("DELETE /api/tasks/{id}", s.handleDeleteTask)
	mux.HandleFunc("POST /api/projects", s.handleCreateProject)
	mux.HandleFunc("PUT /api/projects/{id}", s.handleUpdateProject)
	mux.HandleFunc("DELETE /api/projects/{id}", s.handleDeleteProject)
	mux.HandleFunc("POST /api/decks", s.handleCreateDeck)
	mux.HandleFunc("PUT /api/decks/{id}", s.handleUpdateDeck)
	mux.HandleFunc("DELETE /api/decks/{id}", s.handleDeleteDeck)
	mux.HandleFunc("PUT /api/decks/{id}/project", s.handleDeckProject)
	mux.HandleFunc("POST /api/decks/{id}/pages", s.handleAddDeckPage)

	// 编辑器：整份文档读写 + 版本对比 + 骨架
	mux.HandleFunc("GET /api/decks/{id}/doc", s.handleDeckDoc)
	mux.HandleFunc("PUT /api/decks/{id}/doc", s.handleSaveDeckDoc)
	mux.HandleFunc("POST /api/decks/doc", s.handleCreateDeckDoc)
	// 分享：生成 / 查看 / 关闭；公开读放在 /api/share 下，不走主令牌
	mux.HandleFunc("GET /api/decks/{id}/share", s.handleDeckShareInfo)
	mux.HandleFunc("POST /api/decks/{id}/share", s.handleCreateDeckShare)
	mux.HandleFunc("DELETE /api/decks/{id}/share", s.handleDeleteDeckShare)
	mux.HandleFunc("GET /api/share/{id}/doc", s.handleShareDoc)
	mux.HandleFunc("GET /api/deck-skeletons", s.handleSkeletons)
	mux.HandleFunc("POST /api/files", s.handleUpload)
	mux.HandleFunc("PUT /api/files/{id}/project", s.handleFileProject)
	mux.HandleFunc("GET /api/files/{id}", s.handleDownload)
	mux.HandleFunc("DELETE /api/files/{id}", s.handleDeleteFile)
	mux.HandleFunc("POST /api/agent/hook", s.handleAgentHook)
	mux.HandleFunc("POST /api/remote", s.handleRemote)
	mux.HandleFunc("GET /api/remote", s.handleGetRemote)
	mux.HandleFunc("GET /api/agent/live", s.handleAgentLive)
	mux.HandleFunc("GET /api/agent/alerts", s.handleAgentAlerts)
	mux.HandleFunc("POST /api/notify/rules/{id}/toggle", s.handleToggleRule)
	mux.HandleFunc("POST /api/notify/test", s.handleNotifyTest)
	mux.HandleFunc("POST /api/settings", s.handleSaveSettings)
	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("POST /api/token/rotate", s.handleTokenRotate)
	mux.HandleFunc("POST /api/upload/ticket", s.handleUploadTicket)
	mux.HandleFunc("PUT /api/upload", s.handleTicketUpload)
	mux.HandleFunc("GET /api/meetings/{id}/archive", s.handlePeriodArchive)
	mux.HandleFunc("POST /api/meetings", s.handleCreateMeeting)
	mux.HandleFunc("POST /api/meetings/{id}/projects", s.handleMeetingProjects)
	mux.HandleFunc("POST /api/meetings/{id}/state", s.handlePeriodState)
	mux.HandleFunc("POST /api/meetings/{id}/attach", s.handlePeriodAttach)
	mux.HandleFunc("DELETE /api/meetings/{id}/attach", s.handlePeriodDetach)
	mux.HandleFunc("DELETE /api/meetings/{id}", s.handleDeleteMeeting)

	// 钩子安装器（公开下载，脚本里没有密钥）
	mux.HandleFunc("GET /install.sh", s.handleAsset)
	mux.HandleFunc("GET /install.ps1", s.handleAsset)
	mux.HandleFunc("GET /uninstall.ps1", s.handleAsset)
	mux.HandleFunc("GET /uninstall-hooks.sh", s.handleAsset)
	mux.HandleFunc("GET /rd_hook.py", s.handleAsset)
	mux.HandleFunc("GET /cairn_mcp.py", s.handleAsset)
	mux.HandleFunc("GET /cairn_key.py", s.handleAsset)
	mux.HandleFunc("GET /assets/idle-quotes.txt", s.handleIdleQuotes)

	// MCP：一个 server 管所有工具
	mux.HandleFunc("POST /mcp", s.handleMCP)

	// 静态页面
	mux.HandleFunc("/", s.handleStatic)

	return withCORS(s.auth.Middleware(mux))
}

// ---------------------------------------------------------------- 静态资源

// 下载安装脚本：纯文本，不缓存，方便改完立刻生效

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// decodeJSON 统一处理请求体解码：超过 limit 或格式不对就返回 400。
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, limit)).Decode(dst); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return false
	}
	return true
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func fileMeta(name, kind, mount, source string) model.File {
	return model.File{Name: name, Kind: kind, Mount: mount, From: source}
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

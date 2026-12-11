package api

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"researchd/internal/assets"
	"researchd/internal/auth"
	"researchd/internal/digest"
	"researchd/internal/model"
	"researchd/internal/notify"
	"researchd/internal/store"
)

var reAssetRef = regexp.MustCompile(`\.(css|js)"`)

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
	mux.HandleFunc("POST /api/projects", s.handleCreateProject)
	mux.HandleFunc("POST /api/decks", s.handleCreateDeck)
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
	mux.HandleFunc("GET /api/files/{id}", s.handleDownload)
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
	mux.HandleFunc("POST /api/meetings/{id}/state", s.handlePeriodState)
	mux.HandleFunc("POST /api/meetings/{id}/attach", s.handlePeriodAttach)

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
func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	data, ok := assets.Get(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	// 脚本里的服务地址按请求来源填，仓库里不写死任何域名
	if bytes.Contains(data, []byte(baseMarker)) {
		data = bytes.ReplaceAll(data, []byte(baseMarker), []byte(requestBase(r)))
	}
	switch {
	case strings.HasSuffix(name, ".ps1"):
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	case strings.HasSuffix(name, ".py"):
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	default:
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	}
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (s *Server) handleIdleQuotes(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "no-store")
	data, err := os.ReadFile(filepath.Join(s.dataDir, "idle-quotes.txt"))
	if err != nil {
		if os.IsNotExist(err) {
			http.NotFound(w, r)
		} else {
			http.Error(w, "quotes unavailable", http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

// 安装脚本里的占位符，服务时替换成请求实际使用的主机。
const baseMarker = "__CAIRN_BASE__"

func requestBase(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if p := r.Header.Get("X-Forwarded-Proto"); p != "" {
		scheme = p
	}
	return scheme + "://" + r.Host
}

func isScriptPath(p string) bool {
	return strings.HasSuffix(p, ".sh") || strings.HasSuffix(p, ".ps1") || strings.HasSuffix(p, ".py")
}

var notFoundScript = strings.Join([]string{
	"没有这个文件: %s",
	"",
	"可用的下载:",
	"  /install-hooks.sh     Linux / macOS 安装",
	"  /install-hooks.ps1    Windows 安装",
	"  /uninstall-hooks.sh   Linux / macOS 卸载",
	"  /uninstall.ps1        Windows 卸载（支持 irm | iex）",
	"  /rd_hook.py           钩子客户端本体",
	"  /cairn_mcp.py         MCP 桥（读 ~/.cairn/hook.json 里的令牌）",
	"  /cairn_key.py         令牌 MCP（检查 / 写入 / 轮换）",
	"",
}, "\n")

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	// 分享页不进搜索引擎，也不把带密钥的地址带给外链
	if strings.HasPrefix(r.URL.Path, "/share/") {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("Referrer-Policy", "no-referrer")
	}
	// 脚本类路径先交给 handleAsset（这样别名不用单独注册路由）；
	// 它也没有的话说明名字写错了，回 404 加清单，绝不能掉到首页去。
	if isScriptPath(r.URL.Path) {
		if _, ok := assets.Get(strings.TrimPrefix(r.URL.Path, "/")); ok {
			s.handleAsset(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprintf(w, notFoundScript, r.URL.Path)
		return
	}

	// 页面一律走无扩展名的干净路由，老链接 301 过来
	if strings.HasSuffix(r.URL.Path, ".html") {
		to := strings.TrimSuffix(r.URL.Path, ".html")
		if to == "/index" {
			to = "/"
		}
		if r.URL.RawQuery != "" {
			to += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, to, http.StatusMovedPermanently)
		return
	}

	p := strings.TrimPrefix(r.URL.Path, "/")
	if p == "" {
		p = "index.html"
	}
	// 分享链接是 /share/<deck>，一个页面接管，密钥在页面里再校验
	if strings.HasPrefix(p, "share/") {
		if strings.Trim(strings.TrimPrefix(p, "share/"), "/") == "" {
			http.NotFound(w, r)
			return
		}
		p = "share.html"
	}
	if p == "login" {
		p = "login.html"
	}
	if !strings.Contains(path.Base(p), ".") {
		p += ".html"
	}

	f, err := s.web.Open(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil || stat.IsDir() {
		http.NotFound(w, r)
		return
	}

	data, err := fs.ReadFile(s.web, p)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	// 静态资源按扩展名给 Content-Type，页面不缓存，资源短缓存
	// 页面里引用的 css/js 统一带上 ?v=<启动时间>，
	// 这样重启后客户端一定会重新拉，Cloudflare 的边缘缓存也绕得过去。
	if strings.HasSuffix(p, ".html") {
		data = reAssetRef.ReplaceAll(data, []byte(`.$1?v=`+s.assetVer+`"`))
	}

	switch filepath.Ext(p) {
	case ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case ".js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case ".svg":
		w.Header().Set("Content-Type", "image/svg+xml")
	case ".png":
		w.Header().Set("Content-Type", "image/png")
	}
	if strings.HasSuffix(p, ".html") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}

	http.ServeContent(w, r, p, stat.ModTime(), bytes.NewReader(data))
}

// ---------------------------------------------------------------- 登录

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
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
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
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
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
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

func (s *Server) handleCreateDeck(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PID  string `json:"pid"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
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

func (s *Server) handleAddDeckPage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		HTML  string `json:"html"`
		Notes string `json:"notes"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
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
	id, err := s.writeUpload(header.Filename, mount, r.FormValue("source"), data)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.st.AddEvent("file", header.Filename, "上传 "+header.Filename, "我", "")
	s.st.AddActivity("upload", header.Filename, humanBytes(int64(len(data)))+" · 挂到「"+mount+"」", "Web")
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

// writeUpload 落盘 + 入库，网页上传、票据上传和 MCP 共用这一套规则。
func (s *Server) writeUpload(name, mount, source string, data []byte) (string, error) {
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
	id, err := s.st.AddFile(fileMeta(name, kind, mount, source), int64(len(data)), sha, dst, "")
	if err != nil {
		return "", err
	}
	s.hub.Broadcast("files")
	return id, nil
}

// handleUploadTicket 签一张 10 分钟有效的上传票据：模型只把 curl 交给用户，
// 文件字节不经过模型，大文件也不怕。
func (s *Server) handleUploadTicket(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name  string `json:"name"`
		Mount string `json:"mount"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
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
	id, err := s.writeUpload(name, mount, "MCP", data)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.st.AddEvent("file", name, "上传 "+name, "MCP", "")
	s.st.AddActivity("upload", name, humanBytes(int64(len(data)))+" · 挂到「"+mount+"」", "MCP")
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "url": "/api/files/" + id})
}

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
func (s *Server) handlePeriodState(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		State string `json:"state"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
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
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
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
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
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
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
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
		Title    string `json:"title"`
		Content  string `json:"content"`
		PeriodID string `json:"period_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if strings.TrimSpace(body.Content) == "" {
		writeErr(w, http.StatusBadRequest, "日志内容不能为空")
		return
	}
	id, err := s.st.AddNote(body.PeriodID, body.Title, body.Content)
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
		Title    string `json:"title"`
		Content  string `json:"content"`
		PeriodID string `json:"period_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := s.st.UpdateNote(id, body.PeriodID, body.Title, body.Content); err != nil {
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
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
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

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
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

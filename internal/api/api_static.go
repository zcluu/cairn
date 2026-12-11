package api

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"researchd/internal/assets"
	"strings"
)

var reAssetRef = regexp.MustCompile(`\.(css|js)"`)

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

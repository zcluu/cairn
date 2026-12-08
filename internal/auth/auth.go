// Package auth 实现单令牌鉴权：网页用 Cookie，脚本用 Bearer，手机端用 ?key=。
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"

	"researchd/internal/store"
)

const CookieName = "rd_token"

type Auth struct {
	token string
}

func New(st *store.Store) (*Auth, string, error) {
	token := st.Setting("token", "")
	generated := false
	if token == "" {
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return nil, "", err
		}
		token = hex.EncodeToString(b)
		if err := st.SetSetting("token", token); err != nil {
			return nil, "", err
		}
		generated = true
	}
	a := &Auth{token: token}
	if generated {
		return a, token, nil
	}
	return a, "", nil
}

func (a *Auth) Token() string { return a.token }

func (a *Auth) valid(v string) bool {
	return v != "" && subtle.ConstantTimeCompare([]byte(v), []byte(a.token)) == 1
}

// Check 从 Cookie / Bearer / 查询参数里取出令牌并校验。
func (a *Auth) Check(r *http.Request) bool {
	if c, err := r.Cookie(CookieName); err == nil && a.valid(c.Value) {
		return true
	}
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		if a.valid(strings.TrimPrefix(h, "Bearer ")) {
			return true
		}
	}
	if k := r.URL.Query().Get("key"); a.valid(k) {
		return true
	}
	return false
}

func (a *Auth) SetCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    a.token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		MaxAge:   30 * 24 * 3600,
	})
}

func (a *Auth) ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
	})
}

// Middleware 对页面请求跳登录，对 API 请求返回 401。
// 脚本类路径（.sh/.ps1/.py）不参与登录跳转：写错名字应该收到 404，
// 而不是被重定向到登录页 —— 用 iwr/curl 拉脚本时看到一坨 HTML 最误导人。
func isScriptPath(p string) bool {
	return strings.HasSuffix(p, ".sh") || strings.HasSuffix(p, ".ps1") || strings.HasSuffix(p, ".py")
}

func (a *Auth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.Check(r) {
			// 用 ?key= 进来的一次性链接，顺手种下 Cookie，后续接口才带得上
			if r.URL.Query().Get("key") != "" {
				a.SetCookie(w, r)
			}
			next.ServeHTTP(w, r)
			return
		}
		// 登录接口与登录页必须放行，否则没法拿到令牌
		if r.URL.Path == "/api/login" || r.URL.Path == "/login" || r.URL.Path == "/login.html" {
			next.ServeHTTP(w, r)
			return
		}
		// 本机 agent 上报状态不该逼人配令牌：这个接口只写「谁在跑什么状态」，
		// 不读数据、不改数据，最坏情况是有人往托盘塞一条假会话。
		if r.Method == http.MethodPost && r.URL.Path == "/api/agent/hook" {
			next.ServeHTTP(w, r)
			return
		}
		// 钩子安装脚本要能用 curl / iwr 直接下载，里面不含任何密钥
		if isScriptPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		// 静态资源里没有数据，登录页也得能加载样式和脚本，否则页面是裸的
		if strings.HasPrefix(r.URL.Path, "/assets/") || r.URL.Path == "/favicon.ico" {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/mcp" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})
}

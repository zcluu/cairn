// Package auth 实现单令牌鉴权：网页用 Cookie，脚本用 Bearer，手机端用 ?key=。
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"researchd/internal/store"
)

const CookieName = "rd_token"

// TicketTTL 是上传票据的有效期：够模型把一条 curl 交给用户，又不至于留太久。
const TicketTTL = 10 * time.Minute

type Auth struct {
	mu    sync.RWMutex
	token string
	st    *store.Store
}

func New(st *store.Store) (*Auth, string, error) {
	token := st.Setting("token", "")
	generated := false
	if token == "" {
		var err error
		token, err = newToken()
		if err != nil {
			return nil, "", err
		}
		if err := st.SetSetting("token", token); err != nil {
			return nil, "", err
		}
		generated = true
	}
	a := &Auth{token: token, st: st}
	if generated {
		return a, token, nil
	}
	return a, "", nil
}

func newToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (a *Auth) Token() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.token
}

// Rotate 换一个新令牌。旧的立刻失效：浏览器要重新登录，桌面端要重新填。
func (a *Auth) Rotate() (string, error) {
	token, err := newToken()
	if err != nil {
		return "", err
	}
	if err := a.st.SetSetting("token", token); err != nil {
		return "", err
	}
	a.mu.Lock()
	a.token = token
	a.mu.Unlock()
	return token, nil
}

func (a *Auth) valid(v string) bool {
	return v != "" && subtle.ConstantTimeCompare([]byte(v), []byte(a.Token())) == 1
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
		Value:    a.Token(),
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

// ---------------------------------------------------------------- 上传票据
//
// 给 MCP 用：模型只拿到一条 curl，文件字节不经过模型。
// 票据里写明文件名和分类，签名用当前令牌，换令牌即作废。

type ticket struct {
	Name  string `json:"n"`
	Mount string `json:"m"`
	Exp   int64  `json:"e"`
}

func (a *Auth) sign(payload []byte) string {
	m := hmac.New(sha256.New, []byte(a.Token()))
	m.Write(payload)
	return hex.EncodeToString(m.Sum(nil))
}

// SignTicket 签一张上传票据，返回票据和到期时间。
func (a *Auth) SignTicket(name, mount string, ttl time.Duration) (string, time.Time) {
	exp := time.Now().Add(ttl)
	raw, _ := json.Marshal(ticket{Name: name, Mount: mount, Exp: exp.Unix()})
	body := base64.RawURLEncoding.EncodeToString(raw)
	return body + "." + a.sign(raw), exp
}

// VerifyTicket 校验票据，过期或签名不对都算失败。
func (a *Auth) VerifyTicket(v string) (name, mount string, err error) {
	body, sig, ok := strings.Cut(v, ".")
	if !ok {
		return "", "", errBadTicket
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return "", "", errBadTicket
	}
	if subtle.ConstantTimeCompare([]byte(sig), []byte(a.sign(raw))) != 1 {
		return "", "", errBadTicket
	}
	var t ticket
	if err := json.Unmarshal(raw, &t); err != nil {
		return "", "", errBadTicket
	}
	if time.Now().Unix() > t.Exp {
		return "", "", errTicketExpired
	}
	return t.Name, t.Mount, nil
}

type ticketError string

func (e ticketError) Error() string { return string(e) }

const (
	errBadTicket     = ticketError("票据无效")
	errTicketExpired = ticketError("票据已过期，重新生成一条")
)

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
		// 分享页与分享读接口用六位密钥自行鉴权：不能要求主令牌，
		// 也不能因为带了 ?key= 就被当成主令牌而跳登录。
		if strings.HasPrefix(r.URL.Path, "/share/") || strings.HasPrefix(r.URL.Path, "/api/share/") {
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
		// 上传票据自带签名，校验在 handler 里做
		if r.Method == http.MethodPut && r.URL.Path == "/api/upload" && r.URL.Query().Get("ticket") != "" {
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

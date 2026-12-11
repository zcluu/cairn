package api

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"researchd/internal/model"
	"researchd/internal/store"
)

const (
	shareMaxTTL   = 365 * 24 * time.Hour
	shareMaxFails = 8
	shareFailTTL  = 10 * time.Minute
)

type shareInfo struct {
	Active    bool   `json:"active"`
	Key       string `json:"key,omitempty"`
	ExpiresAt string `json:"expires_at,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
	Expired   bool   `json:"expired"`
	Base      string `json:"base"`
	Path      string `json:"path"`
}

type shareDoc struct {
	Name   string      `json:"name"`
	Styles string      `json:"styles"`
	Pages  []sharePage `json:"pages"`
}

type sharePage struct {
	Ord  int    `json:"ord"`
	HTML string `json:"html"`
}

var reDataNotes = regexp.MustCompile(`(?is)\sdata-notes\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)

// 讲稿同时存在 notes 列和 section 的 data-notes 属性里；分享只给放映，
// 两处都要拿掉，否则源码里仍能读到演讲者备注。
func stripShareNotes(html string) string {
	end := strings.Index(html, ">")
	if end < 0 {
		return html
	}
	return reDataNotes.ReplaceAllString(html[:end], "") + html[end:]
}

// 六位密钥很轻，试错成本必须自己加上：同一个 deck + IP 十分钟内错 8 次就停。
var shareGuard = struct {
	sync.Mutex
	m map[string]*shareTry
}{m: map[string]*shareTry{}}

type shareTry struct {
	n     int
	reset time.Time
}

func (s *Server) shareInfo(r *http.Request, deckID string, sh *model.DeckShare) shareInfo {
	base := strings.TrimRight(strings.TrimSpace(s.st.Setting("public_url", "")), "/")
	if base == "" {
		base = strings.TrimRight(requestBase(r), "/")
	}
	out := shareInfo{Active: sh != nil, Base: base, Path: "/share/" + deckID}
	if sh != nil {
		out.Key = sh.Key
		out.ExpiresAt = sh.ExpiresAt
		out.CreatedAt = sh.CreatedAt
		out.Expired = sh.Expired
	}
	return out
}

func (s *Server) handleDeckShareInfo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.st.DeckDoc(id); err != nil {
		writeErr(w, http.StatusNotFound, "演示不存在")
		return
	}
	sh, err := s.st.DeckShare(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.shareInfo(r, id, sh))
}

func (s *Server) handleCreateDeckShare(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.st.DeckDoc(id); err != nil {
		writeErr(w, http.StatusNotFound, "演示不存在")
		return
	}
	var body struct {
		TTL int `json:"ttl"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil && err != io.EOF {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if body.TTL < 0 || body.TTL > int(shareMaxTTL/time.Second) {
		writeErr(w, http.StatusBadRequest, "有效期最多一年")
		return
	}
	ttl := time.Duration(body.TTL) * time.Second
	sh, err := s.st.CreateDeckShare(id, ttl)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.st.AddActivity("deck", s.st.DeckName(id), "生成分享密钥", "Web")
	writeJSON(w, http.StatusOK, s.shareInfo(r, id, sh))
}

func (s *Server) handleDeleteDeckShare(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.st.DeckDoc(id); err != nil {
		writeErr(w, http.StatusNotFound, "演示不存在")
		return
	}
	if err := s.st.DeleteDeckShare(id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.st.AddActivity("deck", s.st.DeckName(id), "关闭分享链接", "Web")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleShareDoc 是唯一一个不要求主令牌的读接口：拿对六位密钥就能看放映页。
// 只返回未隐藏的页，也不返回讲稿——分享出去的是放映，不是演讲者的备注。
func (s *Server) handleShareDoc(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("Referrer-Policy", "no-referrer")

	id := r.PathValue("id")
	sh, err := s.st.DeckShare(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if sh == nil {
		writeErr(w, http.StatusNotFound, "分享不存在或已关闭")
		return
	}
	if store.ShareExpired(sh.ExpiresAt) {
		writeErr(w, http.StatusGone, "分享已过期")
		return
	}

	key := strings.TrimSpace(r.URL.Query().Get("key"))
	if key == "" {
		writeErr(w, http.StatusUnauthorized, "请输入分享密钥")
		return
	}
	ip := shareClientIP(r)
	if !shareAllowed(id, ip) {
		w.Header().Set("Retry-After", "600")
		writeErr(w, http.StatusTooManyRequests, "尝试次数过多，请稍后再试")
		return
	}
	if subtle.ConstantTimeCompare([]byte(key), []byte(sh.Key)) != 1 {
		shareFailed(id, ip)
		writeErr(w, http.StatusUnauthorized, "分享密钥不对")
		return
	}
	sharePassed(id, ip)

	doc, err := s.st.DeckDoc(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "演示不存在")
		return
	}
	out := shareDoc{Name: doc.Name, Styles: doc.Styles, Pages: []sharePage{}}
	for _, p := range doc.Pages {
		if store.DeckPageHidden(p.HTML) {
			continue
		}
		out.Pages = append(out.Pages, sharePage{Ord: len(out.Pages) + 1, HTML: stripShareNotes(p.HTML)})
	}
	writeJSON(w, http.StatusOK, out)
}

func shareClientIP(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); v != "" {
		return v
	}
	if v := r.Header.Get("X-Forwarded-For"); v != "" {
		if i := strings.IndexByte(v, ','); i >= 0 {
			v = v[:i]
		}
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

func shareTryKey(deckID, ip string) string { return deckID + "|" + ip }

func shareAllowed(deckID, ip string) bool {
	shareGuard.Lock()
	defer shareGuard.Unlock()
	a := shareGuard.m[shareTryKey(deckID, ip)]
	if a == nil {
		return true
	}
	if time.Now().After(a.reset) {
		delete(shareGuard.m, shareTryKey(deckID, ip))
		return true
	}
	return a.n < shareMaxFails
}

func shareFailed(deckID, ip string) {
	shareGuard.Lock()
	defer shareGuard.Unlock()
	k := shareTryKey(deckID, ip)
	a := shareGuard.m[k]
	if a == nil || time.Now().After(a.reset) {
		a = &shareTry{reset: time.Now().Add(shareFailTTL)}
		shareGuard.m[k] = a
	}
	a.n++
	if len(shareGuard.m) > 4096 {
		now := time.Now()
		for key, v := range shareGuard.m {
			if now.After(v.reset) {
				delete(shareGuard.m, key)
			}
		}
	}
}

func sharePassed(deckID, ip string) {
	shareGuard.Lock()
	delete(shareGuard.m, shareTryKey(deckID, ip))
	shareGuard.Unlock()
}

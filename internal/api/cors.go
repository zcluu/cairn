package api

import (
	"net/http"
	"net/url"
)

// 桌面壳的页面来自 tauri:// 协议，调远程接口属于跨源请求。
// 只放行壳自己的源，不用 *；壳里走 Bearer 令牌，所以不需要带 Cookie。
func isDesktopOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "tauri":
		return u.Host == "localhost"
	case "http", "https":
		return u.Hostname() == "tauri.localhost"
	}
	return false
}

// withCORS 给跨源请求补头，并直接应答预检。
// 必须包在鉴权外层：预检请求不带令牌，401 也要能读到 CORS 头。
func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" && isDesktopOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

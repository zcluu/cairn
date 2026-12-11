package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newShareTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	s, st := newMCPTestServer(t)

	now := time.Now().Format(time.RFC3339)
	if _, err := st.DB.Exec(`INSERT INTO decks(id,project_id,name,pages,rev,created_at,updated_at)
		VALUES('d_share','','分享测试',2,1,?,?)`, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO deck_pages(deck_id,ord,html,notes) VALUES
		('d_share',1,'<section class="slide" data-notes="秘密讲稿"><h1>公开页</h1></section>','只给演讲者'),
		('d_share',2,'<section class="slide" data-hidden="1"><h1>隐藏页</h1></section>','')`); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return s, srv.URL
}

func shareRequest(t *testing.T, client *http.Client, method, url, body, token string) (int, map[string]any, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var v map[string]any
	_ = json.Unmarshal(raw, &v)
	return resp.StatusCode, v, string(raw)
}

// 分享页不需要主令牌，密钥就是它的鉴权；页面本身要能直接打开。
func TestSharePageNeedsNoLogin(t *testing.T) {
	_, base := newShareTestServer(t)
	client := &http.Client{Timeout: 5 * time.Second}

	code, _, raw := shareRequest(t, client, http.MethodGet, base+"/share/d_share", "", "")
	if code != http.StatusOK {
		t.Fatalf("share page should be public: %d", code)
	}
	if !strings.Contains(raw, "输入分享密钥") {
		t.Fatalf("share page missing key gate: %s", raw)
	}

	// 带密钥的链接同样要能打开页面，密钥由页面里的脚本再校验
	code, _, _ = shareRequest(t, client, http.MethodGet, base+"/share/d_share?key=123456", "", "")
	if code != http.StatusOK {
		t.Fatalf("share page with key should load: %d", code)
	}
}

func TestDeckShareLifecycle(t *testing.T) {
	s, base := newShareTestServer(t)
	client := &http.Client{Timeout: 5 * time.Second}
	token := s.auth.Token()

	// 生成：六位数字 + 24 小时有效期
	code, info, raw := shareRequest(t, client, http.MethodPost,
		base+"/api/decks/d_share/share", `{"ttl":86400}`, token)
	if code != http.StatusOK || info["active"] != true {
		t.Fatalf("create share: %d %s", code, raw)
	}
	key, _ := info["key"].(string)
	if len(key) != 6 || strings.Trim(key, "0123456789") != "" {
		t.Fatalf("share key should be six digits: %q", key)
	}
	if info["expires_at"] == "" || info["path"] != "/share/d_share" {
		t.Fatalf("share info incomplete: %v", info)
	}

	// 不带密钥 / 密钥错误都不能读
	if code, _, _ := shareRequest(t, client, http.MethodGet,
		base+"/api/share/d_share/doc", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("doc without key should be 401, got %d", code)
	}
	if code, _, _ := shareRequest(t, client, http.MethodGet,
		base+"/api/share/d_share/doc?key=000000", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("wrong key should be 401, got %d", code)
	}

	// 正确密钥：隐藏页和讲稿都不能出现在分享里
	code, doc, raw := shareRequest(t, client, http.MethodGet,
		base+"/api/share/d_share/doc?key="+key, "", "")
	if code != http.StatusOK {
		t.Fatalf("doc with key: %d %s", code, raw)
	}
	if strings.Contains(raw, "隐藏页") {
		t.Fatal("hidden page leaked into share")
	}
	if strings.Contains(raw, "只给演讲者") {
		t.Fatal("speaker notes leaked into share")
	}
	if strings.Contains(raw, "秘密讲稿") {
		t.Fatal("data-notes attribute leaked into share")
	}
	pages, _ := doc["pages"].([]any)
	if len(pages) != 1 {
		t.Fatalf("share should expose one visible page, got %d", len(pages))
	}

	// 重新生成：旧密钥立刻失效
	code, info2, raw := shareRequest(t, client, http.MethodPost,
		base+"/api/decks/d_share/share", `{"ttl":0}`, token)
	if code != http.StatusOK {
		t.Fatalf("regenerate: %d %s", code, raw)
	}
	newKey, _ := info2["key"].(string)
	if newKey == "" || info2["expires_at"] != nil {
		t.Fatalf("permanent share should have no expiry: %v", info2)
	}
	if code, _, _ := shareRequest(t, client, http.MethodGet,
		base+"/api/share/d_share/doc?key="+key, "", ""); code != http.StatusUnauthorized {
		t.Fatalf("old key should stop working, got %d", code)
	}

	// 关闭分享
	if code, _, raw := shareRequest(t, client, http.MethodDelete,
		base+"/api/decks/d_share/share", "", token); code != http.StatusOK {
		t.Fatalf("delete share: %d %s", code, raw)
	}
	if code, _, _ := shareRequest(t, client, http.MethodGet,
		base+"/api/share/d_share/doc?key="+newKey, "", ""); code != http.StatusNotFound {
		t.Fatalf("revoked share should be 404, got %d", code)
	}
}

func TestShareExpired(t *testing.T) {
	s, base := newShareTestServer(t)
	client := &http.Client{Timeout: 5 * time.Second}
	token := s.auth.Token()

	_, info, _ := shareRequest(t, client, http.MethodPost,
		base+"/api/decks/d_share/share", `{"ttl":3600}`, token)
	key, _ := info["key"].(string)

	if _, err := s.st.DB.Exec(`UPDATE deck_shares SET expires_at=? WHERE deck_id='d_share'`,
		time.Now().Add(-time.Hour).Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}

	code, _, raw := shareRequest(t, client, http.MethodGet,
		base+"/api/share/d_share/doc?key="+key, "", "")
	if code != http.StatusGone || !strings.Contains(raw, "过期") {
		t.Fatalf("expired share should be 410: %d %s", code, raw)
	}

	// 管理端仍能看到这条分享，并知道它已经过期
	_, got, _ := shareRequest(t, client, http.MethodGet, base+"/api/decks/d_share/share", "", token)
	if got["active"] != true || got["expired"] != true {
		t.Fatalf("owner should see expired share: %v", got)
	}
}

func TestShareKeyRateLimit(t *testing.T) {
	s, base := newShareTestServer(t)
	client := &http.Client{Timeout: 5 * time.Second}
	token := s.auth.Token()

	_, info, _ := shareRequest(t, client, http.MethodPost,
		base+"/api/decks/d_share/share", `{"ttl":0}`, token)
	key, _ := info["key"].(string)
	sharePassed("d_share", "127.0.0.1")

	for i := 0; i < shareMaxFails; i++ {
		if code, _, _ := shareRequest(t, client, http.MethodGet,
			base+"/api/share/d_share/doc?key=999999", "", ""); code != http.StatusUnauthorized {
			t.Fatalf("attempt %d should be 401, got %d", i+1, code)
		}
	}
	if code, _, _ := shareRequest(t, client, http.MethodGet,
		base+"/api/share/d_share/doc?key=999999", "", ""); code != http.StatusTooManyRequests {
		t.Fatalf("should throttle after %d failures, got %d", shareMaxFails, code)
	}
	// 锁定期间连正确密钥也不放行
	if code, _, _ := shareRequest(t, client, http.MethodGet,
		base+"/api/share/d_share/doc?key="+key, "", ""); code != http.StatusTooManyRequests {
		t.Fatalf("correct key should also be throttled, got %d", code)
	}
	sharePassed("d_share", "127.0.0.1")
}

func TestShareTTLValidation(t *testing.T) {
	s, base := newShareTestServer(t)
	client := &http.Client{Timeout: 5 * time.Second}
	token := s.auth.Token()

	if code, _, _ := shareRequest(t, client, http.MethodPost,
		base+"/api/decks/d_share/share", `{"ttl":-1}`, token); code != http.StatusBadRequest {
		t.Fatalf("negative ttl should be rejected, got %d", code)
	}
	if code, _, _ := shareRequest(t, client, http.MethodPost,
		base+"/api/decks/d_share/share", `{"ttl":999999999}`, token); code != http.StatusBadRequest {
		t.Fatalf("oversized ttl should be rejected, got %d", code)
	}
	if code, _, _ := shareRequest(t, client, http.MethodPost,
		base+"/api/decks/missing/share", `{"ttl":0}`, token); code != http.StatusNotFound {
		t.Fatalf("missing deck should be 404, got %d", code)
	}
}

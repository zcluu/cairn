package main

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"researchd/internal/api"
	"researchd/internal/auth"
	"researchd/internal/notify"
	"researchd/internal/store"
)

// TestCRUD 走真实路由验证新增的更新/删除能力，尤其是关联变更和删除保护。
func TestCRUD(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a, _, err := auth.New(st)
	if err != nil {
		t.Fatal(err)
	}
	web, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(api.New(st, a, notify.New(st), web, dir).Handler())
	defer srv.Close()
	client := &http.Client{Timeout: 5 * time.Second}

	call := func(method, path, body string) (int, map[string]any, string) {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+a.Token())
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var v map[string]any
		json.Unmarshal(raw, &v)
		return resp.StatusCode, v, string(raw)
	}

	_, p1, _ := call(http.MethodPost, "/api/projects", `{"name":"CRUD A"}`)
	_, p2, _ := call(http.MethodPost, "/api/projects", `{"name":"CRUD B"}`)
	pid1, _ := p1["id"].(string)
	pid2, _ := p2["id"].(string)
	if pid1 == "" || pid2 == "" {
		t.Fatalf("project create: %v %v", p1, p2)
	}

	// 任务：新建 → 改课题/状态 → 删除
	code, task, _ := call(http.MethodPost, "/api/tasks", `{"pid":"`+pid1+`","title":"原始任务","bind":false}`)
	if code != 200 {
		t.Fatalf("task create: %d", code)
	}
	tid, _ := task["id"].(string)
	if code, _, _ := call(http.MethodPut, "/api/tasks/"+tid,
		`{"title":"改名任务","project_id":"`+pid2+`","status":"doing","period_id":""}`); code != 200 {
		t.Fatalf("task update: %d", code)
	}
	_, boot, _ := call(http.MethodGet, "/api/bootstrap", "")
	found := false
	for _, raw := range boot["tasks"].([]any) {
		m := raw.(map[string]any)
		if m["id"] == tid {
			found = true
			if m["pid"] != pid2 || m["title"] != "改名任务" || m["status"] != "doing" {
				t.Fatalf("task not updated: %v", m)
			}
		}
	}
	if !found {
		t.Fatal("updated task missing from bootstrap")
	}
	if code, _, _ := call(http.MethodDelete, "/api/tasks/"+tid, ""); code != 200 {
		t.Fatalf("task delete: %d", code)
	}

	// 演示：新建 → 改名换课题 → 删除
	code, deck, _ := call(http.MethodPost, "/api/decks", `{"pid":"`+pid1+`","name":"旧演示"}`)
	if code != 200 {
		t.Fatalf("deck create: %d", code)
	}
	did, _ := deck["id"].(string)
	if code, _, _ := call(http.MethodPut, "/api/decks/"+did,
		`{"name":"新演示","project_id":"`+pid2+`"}`); code != 200 {
		t.Fatalf("deck update: %d", code)
	}
	if code, _, _ := call(http.MethodDelete, "/api/decks/"+did, ""); code != 200 {
		t.Fatalf("deck delete: %d", code)
	}

	// 课题可以不绑：新建无课题任务、绑上再清空、演示同理
	code, loose, _ := call(http.MethodPost, "/api/tasks", `{"title":"散任务"}`)
	if code != 200 {
		t.Fatalf("task without project: %d", code)
	}
	lid, _ := loose["id"].(string)
	if code, _, _ := call(http.MethodPut, "/api/tasks/"+lid,
		`{"project_id":"`+pid2+`"}`); code != 200 {
		t.Fatalf("task bind project: %d", code)
	}
	if code, _, _ := call(http.MethodPut, "/api/tasks/"+lid,
		`{"project_id":""}`); code != 200 {
		t.Fatalf("task clear project: %d", code)
	}
	_, boot2, _ := call(http.MethodGet, "/api/bootstrap", "")
	for _, raw := range boot2["tasks"].([]any) {
		m := raw.(map[string]any)
		if m["id"] == lid && m["pid"] != "" {
			t.Fatalf("task project not cleared: %v", m)
		}
	}
	call(http.MethodDelete, "/api/tasks/"+lid, "")

	code, deck2, _ := call(http.MethodPost, "/api/decks", `{"name":"无课题演示"}`)
	if code != 200 {
		t.Fatalf("deck without project: %d", code)
	}
	did2, _ := deck2["id"].(string)
	if code, _, _ := call(http.MethodPut, "/api/decks/"+did2+"/project",
		`{"project_id":""}`); code != 200 {
		t.Fatalf("deck clear project: %d", code)
	}
	call(http.MethodDelete, "/api/decks/"+did2, "")

	// 课题：有任务时拒绝删除，清空后可删
	_, task2, _ := call(http.MethodPost, "/api/tasks", `{"pid":"`+pid1+`","title":"占位任务","bind":false}`)
	tid2, _ := task2["id"].(string)
	if code, _, _ := call(http.MethodDelete, "/api/projects/"+pid1, ""); code != http.StatusBadRequest {
		t.Fatalf("project delete should be blocked, got %d", code)
	}
	call(http.MethodDelete, "/api/tasks/"+tid2, "")
	if code, _, _ := call(http.MethodDelete, "/api/projects/"+pid1, ""); code != 200 {
		t.Fatalf("project delete: %d", code)
	}

	// 组会：新建 → 删除
	code, meeting, _ := call(http.MethodPost, "/api/meetings", `{"date":"2026-12-20","hour":"10:00","projects":["`+pid2+`"]}`)
	if code != 200 {
		t.Fatalf("meeting create: %d", code)
	}
	mid, _ := meeting["id"].(string)
	if code, _, _ := call(http.MethodDelete, "/api/meetings/"+mid, ""); code != 200 {
		t.Fatalf("meeting delete: %d", code)
	}
}

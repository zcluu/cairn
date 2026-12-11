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

// 一条请求走完真实路由、真实鉴权、真实数据库，避免"单测过了但接口没接上"。
func TestSmoke(t *testing.T) {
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

	code, boot, _ := call(http.MethodGet, "/api/bootstrap", "")
	if code != 200 || boot["sessions"] == nil {
		t.Fatalf("bootstrap: %d %v", code, boot)
	}

	hook := `{"tool":"codebuddy","session_id":"smoke-1","name":"codebuddy · demo","state":"work","device":"demo-device"}`
	if code, _, _ := call(http.MethodPost, "/api/agent/hook", hook); code != 200 {
		t.Fatalf("hook: %d", code)
	}
	// 同一个会话再报一次，不能被记成两条
	call(http.MethodPost, "/api/agent/hook", hook)
	_, boot, _ = call(http.MethodGet, "/api/bootstrap", "")
	if n := len(boot["sessions"].([]any)); n != 1 {
		t.Fatalf("one session expected, got %d", n)
	}
	// agent 调度不写 events：只留下会话，不再有 agent 事件混进人工日志
	if boot["notes"] == nil {
		t.Fatalf("bootstrap should carry notes")
	}

	_, live, _ := call(http.MethodGet, "/api/agent/live", "")
	dev, ok := live["provider_devices"].(map[string]any)["codebuddy"].(map[string]any)["demo-device"]
	if !ok || dev != "work" {
		t.Fatalf("device missing from live: %v", live["provider_devices"])
	}

	call(http.MethodPost, "/api/agent/hook", `{"tool":"codebuddy","session_id":"smoke-1","name":"codebuddy · demo","state":"done","device":"demo-device"}`)
	_, alerts, _ := call(http.MethodGet, "/api/agent/alerts?after=0", "")
	if events, ok := alerts["events"].([]any); !ok || len(events) == 0 {
		t.Fatalf("no alert for completion: %v", alerts)
	}

	_, test, _ := call(http.MethodPost, "/api/notify/test", "")
	if test["提示"] == nil {
		t.Fatalf("notify test should explain missing channels: %v", test)
	}

	call(http.MethodPost, "/api/settings", `{"smtp_port":"465","smtp_pass":"secret"}`)
	_, settings, _ := call(http.MethodGet, "/api/settings", "")
	if settings["smtp_pass"] != "secret" || settings["smtp_port"] != "465" {
		t.Fatalf("settings roundtrip failed: %v", settings)
	}

	// MCP 必须带令牌，但令牌来自本机文件，不写死在客户端配置里
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Content-Type", "application/json")
	anon, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	anon.Body.Close()
	if anon.StatusCode != http.StatusUnauthorized {
		t.Fatalf("MCP should need a token, got %d", anon.StatusCode)
	}
	_, tools, _ := call(http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	got := len(tools["result"].(map[string]any)["tools"].([]any))
	if got < 40 {
		t.Fatalf("only %d MCP tools", got)
	}

	// 票据上传：字节走 curl，不塞进模型
	_, ticket, _ := call(http.MethodPost, "/api/upload/ticket", `{"name":"smoke.txt","mount":"冒烟"}`)
	putURL := ticket["url"].(string)
	putReq, _ := http.NewRequest(http.MethodPut, putURL, strings.NewReader("hello from ticket"))
	putResp, err := client.Do(putReq)
	if err != nil {
		t.Fatal(err)
	}
	var uploaded map[string]any
	json.NewDecoder(putResp.Body).Decode(&uploaded)
	putResp.Body.Close()
	if putResp.StatusCode != 200 || uploaded["id"] == nil {
		t.Fatalf("ticket upload: %d %v", putResp.StatusCode, uploaded)
	}

	// 人工日志：写正文、挂组会；和事件流分开
	call(http.MethodPost, "/api/notes", `{"title":"组会记录","content":"讨论了实验结果","period_id":""}`)
	codeNotes, _, rawNotes := call(http.MethodGet, "/api/notes", "")
	if codeNotes != 200 || !strings.Contains(rawNotes, "讨论了实验结果") {
		t.Fatalf("notes should carry body text: %d %s", codeNotes, rawNotes)
	}

	// 课题不带截止日；任务默认挂到本课题下一次组会
	_, proj, _ := call(http.MethodPost, "/api/projects", `{"name":"冒烟课题","stage":"实验"}`)
	pid, _ := proj["id"].(string)
	if pid == "" {
		t.Fatalf("project create failed: %v", proj)
	}
	if _, ok := proj["due"]; ok {
		t.Fatalf("project should not carry a deadline: %v", proj)
	}

	_, task, _ := call(http.MethodPost, "/api/tasks", `{"pid":"`+pid+`","title":"跑对照实验"}`)
	if task["status"] != "doing" || task["period_id"] == "" || task["auto"] != true {
		t.Fatalf("task should bind to the next meeting: %v", task)
	}

	_, boot2, _ := call(http.MethodGet, "/api/bootstrap", "")
	meetings := boot2["meetings"].([]any)
	if len(meetings) == 0 {
		t.Fatal("project should get its own meetings")
	}
	periodID := meetings[0].(map[string]any)["id"].(string)
	if code, _, raw := call(http.MethodPost, "/api/meetings/"+periodID+"/attach",
		`{"kind":"task","id":"`+task["id"].(string)+`"}`); code != 200 {
		t.Fatalf("attach task: %d %s", code, raw)
	}

	// 放映心跳：open 亮，close 灭但保留 deck 给手机端
	_, dk, _ := call(http.MethodPost, "/api/decks", `{"pid":"`+pid+`","name":"冒烟演示"}`)
	deckID, _ := dk["id"].(string)
	_, r1, _ := call(http.MethodPost, "/api/remote", `{"action":"open","deck_id":"`+deckID+`","page":1}`)
	if r1["presenting"] != true {
		t.Fatalf("open should mark presenting: %v", r1)
	}
	_, r2, _ := call(http.MethodPost, "/api/remote", `{"action":"close"}`)
	if r2["presenting"] != false || r2["deck_id"] != deckID {
		t.Fatalf("close should stop presenting but keep the deck: %v", r2)
	}

	// 组会安排可配置：默认周一/周四，设置后能读回
	call(http.MethodPost, "/api/settings", `{"meeting_days":"1,4","meeting_hour":"14:00"}`)
	_, cfg, _ := call(http.MethodGet, "/api/settings", "")
	if cfg["meeting_days"] != "1,4" || cfg["meeting_hour"] != "14:00" {
		t.Fatalf("meeting config roundtrip failed: %v", cfg)
	}

	// 同一时刻的课题并成一场；不同时刻分开；日志写场次 id 会落到本课题的参与行
	_, p2, _ := call(http.MethodPost, "/api/projects", `{"name":"并场课题","stage":"调研"}`)
	p2id, _ := p2["id"].(string)
	call(http.MethodPut, "/api/projects/"+p2id, `{"meeting_days":"1,4","meeting_hour":"14:00"}`)
	_, b3, _ := call(http.MethodGet, "/api/bootstrap", "")
	merged := 0
	var sessionID, p2row string
	for _, v := range b3["meetings"].([]any) {
		m := v.(map[string]any)
		pids, _ := m["pids"].([]any)
		if m["hour"] == "14:00" && len(pids) > 1 {
			merged++
			sessionID = m["id"].(string)
			for _, r := range m["rows"].([]any) {
				row := r.(map[string]any)
				if row["pid"] == p2id {
					p2row, _ = row["id"].(string)
				}
			}
		}
	}
	if merged == 0 || sessionID == "" || p2row == "" {
		t.Fatalf("same-hour projects should share one meeting: %v", b3["meetings"])
	}

	_, p3, _ := call(http.MethodPost, "/api/projects", `{"name":"分场课题","stage":"调研"}`)
	p3id, _ := p3["id"].(string)
	call(http.MethodPut, "/api/projects/"+p3id, `{"meeting_days":"1,4","meeting_hour":"15:00"}`)
	_, b4, _ := call(http.MethodGet, "/api/bootstrap", "")
	separate := false
	for _, v := range b4["meetings"].([]any) {
		m := v.(map[string]any)
		pids, _ := m["pids"].([]any)
		if m["hour"] == "15:00" && len(pids) == 1 && pids[0] == p3id {
			separate = true
		}
	}
	if !separate {
		t.Fatalf("different hour should be a separate meeting: %v", b4["meetings"])
	}

	call(http.MethodPost, "/api/notes", `{"title":"并场日志","content":"写进并场","period_id":"`+sessionID+`","project_id":"`+p2id+`"}`)
	_, _, rawN := call(http.MethodGet, "/api/notes", "")
	if !strings.Contains(rawN, `"pid":"`+p2id+`"`) || !strings.Contains(rawN, `"period_id":"`+p2row+`"`) {
		t.Fatalf("note should land on the project's own row: %s", rawN)
	}

	_, settings2, _ := call(http.MethodGet, "/api/settings", "")
	if len(settings2["token"].(string)) != 32 {
		t.Fatalf("settings should expose the token: %v", settings2)
	}

	for _, c := range []struct{ path, want string }{
		{"/cairn_mcp.py", "hook.json"},
		{"/cairn_key.py", "key_rotate"},
		{"/rd_hook.py", ".mcp.json"},
		{"/rd_hook.py", "[mcp_servers."},
		{"/rd_hook.py", "def device_name"},
		{"/rear.html", "provider_devices"},
		{"/assets/js/views/settings.js", "s-smtp-pass"},
		{"/assets/js/views/settings.js", "saveMeeting"},
		{"/assets/js/views/notes.js", "RD.views.notes"},
		{"/assets/js/views/meetings.js", "openMeeting"},
		{"/assets/js/views/meetings.js", "attachMeeting"},
		{"/assets/js/views/decks.js", "跳到遥控器"},
		{"/assets/js/views/tasks.js", "组会 "},
		{"/notes", "views/notes.js"},
		{"/project", "views/project.js"},
		{"/assets/js/views/project.js", "RD.views.project"},
		{"/assets/js/api.js", "meetingProjects"},
		{"/assets/js/views/meetings.js", "newMeeting"},
		{"/assets/js/views/notes.js", "noteEditorFor"},
		{"/assets/js/views/notes.js", "noteProjectChange"},
		{"/desktop/overlay.js", "s.device"},
		{"/desktop/settings.js", "overlay_idle_minutes"},
		{"/assets/css/views.css", "手机适配"},
		{"/assets/css/edit.css", "max-width: 640px"},
		{"/assets/css/deck.css", ".box > :first-child"},
		{"/edit", `data-act="hide"`},
		{"/edit", "edit-data.js"},
		{"/edit", "edit-doc.js"},
		{"/assets/js/edit.js", "toggleHide"},
		{"/assets/js/edit-data.js", "RD.editData"},
		{"/assets/js/edit-doc.js", "RD.editDoc"},
		{"/assets/js/deck-view.js", "pageHidden"},
		{"/present", "deck-view.js"},
		{"/assets/js/present.js", "action: \"ping\""},
		{"/share/demo", "输入分享密钥"},
		{"/share/demo", "deck-view.js"},
		{"/assets/js/share.js", "/api/share/"},
		{"/assets/js/views/decks.js", "openShare"},
		{"/assets/css/share.css", ".share-gate"},
	} {
		code, _, raw := call(http.MethodGet, c.path, "")
		if code != 200 || !strings.Contains(raw, c.want) {
			t.Fatalf("%s: missing %s (status %d)", c.path, c.want, code)
		}
	}

	// 课题页不再显示截止日
	if _, _, raw := call(http.MethodGet, "/assets/js/views/projects.js", ""); strings.Contains(raw, "p.due") {
		t.Fatal("projects page should not show a deadline")
	}
}

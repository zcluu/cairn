package api

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"researchd/internal/auth"
	"researchd/internal/notify"
	"researchd/internal/store"
)

func newMCPTestServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	a, _, err := auth.New(st)
	if err != nil {
		t.Fatal(err)
	}
	return New(st, a, notify.New(st), os.DirFS("../../web"), dir), st
}

func callOK(t *testing.T, s *Server, name string, args map[string]any) string {
	t.Helper()
	raw, _ := json.Marshal(args)
	text, isErr := s.callTool(name, raw, "http://cairn.test")
	if isErr {
		t.Fatalf("%s failed: %s", name, text)
	}
	return text
}

func decode(t *testing.T, text string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(text), v); err != nil {
		t.Fatalf("bad json %q: %v", text, err)
	}
}

// 旧项目的工具清单：加工具时先看这里，缺一个就红。
var legacyTools = map[string][]string{
	"memosited": {
		"memo_today", "memo_create_task", "memo_list_tasks", "memo_get_task",
		"memo_set_status", "memo_add_note", "memo_update_task", "memo_list_projects",
		"memo_archive_task", "memo_create_reminder", "memo_list_reminders", "memo_cancel_reminder",
	},
	"pptshow": {
		"guide", "list_items", "read_item", "create_deck", "read_deck", "read_notes",
		"update_deck", "list_slides", "read_slide", "write_slide", "delete_slide",
		"append_log", "upload_file", "create_upload", "list_periods", "read_period",
		"download_period", "skip_period", "reschedule_period", "set_item_period",
		"export_deck", "delete_item", "deck_history", "deck_diff", "deck_restore",
	},
}

// 旧名 → 现在叫什么；空字符串表示规范里没有对应工具（不该出现）。
var legacyMap = map[string]string{
	"memo_today": "task_today", "memo_create_task": "task_create", "memo_list_tasks": "task_list",
	"memo_get_task": "task_get", "memo_set_status": "task_update", "memo_add_note": "task_note_add",
	"memo_update_task": "task_edit", "memo_list_projects": "project_list",
	"memo_archive_task": "task_archive", "memo_create_reminder": "reminder_create",
	"memo_list_reminders": "reminder_list", "memo_cancel_reminder": "reminder_cancel",

	"guide": "sys_guide", "list_items": "lib_list", "read_item": "lib_read",
	"create_deck": "deck_create", "read_deck": "deck_read", "read_notes": "deck_notes",
	"update_deck": "deck_update", "list_slides": "deck_slides", "read_slide": "deck_slide_read",
	"write_slide": "deck_slide_write", "delete_slide": "deck_slide_delete",
	"append_log": "note_append", "upload_file": "file_upload", "create_upload": "file_upload_ticket",
	"list_periods": "meeting_list", "read_period": "meeting_read",
	"download_period": "meeting_archive", "skip_period": "meeting_skip",
	"reschedule_period": "meeting_reschedule", "set_item_period": "meeting_attach",
	"export_deck": "deck_export", "delete_item": "deck_delete", // 文件另有 file_delete
	"deck_history": "deck_history", "deck_diff": "deck_diff", "deck_restore": "deck_restore",
}

func TestLegacyToolCoverage(t *testing.T) {
	have := map[string]string{}
	for _, t := range mcpTools() {
		name, _ := t["name"].(string)
		have[name] = name
	}

	var missing []string
	for source, names := range legacyTools {
		for _, old := range names {
			now, ok := legacyMap[old]
			if !ok {
				missing = append(missing, source+"."+old+"（没有映射）")
				continue
			}
			if _, ok := have[now]; !ok {
				missing = append(missing, source+"."+old+" → "+now)
			}
		}
	}
	if len(missing) > 0 {
		t.Fatalf("旧项目有、这边没有：\n  %s", strings.Join(missing, "\n  "))
	}
}

func TestToolSpecsAreWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, tool := range mcpTools() {
		name, _ := tool["name"].(string)
		desc, _ := tool["description"].(string)
		schema, _ := tool["inputSchema"].(map[string]any)
		if name == "" || desc == "" || schema == nil {
			t.Fatalf("tool is incomplete: %#v", tool)
		}
		if seen[name] {
			t.Fatalf("duplicate tool: %s", name)
		}
		seen[name] = true
		if schema["type"] != "object" || schema["properties"] == nil {
			t.Fatalf("%s: bad schema %#v", name, schema)
		}
	}
}

// 每个工具都真调一次：只要有一个进了未知分支或写坏参数，这里就会炸。
func TestEveryToolCallable(t *testing.T) {
	s, st := newMCPTestServer(t)

	if _, err := st.CreateProject("测试课题", "", ""); err != nil {
		t.Fatal(err)
	}
	var projects []map[string]any
	decode(t, callOK(t, s, "project_list", nil), &projects)
	pid := projects[0]["id"].(string)

	callOK(t, s, "sys_guide", nil)
	// 旧名 guide 仍可用（兼容映射）
	callOK(t, s, "guide", nil)
	callOK(t, s, "task_today", nil)

	var task map[string]any
	decode(t, callOK(t, s, "task_create", map[string]any{
		"project_id": pid, "title": "写一版实验报告", "due": store.Today(), "priority": 2,
	}), &task)
	tid := task["id"].(string)
	callOK(t, s, "task_list", map[string]any{"project_id": pid, "include_done": true})
	callOK(t, s, "task_get", map[string]any{"id": tid})
	callOK(t, s, "task_edit", map[string]any{"id": tid, "tag": "写作"})
	callOK(t, s, "task_update", map[string]any{"id": tid, "status": "doing"})
	callOK(t, s, "task_note_add", map[string]any{"id": tid, "content": "写完引言"})
	callOK(t, s, "task_notes", map[string]any{"id": tid})
	callOK(t, s, "task_timeline", map[string]any{"id": tid})
	callOK(t, s, "task_archive", map[string]any{"id": tid, "restore": true})

	var rem map[string]any
	decode(t, callOK(t, s, "reminder_create", map[string]any{
		"content": "交周报", "fire_at": time.Now().Add(24*time.Hour).Format("2006-01-02") + " 09:00",
	}), &rem)
	callOK(t, s, "reminder_list", nil)
	callOK(t, s, "reminder_cancel", map[string]any{"id": rem["id"]})

	// 一次组会
	hour := "14:00"
	period := store.SessionID(store.Today(), hour)
	if _, err := st.DB.Exec(`INSERT INTO periods(id,project_id,label,at,hour,state) VALUES(?,?,?,?,?,?)`,
		"m_test", pid, "第 12 周组会", store.Today(), hour, "upcoming"); err != nil {
		t.Fatal(err)
	}

	var deck map[string]string
	decode(t, callOK(t, s, "deck_create", map[string]any{"project_id": pid, "name": "组会汇报"}), &deck)
	did := deck["id"]
	callOK(t, s, "deck_list", nil)
	callOK(t, s, "deck_read", map[string]any{"id": did})
	callOK(t, s, "deck_update", map[string]any{"id": did, "note": "给导师看"})
	callOK(t, s, "deck_slide_write", map[string]any{"id": did, "html": "<section class=\"slide\"><h1>一</h1></section>", "notes": "开场"})
	callOK(t, s, "deck_slides", map[string]any{"id": did})
	callOK(t, s, "deck_slide_read", map[string]any{"id": did, "ord": 1})
	callOK(t, s, "deck_write_page", map[string]any{"id": did, "html": "<section class=\"slide\"><h1>二</h1></section>"})
	callOK(t, s, "deck_slide_write", map[string]any{"id": did, "ord": 1, "html": "<section class=\"slide\"><h1>一改</h1></section>"})
	callOK(t, s, "deck_notes", map[string]any{"id": did})
	callOK(t, s, "deck_export", map[string]any{"id": did})

	var hist map[string]any
	decode(t, callOK(t, s, "deck_history", map[string]any{"id": did}), &hist)
	revs, _ := hist["revs"].([]any)
	if len(revs) == 0 {
		t.Fatal("no deck history recorded")
	}
	first := int(revs[len(revs)-1].(map[string]any)["rev"].(float64))
	callOK(t, s, "deck_diff", map[string]any{"id": did, "from": first})
	var restored map[string]any
	decode(t, callOK(t, s, "deck_restore", map[string]any{"id": did, "rev": first}), &restored)
	if restored["ok"] != true {
		t.Fatalf("restore: %v", restored)
	}
	// 先补一页再删：工具会拒绝删掉最后一页，这是刻意保护
	callOK(t, s, "deck_slide_write", map[string]any{"id": did, "html": "<section class=\"slide\"><h1>临时页</h1></section>"})
	callOK(t, s, "deck_slide_delete", map[string]any{"id": did, "ord": 1})

	callOK(t, s, "meeting_list", nil)
	callOK(t, s, "meeting_state", map[string]any{"id": period, "state": "paused"})
	callOK(t, s, "meeting_state", map[string]any{"id": period, "state": "upcoming"})
	callOK(t, s, "meeting_pause", map[string]any{"paused": true})
	callOK(t, s, "meeting_pause", map[string]any{"paused": false})
	callOK(t, s, "meeting_current", nil)
	callOK(t, s, "meeting_read", map[string]any{"id": period})
	callOK(t, s, "meeting_attach", map[string]any{"kind": "deck", "id": did, "period_id": period})
	callOK(t, s, "meeting_reschedule", map[string]any{"id": period, "date": store.Today()})
	callOK(t, s, "meeting_files", map[string]any{"id": period})

	var up map[string]string
	decode(t, callOK(t, s, "file_upload", map[string]any{
		"name": "notes.txt", "content_base64": base64.StdEncoding.EncodeToString([]byte("hello")),
	}), &up)
	fid := up["id"]
	callOK(t, s, "meeting_attach", map[string]any{"kind": "file", "id": fid, "period_id": period})
	callOK(t, s, "download_period", map[string]any{"id": period})
	callOK(t, s, "file_list", nil)
	if text := callOK(t, s, "create_upload", map[string]any{"name": "big.pdf"}); !strings.Contains(text, "/api/upload?ticket=") {
		t.Fatalf("ticket missing: %s", text)
	}
	if text := callOK(t, s, "file_upload_ticket", map[string]any{"name": "big.pdf"}); !strings.Contains(text, "/api/upload?ticket=") {
		t.Fatalf("ticket missing: %s", text)
	}

	// 人工日志：进 notes，不再写 events；可挂组会、可检索、可读正文
	var note map[string]any
	decode(t, callOK(t, s, "note_append", map[string]any{
		"title": "消融实验记录", "content": "跑完一组消融", "period_id": period, "project_id": pid,
	}), &note)
	nid := strconv.FormatInt(int64(note["id"].(float64)), 10)
	callOK(t, s, "note_list", map[string]any{"period_id": period})
	callOK(t, s, "note_list", map[string]any{"query": "消融"})
	callOK(t, s, "note_read", map[string]any{"id": nid})
	callOK(t, s, "note_update", map[string]any{"id": nid, "content": "跑完两组消融"})
	callOK(t, s, "log_append", map[string]any{"text": "旧参数名仍可用"}) // 旧名兼容
	callOK(t, s, "meeting_attach", map[string]any{"kind": "note", "id": nid, "period_id": period})
	callOK(t, s, "meeting_materials", map[string]any{"id": period})

	callOK(t, s, "lib_read", map[string]any{"id": nid})
	callOK(t, s, "lib_read", map[string]any{"id": did})
	callOK(t, s, "lib_read", map[string]any{"id": fid})
	callOK(t, s, "lib_list", map[string]any{"limit": 10})
	callOK(t, s, "lib_list", map[string]any{"kind": "note"})
	callOK(t, s, "agent_status", nil)
	callOK(t, s, "agent_sessions", nil)
	callOK(t, s, "sys_digest", map[string]any{"range": "week"})
	callOK(t, s, "download_period", map[string]any{"id": period}) // 旧名兼容
	callOK(t, s, "meeting_archive", map[string]any{"id": period})

	// 收尾删掉日志
	callOK(t, s, "note_delete", map[string]any{"id": nid})

	// 收尾：先解绑再删
	callOK(t, s, "file_delete", map[string]any{"id": fid})
	callOK(t, s, "deck_delete", map[string]any{"id": did})
	callOK(t, s, "meeting_skip", map[string]any{"id": period})
}

// 隐藏标记只看 section 起始标签，正文里出现同样的字不算
func TestDeckPageHidden(t *testing.T) {
	cases := []struct {
		html string
		want bool
	}{
		{`<section class="slide" data-hidden="1"><h1>x</h1></section>`, true},
		{`<section class="slide" data-hidden><h1>x</h1></section>`, true},
		{`<section class="slide"><h1>x</h1></section>`, false},
		{`<section class="slide"><p>data-hidden 只是正文里的字</p></section>`, false},
	}
	for _, c := range cases {
		if got := deckPageHidden(c.html); got != c.want {
			t.Fatalf("%q: got %v want %v", c.html, got, c.want)
		}
	}
}

// 隐藏页只留在编辑态，导出给别人看时跳过
func TestExportDeckSkipsHiddenPages(t *testing.T) {
	s, st := newMCPTestServer(t)

	var deck map[string]string
	decode(t, callOK(t, s, "deck_create", map[string]any{"name": "隐藏页导出"}), &deck)
	did := deck["id"]

	callOK(t, s, "deck_slide_write", map[string]any{
		"id": did, "html": `<section class="slide"><h1>公开页</h1></section>`,
	})
	callOK(t, s, "deck_slide_write", map[string]any{
		"id": did, "html": `<section class="slide" data-hidden="1"><h1>备份页</h1></section>`,
	})
	callOK(t, s, "deck_export", map[string]any{"id": did})

	var path string
	if err := st.DB.QueryRow(`SELECT path FROM files ORDER BY rowid DESC LIMIT 1`).Scan(&path); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "备份页") {
		t.Fatal("hidden page should not be exported")
	}
	if !strings.Contains(string(b), "公开页") {
		t.Fatal("visible page missing from export")
	}
}

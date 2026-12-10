package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"researchd/internal/auth"
	"researchd/internal/digest"
	"researchd/internal/model"
	"researchd/internal/store"
)

// MCP 只用一个 server，工具统一按「类别_动作」命名：
// sys_ / project_ / task_ / reminder_ / deck_ / meeting_ / note_ / lib_ / file_ / agent_。

const mcpGuide = `这是 Cairn，个人科研工作台。工具统一按「类别_动作」命名，看名字就知道归属：
- sys_ 引导与摘要；project_ 课题；task_ 任务与进展；reminder_ 定时提醒
- deck_ 演示文稿（一页一段 HTML）；meeting_ 组会时段与材料
- note_ 人工日志/组会记录（有正文、可挂组会）；lib_ 统一资料检索
- file_ 文件库；agent_ Agent 会话（只看谁在工作，不记调度流水）

常用流程：
- 用户口述一件事 → task_create（有明确时间点用 reminder_create）
- task_create 不填 due → 自动挂到本课题下一次组会，组会开完自动标记完成
- 汇报进展 → task_note_add，不要改状态
- 开始做 / 做完了 → task_update(status=doing/done)
- 记组会日志 → note_append（可传 period_id 挂到某次组会），再用 note_list 看
- 某时段全部资料 → meeting_materials，做 PPT 前先看这段时间有什么
- 写汇报 → deck_create 建，再 deck_slide_write 逐页写，最后 deck_export
- 不知道 id 就先 list，不要臆造。
时间一律按北京时间；日期 YYYY-MM-DD，提醒时刻 YYYY-MM-DD HH:MM。`

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "读取失败")
		return
	}

	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusOK, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "parse error"},
		})
		return
	}

	// 通知类消息不需要回复
	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}

	switch req.Method {
	case "initialize":
		resp.Result = map[string]any{
			"protocolVersion": "2025-06-18",
			"capabilities": map[string]any{
				"tools": map[string]any{},
			},
			"serverInfo": map[string]any{
				"name":    "cairn",
				"version": "0.2.0",
			},
			"instructions": mcpGuide,
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": mcpTools()}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			resp.Error = &rpcError{Code: -32602, Message: "invalid params"}
			break
		}
		text, isErr := s.callTool(p.Name, p.Arguments, requestBase(r))
		resp.Result = map[string]any{
			"content": []map[string]string{{"type": "text", "text": text}},
			"isError": isErr,
		}
	default:
		resp.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}

	writeJSON(w, http.StatusOK, resp)
}

func mcpTools() []map[string]any {
	str := func(desc string) map[string]any {
		return map[string]any{"type": "string", "description": desc}
	}
	num := func(desc string) map[string]any {
		return map[string]any{"type": "integer", "description": desc}
	}
	boolean := func(desc string) map[string]any {
		return map[string]any{"type": "boolean", "description": desc}
	}
	tool := func(name, desc string, props map[string]any, required ...string) map[string]any {
		schema := map[string]any{"type": "object", "properties": props}
		if len(required) > 0 {
			schema["required"] = required
		}
		return map[string]any{"name": name, "description": desc, "inputSchema": schema}
	}

	return []map[string]any{
		tool("sys_guide", "说明这套工具怎么配合使用，新会话先看一次", map[string]any{}),

		// ---------------------------------------------------------- 课题
		tool("project_list", "列出所有课题", map[string]any{}),

		// ---------------------------------------------------------- 任务
		tool("task_today", "今天该做什么：逾期、今日到期、进行中的任务和统计", map[string]any{}),
		tool("task_list", "列出任务，可按课题、状态、关键词、截止日过滤", map[string]any{
			"project_id":       str("课题 id，留空为全部"),
			"status":           str("todo / doing / done，多个用逗号分隔"),
			"query":            str("按标题、标签、说明模糊搜索"),
			"due_before":       str("只看截止日早于该日期的任务 YYYY-MM-DD"),
			"include_done":     boolean("是否包含已完成，默认 false"),
			"include_archived": boolean("是否包含已归档，默认 false"),
			"limit":            num("最多返回多少条，默认 50，最大 200"),
		}),
		tool("task_get", "看单个任务的完整信息：状态、截止、优先级、说明和最近进展", map[string]any{
			"id": str("任务 id"),
		}, "id"),
		tool("task_create", "新建任务", map[string]any{
			"project_id": str("课题 id"),
			"title":      str("任务标题，一句话说清要做什么"),
			"due":        str("截止日 YYYY-MM-DD，可留空"),
			"tag":        str("标签"),
			"priority":   num("优先级 0 低 / 1 普通 / 2 高 / 3 紧急，默认 1"),
			"detail":     str("补充说明或验收标准"),
		}, "project_id", "title"),
		tool("task_update", "修改任务状态", map[string]any{
			"id": str("任务 id"), "status": str("todo / doing / done"),
		}, "id", "status"),
		tool("task_edit", "改任务本身的信息，只传要改的字段", map[string]any{
			"id": str("任务 id"), "title": str("新标题"), "project_id": str("换课题"),
			"due": str("截止日 YYYY-MM-DD，空串表示清除"), "tag": str("标签"),
			"priority": num("优先级 0-3"), "detail": str("说明"),
		}, "id"),
		tool("task_note_add", "给任务追加一条进展记录，不改状态", map[string]any{
			"id": str("任务 id"), "content": str("进展内容，写清楚做到哪一步"),
		}, "id", "content"),
		tool("task_notes", "读取任务的进展时间线", map[string]any{"id": str("任务 id")}, "id"),
		tool("task_archive", "归档任务（可在网页归档视图恢复）", map[string]any{
			"id": str("任务 id"), "restore": boolean("传 true 表示恢复"),
		}, "id"),

		// ---------------------------------------------------------- 提醒
		tool("reminder_create", "创建定时提醒，到点走钉钉 / 邮件", map[string]any{
			"content": str("提醒内容"),
			"fire_at": str("首次触发，北京时间 YYYY-MM-DD HH:MM"),
			"repeat":  str("once / daily / weekly / monthly，默认 once"),
			"task_id": str("可选，关联的任务 id"),
		}, "content", "fire_at"),
		tool("reminder_list", "查看提醒及下次触发时间", map[string]any{
			"status": str("pending / done / cancelled，留空为全部"),
		}),
		tool("reminder_cancel", "取消一条提醒", map[string]any{"id": str("提醒 id")}, "id"),

		// ---------------------------------------------------------- 演示
		tool("deck_list", "列出演示文稿", map[string]any{}),
		tool("deck_create", "新建演示文稿", map[string]any{
			"project_id": str("课题 id，留空用第一个课题"),
			"name":       str("文稿名称"),
			"date":       str("日期 YYYY-MM-DD，默认今天"),
			"note":       str("备注"),
		}, "name"),
		tool("deck_read", "读取一份 deck 的整份文档（页面 HTML + 讲稿）", map[string]any{
			"id": str("deck id"),
		}, "id"),
		tool("deck_update", "改 deck 的名称、备注、日期", map[string]any{
			"id": str("deck id"), "name": str("新名称"), "note": str("备注"), "date": str("日期 YYYY-MM-DD"),
		}, "id"),
		tool("deck_slides", "列出 deck 的每一页（序号、讲稿、正文摘要）", map[string]any{
			"id": str("deck id"),
		}, "id"),
		tool("deck_slide_read", "读取某一页的完整 HTML 和讲稿", map[string]any{
			"id": str("deck id"), "ord": num("页码，从 1 开始"),
		}, "id", "ord"),
		tool("deck_slide_write", "写一页：ord 为空或超出范围时追加到末尾", map[string]any{
			"id": str("deck id"), "ord": num("页码，0 或省略表示追加"),
			"html": str("页面 HTML，一段 <section class=\"slide\">"), "notes": str("讲稿"),
		}, "id", "html"),
		tool("deck_slide_delete", "删除某一页", map[string]any{
			"id": str("deck id"), "ord": num("页码，从 1 开始"),
		}, "id", "ord"),
		tool("deck_notes", "读取整份 deck 的讲稿", map[string]any{"id": str("deck id")}, "id"),
		tool("deck_export", "导出为单文件 HTML，存进文件库并返回下载地址", map[string]any{
			"id": str("deck id"),
		}, "id"),
		tool("deck_delete", "删除整份 deck（含所有页）", map[string]any{"id": str("deck id")}, "id"),
		tool("deck_history", "看一份 deck 存过的历史版本（新的在前，最多留 50 版）", map[string]any{
			"id": str("deck id"),
		}, "id"),
		tool("deck_diff", "比较两个版本：哪些页新增、删除、改写；to 留空表示和当前版本比", map[string]any{
			"id": str("deck id"), "from": num("旧版本号"), "to": num("新版本号，留空为当前"),
		}, "id", "from"),
		tool("deck_restore", "把某一版恢复成最新版：会生成一个新版本，历史不丢", map[string]any{
			"id": str("deck id"), "rev": num("要恢复的版本号"),
		}, "id", "rev"),

		// ---------------------------------------------------------- 组会
		tool("meeting_list", "列出组会时段", map[string]any{}),
		tool("meeting_read", "读取一次组会的详情和材料清单", map[string]any{
			"id": str("组会 id"),
		}, "id"),
		tool("meeting_skip", "跳过这次组会", map[string]any{"id": str("组会 id")}, "id"),
		tool("meeting_reschedule", "改组会时间", map[string]any{
			"id": str("组会 id"), "date": str("新日期 YYYY-MM-DD"),
		}, "id", "date"),
		tool("meeting_attach", "把 deck 或文件挂到某次组会", map[string]any{
			"kind": str("deck / file"), "id": str("对象 id"), "period_id": str("组会 id"),
		}, "kind", "id", "period_id"),
		tool("meeting_files", "列出某次组会挂着的材料", map[string]any{
			"id": str("组会 id"),
		}, "id"),
		tool("meeting_archive", "把一次组会的材料打包成 zip，返回下载地址；同时带上该时段的日志正文", map[string]any{
			"id": str("组会 id"),
		}, "id"),
		tool("meeting_materials", "一次组会的全部资料：deck、日志正文、文件。做 PPT 前先用它确认时间范围内的材料", map[string]any{
			"id": str("组会 id"),
		}, "id"),
		tool("meeting_state", "手动设置一次组会状态：upcoming / paused / skipped / archived", map[string]any{
			"id": str("组会 id"), "state": str("目标状态"),
		}, "id", "state"),
		tool("meeting_pause", "暂停/恢复自动排期。暂停后不再补新时段，已有时段不受影响", map[string]any{
			"paused": boolean("true 暂停，false 恢复"),
		}, "paused"),

		// ---------------------------------------------------------- 人工日志
		tool("note_append", "记一条人工/组会日志（有正文，不再是事件流水）。可传 period_id 挂到某次组会", map[string]any{
			"title": str("标题，可留空"), "content": str("正文，支持 Markdown"),
			"period_id": str("可选，挂到哪个组会时段 id"),
		}, "content"),
		tool("note_list", "列出人工日志，可按组会时段过滤", map[string]any{
			"period_id": str("可选，只看某个组会时段"),
			"query":     str("可选，按标题/正文关键词过滤"),
		}),
		tool("note_read", "按 id 读一条日志的正文", map[string]any{
			"id": str("日志 id（数字）"),
		}, "id"),
		tool("note_update", "改一条日志的标题、正文或所属组会", map[string]any{
			"id": str("日志 id"), "title": str("新标题"), "content": str("新正文"), "period_id": str("组会 id，空串表示不挂"),
		}, "id"),
		tool("note_delete", "删除一条日志", map[string]any{
			"id": str("日志 id"),
		}, "id"),

		// ---------------------------------------------------------- 统一资料
		tool("lib_list", "统一列出 deck / note / 文件，带 id、标题、时间和访问地址；可按关键词过滤", map[string]any{
			"kind":  str("deck / note / file，留空为全部"),
			"query": str("按标题、备注模糊搜索"),
			"limit": num("每类最多返回多少条，默认 30，最大 100"),
		}),
		tool("lib_read", "按 id 读任意一条资料：deck 给整份 HTML，note 给正文，文件给元信息和下载地址", map[string]any{
			"id": str("资料 id（deck: d_ / 文件: f_ / 日志: 数字）"),
		}, "id"),

		// ---------------------------------------------------------- 文件
		tool("file_list", "列出文件库", map[string]any{}),
		tool("file_upload", "上传一个小文件（base64，最大 64MB）", map[string]any{
			"name": str("文件名，带扩展名"), "content_base64": str("文件内容的 base64"),
			"mount": str("挂到哪个分类，默认未分类"),
		}, "name", "content_base64"),
		tool("file_upload_ticket", "生成一条 10 分钟有效的上传命令，适合大文件：字节不经过模型，传完直接给文件 id", map[string]any{
			"name": str("文件名，带扩展名"), "mount": str("挂到哪个分类，默认未分类"),
		}, "name"),
		tool("file_delete", "从文件库删除一个文件", map[string]any{"id": str("文件 id")}, "id"),

		// ---------------------------------------------------------- Agent / 摘要
		tool("agent_status", "Agent 汇总状态（只看有哪些会话在工作，不管具体在干什么）", map[string]any{}),
		tool("agent_sessions", "列出 Agent 会话", map[string]any{}),
		tool("sys_digest", "生成摘要", map[string]any{"range": str("today / week / meeting")}),
	}
}

// args 把 MCP 的 arguments 收成好用的取值器。
type args map[string]any

func (a args) str(k string) string {
	if v, ok := a[k].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func (a args) num(k string, def int) int {
	switch v := a[k].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return def
}

func (a args) bool(k string) bool {
	if v, ok := a[k].(bool); ok {
		return v
	}
	return false
}

func (s *Server) callTool(name string, raw json.RawMessage, base string) (string, bool) {
	var a args
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &a)
	}
	ok := func(v any) (string, bool) {
		b, _ := json.MarshalIndent(v, "", "  ")
		return string(b), false
	}
	fail := func(msg string) (string, bool) { return msg, true }

	// 旧名兼容：重命名后老会话/老脚本仍能用，但规范名只有一个。
	aliases := map[string]string{
		"guide": "sys_guide", "digest": "sys_digest",
		"download_period": "meeting_archive", "list_items": "lib_list",
		"read_item": "lib_read", "create_upload": "file_upload_ticket",
		"log_append":    "note_append",
		"task_timeline": "task_notes", "deck_write_page": "deck_slide_write",
		"meeting_current": "meeting_list",
	}
	if canon, ok := aliases[name]; ok {
		name = canon
	}

	switch name {
	case "sys_guide":
		return mcpGuide, false

	case "project_list":
		list, err := s.st.Projects()
		if err != nil {
			return fail(err.Error())
		}
		return ok(list)

	// -------------------------------------------------------------- 任务
	case "task_today":
		list, err := s.st.Tasks()
		if err != nil {
			return fail(err.Error())
		}
		today := store.Today()
		late, due, doing := []model.Task{}, []model.Task{}, []model.Task{}
		for _, t := range list {
			if t.Status == "done" {
				continue
			}
			switch {
			case t.Due != "" && t.Due < today:
				late = append(late, t)
			case t.Due == today:
				due = append(due, t)
			}
			if t.Status == "doing" {
				doing = append(doing, t)
			}
		}
		return ok(map[string]any{
			"today": today, "late": late, "due_today": due, "doing": doing,
			"counts": map[string]int{"late": len(late), "today": len(due), "doing": len(doing)},
		})

	case "task_list":
		list, err := s.st.Tasks()
		if a.bool("include_archived") {
			list, err = s.st.TasksAll()
		}
		if err != nil {
			return fail(err.Error())
		}
		includeDone := a.bool("include_done")
		statuses := map[string]bool{}
		for _, s := range strings.Split(a.str("status"), ",") {
			if s = strings.TrimSpace(s); s != "" {
				statuses[s] = true
			}
		}
		query := strings.ToLower(a.str("query"))
		dueBefore := a.str("due_before")
		limit := a.num("limit", 50)
		if limit <= 0 {
			limit = 50
		}
		if limit > 200 {
			limit = 200
		}
		pid := a.str("project_id")
		out := []model.Task{}
		for _, t := range list {
			if len(statuses) > 0 && !statuses[t.Status] {
				continue
			}
			if len(statuses) == 0 && !includeDone && t.Status == "done" {
				continue
			}
			if pid != "" && t.PID != pid {
				continue
			}
			if dueBefore != "" && (t.Due == "" || t.Due >= dueBefore) {
				continue
			}
			if query != "" && !strings.Contains(strings.ToLower(t.Title+" "+t.Tag+" "+t.Detail), query) {
				continue
			}
			out = append(out, t)
			if len(out) >= limit {
				break
			}
		}
		return ok(out)

	case "task_get":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		t, err := s.st.TaskByID(id)
		if err != nil {
			return fail(err.Error())
		}
		notes, _ := s.st.TaskNotes(id)
		return ok(map[string]any{"task": t, "notes": notes})

	case "task_create":
		pid, title := a.str("project_id"), a.str("title")
		if pid == "" || title == "" {
			return fail("project_id 和 title 必填")
		}
		priority := a.num("priority", 1)
		if priority < 0 || priority > 3 {
			return fail("priority 取 0-3")
		}
		t, err := s.st.CreateTaskEx(pid, title, a.str("due"), a.str("tag"), a.str("detail"), priority)
		if err != nil {
			return fail(err.Error())
		}
		s.st.AddEvent("task", t.Title, "AI 新建任务："+t.Title, "MCP", "")
		s.st.AddActivity("task", t.Title, "MCP 新建", "MCP")
		s.hub.Broadcast("tasks")
		return ok(t)

	case "task_update":
		id, status := a.str("id"), a.str("status")
		if id == "" || status == "" {
			return fail("id 和 status 必填")
		}
		if status != "todo" && status != "doing" && status != "done" {
			return fail("status 只能是 todo / doing / done")
		}
		if err := s.st.SetTaskStatus(id, status); err != nil {
			return fail(err.Error())
		}
		s.st.AddTaskNote(id, "状态改为 "+status)
		s.st.AddActivity("task", s.st.TaskTitle(id), "MCP 改为 "+status, "MCP")
		s.hub.Broadcast("tasks")
		return ok(map[string]string{"ok": "true"})

	case "task_edit":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		var p store.TaskPatch
		if v, has := a["title"]; has {
			sv := fmt.Sprint(v)
			p.Title = &sv
		}
		if v, has := a["project_id"]; has {
			sv := fmt.Sprint(v)
			p.PID = &sv
		}
		if v, has := a["due"]; has {
			sv := fmt.Sprint(v)
			p.Due = &sv
		}
		if v, has := a["tag"]; has {
			sv := fmt.Sprint(v)
			p.Tag = &sv
		}
		if v, has := a["detail"]; has {
			sv := fmt.Sprint(v)
			p.Detail = &sv
		}
		if _, has := a["priority"]; has {
			pv := a.num("priority", 1)
			p.Priority = &pv
		}
		if err := s.st.UpdateTaskFields(id, p); err != nil {
			return fail(err.Error())
		}
		t, err := s.st.TaskByID(id)
		if err != nil {
			return fail(err.Error())
		}
		s.hub.Broadcast("tasks")
		return ok(t)

	case "task_note_add":
		id, content := a.str("id"), a.str("content")
		if id == "" || content == "" {
			return fail("id 和 content 必填")
		}
		if err := s.st.AddTaskNote(id, content); err != nil {
			return fail(err.Error())
		}
		s.st.AddActivity("task", s.st.TaskTitle(id), "进展："+content, "MCP")
		s.hub.Broadcast("tasks")
		return ok(map[string]string{"ok": "true"})

	case "task_timeline":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		notes, err := s.st.TaskNotes(id)
		if err != nil {
			return fail(err.Error())
		}
		return ok(notes)

	case "task_notes":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		notes, err := s.st.TaskNotes(id)
		if err != nil {
			return fail(err.Error())
		}
		return ok(notes)

	case "task_archive":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		on := !a.bool("restore")
		if err := s.st.ArchiveTask(id, on); err != nil {
			return fail(err.Error())
		}
		s.hub.Broadcast("tasks")
		word := "归档"
		if !on {
			word = "恢复"
		}
		return ok(map[string]string{"ok": word})

	// -------------------------------------------------------------- 提醒
	case "reminder_create":
		content, fireAt := a.str("content"), a.str("fire_at")
		if content == "" || fireAt == "" {
			return fail("content 和 fire_at 必填")
		}
		if _, err := time.ParseInLocation(store.ReminderTime, fireAt, store.CST); err != nil {
			return fail("fire_at 格式要 YYYY-MM-DD HH:MM")
		}
		repeat := a.str("repeat")
		if repeat != "" && repeat != "once" && repeat != "daily" && repeat != "weekly" && repeat != "monthly" {
			return fail("repeat 只能是 once / daily / weekly / monthly")
		}
		r, err := s.st.CreateReminder(content, fireAt, repeat, a.str("task_id"))
		if err != nil {
			return fail(err.Error())
		}
		s.st.AddActivity("reminder", content, "设定 "+fireAt, "MCP")
		return ok(r)

	case "reminder_list":
		list, err := s.st.Reminders(a.str("status"))
		if err != nil {
			return fail(err.Error())
		}
		return ok(list)

	case "reminder_cancel":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		if err := s.st.CancelReminder(id); err != nil {
			return fail(err.Error())
		}
		return ok(map[string]string{"ok": "true"})

	// -------------------------------------------------------------- 演示
	case "deck_list":
		list, err := s.st.Decks()
		if err != nil {
			return fail(err.Error())
		}
		return ok(list)

	case "deck_create":
		name := a.str("name")
		if name == "" {
			return fail("name 必填")
		}
		date := a.str("date")
		if date == "" {
			date = store.Today()
		}
		pid := a.str("project_id")
		if pid == "" {
			if list, err := s.st.Projects(); err == nil && len(list) > 0 {
				pid = list[0].ID
			}
		}
		d, err := s.st.CreateDeck(pid, name)
		if err != nil {
			return fail(err.Error())
		}
		if err := s.st.UpdateDeckMeta(d.ID, name, a.str("note"), date); err != nil {
			return fail(err.Error())
		}
		s.st.AddActivity("deck", name, "MCP 新建", "MCP")
		s.hub.Broadcast("decks")
		return ok(map[string]string{"id": d.ID, "name": name, "date": date})

	case "deck_read":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		doc, err := s.st.DeckDoc(id)
		if err != nil {
			return fail(err.Error())
		}
		return ok(doc)

	case "deck_update":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		if err := s.st.UpdateDeckMeta(id, a.str("name"), a.str("note"), a.str("date")); err != nil {
			return fail(err.Error())
		}
		s.hub.Broadcast("decks")
		return ok(map[string]string{"ok": "true"})

	case "deck_slides":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		doc, err := s.st.DeckDoc(id)
		if err != nil {
			return fail(err.Error())
		}
		out := make([]map[string]any, 0, len(doc.Pages))
		for _, p := range doc.Pages {
			out = append(out, map[string]any{
				"ord": p.Ord, "notes": p.Notes, "excerpt": excerpt(p.HTML, 120),
			})
		}
		return ok(out)

	case "deck_slide_read":
		id, ord := a.str("id"), a.num("ord", 0)
		if id == "" || ord <= 0 {
			return fail("id 和 ord 必填")
		}
		doc, err := s.st.DeckDoc(id)
		if err != nil {
			return fail(err.Error())
		}
		if ord > len(doc.Pages) {
			return fail(fmt.Sprintf("没有第 %d 页，共 %d 页", ord, len(doc.Pages)))
		}
		return ok(doc.Pages[ord-1])

	case "deck_write_page":
		a["ord"] = float64(0)
		fallthrough

	case "deck_slide_write":
		id, html := a.str("id"), a.str("html")
		if id == "" || html == "" {
			return fail("id 和 html 必填")
		}
		doc, err := s.st.DeckDoc(id)
		if err != nil {
			return fail(err.Error())
		}
		ord := a.num("ord", 0)
		page := model.DeckPage{HTML: html, Notes: a.str("notes")}
		if ord <= 0 || ord > len(doc.Pages) {
			doc.Pages = append(doc.Pages, page)
			ord = len(doc.Pages)
		} else {
			doc.Pages[ord-1] = page
		}
		rev, err := s.st.SaveDeckDoc(id, doc)
		if err != nil {
			return fail(err.Error())
		}
		s.st.AddEvent("deck", s.st.DeckName(id), fmt.Sprintf("AI 写入第 %d 页", ord), "MCP", "is-done")
		s.hub.Broadcast("decks")
		return ok(map[string]any{"ok": true, "ord": ord, "rev": rev})

	case "deck_slide_delete":
		id, ord := a.str("id"), a.num("ord", 0)
		if id == "" || ord <= 0 {
			return fail("id 和 ord 必填")
		}
		doc, err := s.st.DeckDoc(id)
		if err != nil {
			return fail(err.Error())
		}
		if ord > len(doc.Pages) {
			return fail(fmt.Sprintf("没有第 %d 页，共 %d 页", ord, len(doc.Pages)))
		}
		if len(doc.Pages) == 1 {
			return fail("最后一页不能删，直接 deck_delete 删整份")
		}
		doc.Pages = append(doc.Pages[:ord-1], doc.Pages[ord:]...)
		rev, err := s.st.SaveDeckDoc(id, doc)
		if err != nil {
			return fail(err.Error())
		}
		s.hub.Broadcast("decks")
		return ok(map[string]any{"ok": true, "pages": len(doc.Pages), "rev": rev})

	case "deck_notes":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		doc, err := s.st.DeckDoc(id)
		if err != nil {
			return fail(err.Error())
		}
		out := make([]map[string]any, 0, len(doc.Pages))
		for _, p := range doc.Pages {
			out = append(out, map[string]any{"ord": p.Ord, "notes": p.Notes})
		}
		return ok(out)

	case "deck_export":
		return s.exportDeck(a.str("id"))

	case "deck_delete":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		if err := s.st.DeleteDeck(id); err != nil {
			return fail(err.Error())
		}
		s.st.AddActivity("deck", id, "MCP 删除", "MCP")
		s.hub.Broadcast("decks")
		return ok(map[string]string{"ok": "true"})

	case "deck_history":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		doc, err := s.st.DeckDoc(id)
		if err != nil {
			return fail(err.Error())
		}
		revs, err := s.st.DeckRevs(id)
		if err != nil {
			return fail(err.Error())
		}
		return ok(map[string]any{"id": id, "current_rev": doc.Rev, "revs": revs})

	case "deck_diff":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		from := a.num("from", 0)
		if from <= 0 {
			return fail("from 必填，是旧版本号")
		}
		diff, err := s.st.DeckDiff(id, from, a.num("to", 0))
		if err != nil {
			return fail(err.Error())
		}
		return ok(diff)

	case "deck_restore":
		id, rev := a.str("id"), a.num("rev", 0)
		if id == "" || rev <= 0 {
			return fail("id 和 rev 必填")
		}
		snap, err := s.st.DeckRevDoc(id, rev)
		if err != nil {
			return fail(fmt.Sprintf("没有 v%d：%v", rev, err))
		}
		newRev, err := s.st.SaveDeckDoc(id, snap)
		if err != nil {
			return fail(err.Error())
		}
		s.st.AddEvent("deck", s.st.DeckName(id), fmt.Sprintf("恢复到 v%d（现在是 v%d）", rev, newRev), "MCP", "is-done")
		s.st.AddActivity("deck", s.st.DeckName(id), fmt.Sprintf("恢复 v%d → v%d", rev, newRev), "MCP")
		s.hub.Broadcast("decks")
		return ok(map[string]any{"ok": true, "from": rev, "rev": newRev})

	// -------------------------------------------------------------- 组会
	case "meeting_list":
		list, err := s.st.Meetings()
		if err != nil {
			return fail(err.Error())
		}
		return ok(list)

	case "meeting_current":
		list, err := s.st.Meetings()
		if err != nil {
			return fail(err.Error())
		}
		for _, m := range list {
			if m.State == "upcoming" {
				return ok(m)
			}
		}
		return ok(map[string]string{"state": "none"})

	case "meeting_read":
		id := a.str("id")
		list, err := s.st.Meetings()
		if err != nil {
			return fail(err.Error())
		}
		for _, m := range list {
			if m.ID == id {
				return ok(m)
			}
		}
		return fail("没有这个组会：" + id)

	case "meeting_skip":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		if err := s.st.SetPeriodState(id, "archived"); err != nil {
			return fail(err.Error())
		}
		s.hub.Broadcast("meetings")
		return ok(map[string]string{"ok": "true"})

	case "meeting_reschedule":
		id, date := a.str("id"), a.str("date")
		if id == "" || date == "" {
			return fail("id 和 date 必填")
		}
		if _, err := time.ParseInLocation("2006-01-02", date, store.CST); err != nil {
			return fail("date 格式要 YYYY-MM-DD")
		}
		if err := s.st.SetPeriodAt(id, date); err != nil {
			return fail(err.Error())
		}
		s.hub.Broadcast("meetings")
		return ok(map[string]string{"ok": "true"})

	// -------------------------------------------------------------- 人工日志
	case "note_append":
		content := a.str("content")
		if content == "" {
			content = a.str("text") // 兼容旧参数名
		}
		if content == "" {
			return fail("content 必填")
		}
		id, err := s.st.AddNote(a.str("period_id"), a.str("title"), content)
		if err != nil {
			return fail(err.Error())
		}
		s.st.AddActivity("edit", "日志", a.str("title"), "MCP")
		s.hub.Broadcast("notes")
		return ok(map[string]any{"ok": true, "id": id})

	case "note_list":
		list, err := s.st.Notes(a.str("period_id"), 200)
		if err != nil {
			return fail(err.Error())
		}
		query := strings.ToLower(a.str("query"))
		if query != "" {
			filtered := []model.Journal{}
			for _, n := range list {
				if strings.Contains(strings.ToLower(n.Title+n.Content), query) {
					filtered = append(filtered, n)
				}
			}
			list = filtered
		}
		return ok(list)

	case "note_read":
		id, err := strconv.ParseInt(a.str("id"), 10, 64)
		if err != nil {
			return fail("日志 id 必须是数字")
		}
		n, err := s.st.NoteByID(id)
		if err != nil {
			return fail("没有这条日志：" + a.str("id"))
		}
		return ok(n)

	case "note_update":
		id, err := strconv.ParseInt(a.str("id"), 10, 64)
		if err != nil {
			return fail("日志 id 必须是数字")
		}
		if err := s.st.UpdateNote(id, a.str("period_id"), a.str("title"), a.str("content")); err != nil {
			return fail(err.Error())
		}
		s.hub.Broadcast("notes")
		return ok(map[string]bool{"ok": true})

	case "note_delete":
		id, err := strconv.ParseInt(a.str("id"), 10, 64)
		if err != nil {
			return fail("日志 id 必须是数字")
		}
		if err := s.st.DeleteNote(id); err != nil {
			return fail(err.Error())
		}
		s.hub.Broadcast("notes")
		return ok(map[string]bool{"ok": true})

	case "meeting_attach":
		kind, id, pid := a.str("kind"), a.str("id"), a.str("period_id")
		if kind == "" || id == "" || pid == "" {
			return fail("kind / id / period_id 必填")
		}
		switch kind {
		case "deck":
			if err := s.st.SetDeckPeriod(id, pid); err != nil {
				return fail(err.Error())
			}
		case "file":
			if err := s.st.SetFilePeriod(id, pid); err != nil {
				return fail(err.Error())
			}
		case "note":
			nid, err := strconv.ParseInt(id, 10, 64)
			if err != nil {
				return fail("note 的 id 必须是数字")
			}
			if err := s.st.SetNotePeriod(nid, pid); err != nil {
				return fail(err.Error())
			}
		default:
			return fail("kind 只能是 deck / file / note")
		}
		s.hub.Broadcast("meetings")
		return ok(map[string]string{"ok": "true"})

	case "meeting_files":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		list, err := s.st.FilesByPeriod(id)
		if err != nil {
			return fail(err.Error())
		}
		return ok(list)

	case "meeting_archive":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		list, err := s.st.FilesByPeriod(id)
		if err != nil {
			return fail(err.Error())
		}
		if len(list) == 0 {
			return fail("这次组会还没有材料")
		}
		return fmt.Sprintf("材料：%d 个\n下载地址：%s/api/meetings/%s/archive", len(list), base, id), false

	case "meeting_materials":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		m, err := s.st.PeriodMaterials(id)
		if err != nil {
			return fail(err.Error())
		}
		return ok(m)

	case "meeting_state":
		id, state := a.str("id"), a.str("state")
		valid := map[string]bool{"upcoming": true, "paused": true, "skipped": true, "archived": true}
		if !valid[state] {
			return fail("state 只能是 upcoming / paused / skipped / archived")
		}
		if err := s.st.SetPeriodState(id, state); err != nil {
			return fail(err.Error())
		}
		s.hub.Broadcast("meetings")
		return ok(map[string]bool{"ok": true})

	case "meeting_pause":
		v := "0"
		if a.bool("paused") {
			v = "1"
		}
		if err := s.st.SetSetting("meeting_paused", v); err != nil {
			return fail(err.Error())
		}
		return ok(map[string]any{"ok": true, "paused": v == "1"})

	case "lib_list":
		kind := a.str("kind")
		query := strings.ToLower(a.str("query"))
		limit := a.num("limit", 30)
		if limit <= 0 {
			limit = 30
		}
		if limit > 100 {
			limit = 100
		}
		match := func(parts ...string) bool {
			if query == "" {
				return true
			}
			return strings.Contains(strings.ToLower(strings.Join(parts, " ")), query)
		}
		out := []map[string]any{}
		if kind == "" || kind == "deck" {
			decks, err := s.st.Decks()
			if err != nil {
				return fail(err.Error())
			}
			for _, d := range decks {
				if len(out) >= limit || !match(d.Name, d.Note) {
					continue
				}
				out = append(out, map[string]any{
					"kind": "deck", "id": d.ID, "title": d.Name, "date": d.Date,
					"note": d.Note, "pages": d.Pages, "rev": d.Rev,
				})
			}
		}
		if kind == "" || kind == "file" {
			files, err := s.st.Files()
			if err != nil {
				return fail(err.Error())
			}
			for _, f := range files {
				if len(out) >= limit || !match(f.Name, f.Mount) {
					continue
				}
				out = append(out, map[string]any{
					"kind": "file", "id": f.ID, "title": f.Name, "date": f.Date,
					"note": f.Mount, "size": f.Size, "url": f.URL,
				})
			}
		}
		if kind == "" || kind == "note" || kind == "log" {
			notes, err := s.st.Notes("", limit*2)
			if err != nil {
				return fail(err.Error())
			}
			for _, n := range notes {
				if len(out) >= limit || !match(n.Title, n.Content) {
					continue
				}
				out = append(out, map[string]any{
					"kind": "note", "id": n.ID, "title": n.Title, "date": n.T, "period_id": n.PeriodID,
				})
			}
		}
		return ok(out)

	case "lib_read":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		switch {
		case strings.HasPrefix(id, "d_"):
			doc, err := s.st.DeckDoc(id)
			if err != nil {
				return fail(err.Error())
			}
			return ok(map[string]any{"kind": "deck", "doc": doc})
		case strings.HasPrefix(id, "f_"):
			files, err := s.st.Files()
			if err != nil {
				return fail(err.Error())
			}
			for _, f := range files {
				if f.ID == id {
					return ok(map[string]any{"kind": "file", "file": f})
				}
			}
			return fail("没有这个文件：" + id)
		}
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return fail("id 认不出来：deck 是 d_ 开头，文件是 f_ 开头，日志是数字")
		}
		note, err := s.st.NoteByID(n)
		if err != nil {
			return fail("没有这条日志：" + id)
		}
		return ok(map[string]any{"kind": "note", "note": note})

	case "file_list":
		list, err := s.st.Files()
		if err != nil {
			return fail(err.Error())
		}
		return ok(list)

	case "file_upload":
		name, b64 := a.str("name"), a.str("content_base64")
		if name == "" || b64 == "" {
			return fail("name 和 content_base64 必填")
		}
		if i := strings.Index(b64, ","); strings.HasPrefix(b64, "data:") && i > 0 {
			b64 = b64[i+1:]
		}
		data, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return fail("content_base64 解码失败")
		}
		if len(data) > 64<<20 {
			return fail("文件不能超过 64MB")
		}
		id, err := s.saveFile(name, a.str("mount"), data)
		if err != nil {
			return fail(err.Error())
		}
		return ok(map[string]string{"id": id})

	case "file_upload_ticket":
		name := a.str("name")
		if name == "" {
			return fail("name 必填")
		}
		mount := a.str("mount")
		if mount == "" {
			mount = "未分类"
		}
		ticket, exp := s.auth.SignTicket(name, mount, auth.TicketTTL)
		link := base + "/api/upload?ticket=" + ticket
		return fmt.Sprintf("上传地址（10 分钟内有效，到期 %s）：\n%s\n\n在 shell 里执行，字节不经过模型：\n"+
			"curl -X PUT --data-binary @\"<本地文件路径>\" \"%s\"\n\n返回里带文件 id 和下载地址。",
			exp.In(store.CST).Format("2006-01-02 15:04"), link, link), false

	case "file_delete":
		id := a.str("id")
		if id == "" {
			return fail("id 必填")
		}
		if _, p, err := s.st.FilePath(id); err == nil && p != "" {
			_ = os.Remove(p)
		}
		if err := s.st.DeleteFile(id); err != nil {
			return fail(err.Error())
		}
		s.hub.Broadcast("files")
		return ok(map[string]string{"ok": "true"})

	// -------------------------------------------------------------- Agent / 摘要
	case "agent_status":
		list, err := s.st.Sessions()
		if err != nil {
			return fail(err.Error())
		}
		state := "idle"
		rank := map[string]int{"work": 4, "wait": 3, "err": 2, "done": 1, "idle": 0}
		for _, x := range list {
			if rank[x.State] > rank[state] {
				state = x.State
			}
		}
		return ok(map[string]any{"state": state, "sessions": list})

	case "agent_sessions":
		list, err := s.st.Sessions()
		if err != nil {
			return fail(err.Error())
		}
		return ok(list)

	case "sys_digest", "meeting_digest":
		b, err := s.st.Bootstrap()
		if err != nil {
			return fail(err.Error())
		}
		rangeKey := a.str("range")
		if name == "meeting_digest" || rangeKey == "" {
			rangeKey = "meeting"
		}
		d := digest.Build(b, rangeKey)
		return ok(d)
	}

	return fail("未知工具：" + name)
}

// exportDeck 把 deck 拼成一个自带样式的单文件 HTML，存进文件库。
func (s *Server) exportDeck(id string) (string, bool) {
	if id == "" {
		return "id 必填", true
	}
	doc, err := s.st.DeckDoc(id)
	if err != nil {
		return err.Error(), true
	}
	if len(doc.Pages) == 0 {
		return "这份 deck 还没有页", true
	}

	var css strings.Builder
	for _, name := range []string{"assets/css/tokens.css", "assets/css/deck.css"} {
		if b, err := fs.ReadFile(s.web, name); err == nil {
			css.Write(b)
			css.WriteString("\n")
		}
	}

	var pages strings.Builder
	kept := 0
	for _, p := range doc.Pages {
		// 隐藏页只在编辑时保留，导出给别人看时直接跳过
		if deckPageHidden(p.HTML) {
			continue
		}
		pages.WriteString(p.HTML)
		pages.WriteString("\n")
		kept++
	}
	if kept == 0 {
		return "所有页都标记为隐藏，没有可导出的页", true
	}

	html := "<!DOCTYPE html>\n<html lang=\"zh-CN\" data-theme=\"default\">\n<head>\n" +
		"<meta charset=\"utf-8\">\n" +
		"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n" +
		"<title>" + htmlEscape(doc.Name) + "</title>\n" +
		"<style>" + css.String() + "</style>\n" +
		"<style>" + doc.Styles + "</style>\n" +
		"</head>\n<body>\n<div class=\"viewer\">\n" + pages.String() + "</div>\n</body>\n</html>\n"

	name := safeFileName(doc.Name) + ".html"
	fileID, err := s.saveFile(name, "导出", []byte(html))
	if err != nil {
		return err.Error(), true
	}
	s.st.AddActivity("deck", doc.Name, "导出 HTML", "MCP")
	return fmt.Sprintf("已导出：%s\n文件 id：%s\n下载地址：/api/files/%s?dl=1", name, fileID, fileID), false
}

// deckPageHidden 判断一页是否被标记为隐藏：只看 section 起始标签上的 data-hidden。
func deckPageHidden(html string) bool {
	end := strings.Index(html, ">")
	if end < 0 {
		return false
	}
	return strings.Contains(html[:end], "data-hidden")
}

// saveFile 与上传接口共用一套落盘规则。
func (s *Server) saveFile(name, mount string, data []byte) (string, error) {
	return s.writeUpload(name, mount, "MCP", data)
}

func excerpt(html string, n int) string {
	text := html
	if i := strings.Index(text, ">"); i >= 0 {
		text = text[i+1:]
	}
	text = strings.NewReplacer("<", " ", ">", " ", "\n", " ", "\t", " ").Replace(text)
	text = strings.Join(strings.Fields(text), " ")
	r := []rune(text)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return text
}

func htmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;").Replace(s)
}

func safeFileName(s string) string {
	bad := []string{"\\", "/", ":", "*", "?", "\"", "<", ">", "|"}
	for _, b := range bad {
		s = strings.ReplaceAll(s, b, "_")
	}
	if s == "" {
		s = "deck"
	}
	return s
}

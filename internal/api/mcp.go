package api

import (
	"encoding/json"
	"io"
	"net/http"

	"researchd/internal/digest"
)

// MCP 只用一个 server，工具按前缀分组：task_ / deck_ / meeting_ / agent_ / file_ / project_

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
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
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
				"name":    "researchd",
				"version": "0.1.0",
			},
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
		text, isErr := s.callTool(p.Name, p.Arguments)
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
	tool := func(name, desc string, props map[string]any, required ...string) map[string]any {
		schema := map[string]any{"type": "object", "properties": props}
		if len(required) > 0 {
			schema["required"] = required
		}
		return map[string]any{"name": name, "description": desc, "inputSchema": schema}
	}

	return []map[string]any{
		tool("project_list", "列出所有课题", map[string]any{}),
		tool("task_list", "列出任务，可按课题过滤", map[string]any{"project_id": str("课题 id，留空为全部")}),
		tool("task_create", "新建任务", map[string]any{
			"project_id": str("课题 id"), "title": str("任务标题"),
			"due": str("截止日 YYYY-MM-DD"), "tag": str("标签"),
		}, "project_id", "title"),
		tool("task_update", "修改任务状态", map[string]any{
			"id": str("任务 id"), "status": str("todo / doing / done"),
		}, "id", "status"),
		tool("task_timeline", "读取任务的进展时间线", map[string]any{"id": str("任务 id")}),
		tool("deck_list", "列出演示文稿", map[string]any{}),
		tool("deck_read", "读取一份 deck 的所有页", map[string]any{"id": str("deck id")}, "id"),
		tool("deck_write_page", "给 deck 追加一页", map[string]any{
			"id": str("deck id"), "html": str("页面 HTML"), "notes": str("讲稿"),
		}, "id", "html"),
		tool("meeting_current", "当前/下一次组会", map[string]any{}),
		tool("meeting_digest", "生成组会摘要", map[string]any{}),
		tool("agent_status", "Agent 汇总状态", map[string]any{}),
		tool("agent_sessions", "列出 Agent 会话", map[string]any{}),
		tool("file_list", "列出文件库", map[string]any{}),
		tool("digest", "生成摘要", map[string]any{"range": str("today / week / meeting")}),
	}
}

func (s *Server) callTool(name string, args json.RawMessage) (string, bool) {
	var a map[string]string
	if len(args) > 0 {
		_ = json.Unmarshal(args, &a)
	}
	ok := func(v any) (string, bool) {
		b, _ := json.MarshalIndent(v, "", "  ")
		return string(b), false
	}
	fail := func(msg string) (string, bool) { return msg, true }

	switch name {
	case "project_list":
		list, err := s.st.Projects()
		if err != nil {
			return fail(err.Error())
		}
		return ok(list)

	case "task_list":
		list, err := s.st.Tasks()
		if err != nil {
			return fail(err.Error())
		}
		if pid := a["project_id"]; pid != "" {
			filtered := list[:0]
			for _, t := range list {
				if t.PID == pid {
					filtered = append(filtered, t)
				}
			}
			list = filtered
		}
		return ok(list)

	case "task_create":
		if a["project_id"] == "" || a["title"] == "" {
			return fail("project_id 和 title 必填")
		}
		t, err := s.st.CreateTask(a["project_id"], a["title"], a["due"], a["tag"])
		if err != nil {
			return fail(err.Error())
		}
		s.st.AddEvent("task", t.Title, "AI 新建任务："+t.Title, "MCP", "")
		s.hub.Broadcast("tasks")
		return ok(t)

	case "task_update":
		if a["id"] == "" || a["status"] == "" {
			return fail("id 和 status 必填")
		}
		if err := s.st.SetTaskStatus(a["id"], a["status"]); err != nil {
			return fail(err.Error())
		}
		s.st.AddActivity("task", s.st.TaskTitle(a["id"]), "MCP 改为 "+a["status"], "MCP")
		s.hub.Broadcast("tasks")
		return ok(map[string]string{"ok": "true"})

	case "task_timeline":
		return fail("时间线按任务聚合，请用 task_list 读取当前状态")

	case "deck_list":
		list, err := s.st.Decks()
		if err != nil {
			return fail(err.Error())
		}
		return ok(list)

	case "deck_read":
		if a["id"] == "" {
			return fail("id 必填")
		}
		pages, err := s.st.DeckPages(a["id"])
		if err != nil {
			return fail(err.Error())
		}
		return ok(pages)

	case "deck_write_page":
		if a["id"] == "" || a["html"] == "" {
			return fail("id 和 html 必填")
		}
		if err := s.st.AddDeckPage(a["id"], a["html"], a["notes"]); err != nil {
			return fail(err.Error())
		}
		s.st.AddEvent("deck", a["id"], "AI 追加一页", "MCP", "is-done")
		s.hub.Broadcast("decks")
		return ok(map[string]string{"ok": "true"})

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

	case "meeting_digest", "digest":
		b, err := s.st.Bootstrap()
		if err != nil {
			return fail(err.Error())
		}
		rangeKey := a["range"]
		if name == "meeting_digest" || rangeKey == "" {
			rangeKey = "meeting"
		}
		d := digest.Build(b, rangeKey)
		return ok(d)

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

	case "file_list":
		list, err := s.st.Files()
		if err != nil {
			return fail(err.Error())
		}
		return ok(list)
	}

	return fail("未知工具：" + name)
}

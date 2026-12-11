package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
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

func mcpOK(v any) (string, bool) {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b), false
}

func mcpFail(msg string) (string, bool) { return msg, true }

func mcpStr(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func mcpNum(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func mcpBool(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func mcpTool(name, desc string, props map[string]any, required ...string) map[string]any {
	schema := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		schema["required"] = required
	}
	return map[string]any{"name": name, "description": desc, "inputSchema": schema}
}

var mcpDispatch = map[string]func(*Server, string, args, string) (string, bool){
	"project_list":       (*Server).mcpSys,
	"agent_sessions":     (*Server).mcpAgent,
	"agent_status":       (*Server).mcpAgent,
	"deck_create":        (*Server).mcpDeck,
	"deck_delete":        (*Server).mcpDeck,
	"deck_diff":          (*Server).mcpDeck,
	"deck_export":        (*Server).mcpDeck,
	"deck_history":       (*Server).mcpDeck,
	"deck_list":          (*Server).mcpDeck,
	"deck_notes":         (*Server).mcpDeck,
	"deck_read":          (*Server).mcpDeck,
	"deck_restore":       (*Server).mcpDeck,
	"deck_slide_delete":  (*Server).mcpDeck,
	"deck_slide_read":    (*Server).mcpDeck,
	"deck_slide_write":   (*Server).mcpDeck,
	"deck_slides":        (*Server).mcpDeck,
	"deck_update":        (*Server).mcpDeck,
	"file_delete":        (*Server).mcpFile,
	"file_list":          (*Server).mcpFile,
	"file_upload":        (*Server).mcpFile,
	"file_upload_ticket": (*Server).mcpFile,
	"lib_list":           (*Server).mcpLib,
	"lib_read":           (*Server).mcpLib,
	"meeting_archive":    (*Server).mcpMeeting,
	"meeting_attach":     (*Server).mcpMeeting,
	"meeting_digest":     (*Server).mcpAgent,
	"meeting_files":      (*Server).mcpMeeting,
	"meeting_list":       (*Server).mcpMeeting,
	"meeting_materials":  (*Server).mcpMeeting,
	"meeting_pause":      (*Server).mcpMeeting,
	"meeting_read":       (*Server).mcpMeeting,
	"meeting_reschedule": (*Server).mcpMeeting,
	"meeting_skip":       (*Server).mcpMeeting,
	"meeting_state":      (*Server).mcpMeeting,
	"note_append":        (*Server).mcpNote,
	"note_delete":        (*Server).mcpNote,
	"note_list":          (*Server).mcpNote,
	"note_read":          (*Server).mcpNote,
	"note_update":        (*Server).mcpNote,
	"reminder_cancel":    (*Server).mcpReminder,
	"reminder_create":    (*Server).mcpReminder,
	"reminder_list":      (*Server).mcpReminder,
	"sys_digest":         (*Server).mcpAgent,
	"sys_guide":          (*Server).mcpSys,
	"task_archive":       (*Server).mcpTask,
	"task_create":        (*Server).mcpTask,
	"task_edit":          (*Server).mcpTask,
	"task_get":           (*Server).mcpTask,
	"task_list":          (*Server).mcpTask,
	"task_note_add":      (*Server).mcpTask,
	"task_notes":         (*Server).mcpTask,
	"task_today":         (*Server).mcpTask,
	"task_update":        (*Server).mcpTask,
}

func mcpTools() []map[string]any {
	out := []map[string]any{}
	out = append(out, mcpToolsSys()...)
	out = append(out, mcpToolsTask()...)
	out = append(out, mcpToolsReminder()...)
	out = append(out, mcpToolsDeck()...)
	out = append(out, mcpToolsMeeting()...)
	out = append(out, mcpToolsNote()...)
	out = append(out, mcpToolsLib()...)
	out = append(out, mcpToolsFile()...)
	out = append(out, mcpToolsAgent()...)
	return out
}

func (s *Server) callTool(name string, raw json.RawMessage, base string) (string, bool) {
	var a args
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &a)
	}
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
	if h, ok := mcpDispatch[name]; ok {
		return h(s, name, a, base)
	}
	return mcpFail("未知工具：" + name)
}

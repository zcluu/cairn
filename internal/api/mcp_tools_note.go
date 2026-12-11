package api

import (
	"researchd/internal/model"
	"strconv"
	"strings"
)

func mcpToolsNote() []map[string]any {
	return []map[string]any{
		// ---------------------------------------------------------- 人工日志
		mcpTool("note_append", "记一条人工/组会日志（有正文，不再是事件流水）。可传 period_id 挂到某次组会，project_id 归到课题", map[string]any{
			"title": mcpStr("标题，可留空"), "content": mcpStr("正文，支持 Markdown"),
			"period_id":  mcpStr("可选，挂到哪个组会时段 id"),
			"project_id": mcpStr("可选，归到哪个课题；留空归第一个课题"),
		}, "content"),
		mcpTool("note_list", "列出人工日志，可按组会时段过滤", map[string]any{
			"period_id": mcpStr("可选，只看某个组会时段"),
			"query":     mcpStr("可选，按标题/正文关键词过滤"),
		}),
		mcpTool("note_read", "按 id 读一条日志的正文", map[string]any{
			"id": mcpStr("日志 id（数字）"),
		}, "id"),
		mcpTool("note_update", "改一条日志的标题、正文、所属组会或课题", map[string]any{
			"id": mcpStr("日志 id"), "title": mcpStr("新标题"), "content": mcpStr("新正文"), "period_id": mcpStr("组会 id，空串表示不挂"),
			"project_id": mcpStr("课题 id；留空保持原归属"),
		}, "id"),
		mcpTool("note_delete", "删除一条日志", map[string]any{
			"id": mcpStr("日志 id"),
		}, "id"),
	}
}

func (s *Server) mcpNote(name string, a args, base string) (string, bool) {
	switch name {
	// -------------------------------------------------------------- 人工日志
	case "note_append":
		content := a.str("content")
		if content == "" {
			content = a.str("text") // 兼容旧参数名
		}
		if content == "" {
			return mcpFail("content 必填")
		}
		id, err := s.st.AddNote(a.str("period_id"), a.str("project_id"), a.str("title"), content)
		if err != nil {
			return mcpFail(err.Error())
		}
		s.st.AddActivity("edit", "日志", a.str("title"), "MCP")
		s.hub.Broadcast("notes")
		return mcpOK(map[string]any{"ok": true, "id": id})

	case "note_list":
		list, err := s.st.Notes(a.str("period_id"), 200)
		if err != nil {
			return mcpFail(err.Error())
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
		return mcpOK(list)

	case "note_read":
		id, err := strconv.ParseInt(a.str("id"), 10, 64)
		if err != nil {
			return mcpFail("日志 id 必须是数字")
		}
		n, err := s.st.NoteByID(id)
		if err != nil {
			return mcpFail("没有这条日志：" + a.str("id"))
		}
		return mcpOK(n)

	case "note_update":
		id, err := strconv.ParseInt(a.str("id"), 10, 64)
		if err != nil {
			return mcpFail("日志 id 必须是数字")
		}
		pid := a.str("project_id")
		if pid == "" {
			if n, err := s.st.NoteByID(id); err == nil {
				pid = n.PID
			}
		}
		if err := s.st.UpdateNote(id, a.str("period_id"), pid, a.str("title"), a.str("content")); err != nil {
			return mcpFail(err.Error())
		}
		s.hub.Broadcast("notes")
		return mcpOK(map[string]bool{"ok": true})

	case "note_delete":
		id, err := strconv.ParseInt(a.str("id"), 10, 64)
		if err != nil {
			return mcpFail("日志 id 必须是数字")
		}
		if err := s.st.DeleteNote(id); err != nil {
			return mcpFail(err.Error())
		}
		s.hub.Broadcast("notes")
		return mcpOK(map[string]bool{"ok": true})
	}
	return mcpFail("未知工具：" + name)
}

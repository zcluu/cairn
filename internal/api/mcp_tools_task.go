package api

import (
	"fmt"
	"researchd/internal/model"
	"researchd/internal/store"
	"strings"
)

func mcpToolsTask() []map[string]any {
	return []map[string]any{
		// ---------------------------------------------------------- 任务
		mcpTool("task_today", "今天该做什么：逾期、今日到期、进行中的任务和统计", map[string]any{}),
		mcpTool("task_list", "列出任务，可按课题、状态、关键词、截止日过滤", map[string]any{
			"project_id":       mcpStr("课题 id，留空为全部"),
			"status":           mcpStr("todo / doing / done，多个用逗号分隔"),
			"query":            mcpStr("按标题、标签、说明模糊搜索"),
			"due_before":       mcpStr("只看截止日早于该日期的任务 YYYY-MM-DD"),
			"include_done":     mcpBool("是否包含已完成，默认 false"),
			"include_archived": mcpBool("是否包含已归档，默认 false"),
			"limit":            mcpNum("最多返回多少条，默认 50，最大 200"),
		}),
		mcpTool("task_get", "看单个任务的完整信息：状态、截止、优先级、说明和最近进展", map[string]any{
			"id": mcpStr("任务 id"),
		}, "id"),
		mcpTool("task_create", "新建任务", map[string]any{
			"project_id": mcpStr("课题 id"),
			"title":      mcpStr("任务标题，一句话说清要做什么"),
			"due":        mcpStr("截止日 YYYY-MM-DD，可留空"),
			"tag":        mcpStr("标签"),
			"priority":   mcpNum("优先级 0 低 / 1 普通 / 2 高 / 3 紧急，默认 1"),
			"detail":     mcpStr("补充说明或验收标准"),
		}, "project_id", "title"),
		mcpTool("task_update", "修改任务状态", map[string]any{
			"id": mcpStr("任务 id"), "status": mcpStr("todo / doing / done"),
		}, "id", "status"),
		mcpTool("task_edit", "改任务本身的信息，只传要改的字段", map[string]any{
			"id": mcpStr("任务 id"), "title": mcpStr("新标题"), "project_id": mcpStr("换课题"),
			"due": mcpStr("截止日 YYYY-MM-DD，空串表示清除"), "tag": mcpStr("标签"),
			"priority": mcpNum("优先级 0-3"), "detail": mcpStr("说明"),
		}, "id"),
		mcpTool("task_note_add", "给任务追加一条进展记录，不改状态", map[string]any{
			"id": mcpStr("任务 id"), "content": mcpStr("进展内容，写清楚做到哪一步"),
		}, "id", "content"),
		mcpTool("task_notes", "读取任务的进展时间线", map[string]any{"id": mcpStr("任务 id")}, "id"),
		mcpTool("task_archive", "归档任务（可在网页归档视图恢复）", map[string]any{
			"id": mcpStr("任务 id"), "restore": mcpBool("传 true 表示恢复"),
		}, "id"),
	}
}

func (s *Server) mcpTask(name string, a args, base string) (string, bool) {
	switch name {
	// -------------------------------------------------------------- 任务
	case "task_today":
		list, err := s.st.Tasks()
		if err != nil {
			return mcpFail(err.Error())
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
		return mcpOK(map[string]any{
			"today": today, "late": late, "due_today": due, "doing": doing,
			"counts": map[string]int{"late": len(late), "today": len(due), "doing": len(doing)},
		})

	case "task_list":
		list, err := s.st.Tasks()
		if a.bool("include_archived") {
			list, err = s.st.TasksAll()
		}
		if err != nil {
			return mcpFail(err.Error())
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
		return mcpOK(out)

	case "task_get":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		t, err := s.st.TaskByID(id)
		if err != nil {
			return mcpFail(err.Error())
		}
		notes, _ := s.st.TaskNotes(id)
		return mcpOK(map[string]any{"task": t, "notes": notes})

	case "task_create":
		pid, title := a.str("project_id"), a.str("title")
		if pid == "" || title == "" {
			return mcpFail("project_id 和 title 必填")
		}
		priority := a.num("priority", 1)
		if priority < 0 || priority > 3 {
			return mcpFail("priority 取 0-3")
		}
		t, err := s.st.CreateTaskEx(pid, title, a.str("due"), a.str("tag"), a.str("detail"), priority)
		if err != nil {
			return mcpFail(err.Error())
		}
		s.st.AddEvent("task", t.Title, "AI 新建任务："+t.Title, "MCP", "")
		s.st.AddActivity("task", t.Title, "MCP 新建", "MCP")
		s.hub.Broadcast("tasks")
		return mcpOK(t)

	case "task_update":
		id, status := a.str("id"), a.str("status")
		if id == "" || status == "" {
			return mcpFail("id 和 status 必填")
		}
		if status != "todo" && status != "doing" && status != "done" {
			return mcpFail("status 只能是 todo / doing / done")
		}
		if err := s.st.SetTaskStatus(id, status); err != nil {
			return mcpFail(err.Error())
		}
		s.st.AddTaskNote(id, "状态改为 "+status)
		s.st.AddActivity("task", s.st.TaskTitle(id), "MCP 改为 "+status, "MCP")
		s.hub.Broadcast("tasks")
		return mcpOK(map[string]string{"ok": "true"})

	case "task_edit":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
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
			return mcpFail(err.Error())
		}
		t, err := s.st.TaskByID(id)
		if err != nil {
			return mcpFail(err.Error())
		}
		s.hub.Broadcast("tasks")
		return mcpOK(t)

	case "task_note_add":
		id, content := a.str("id"), a.str("content")
		if id == "" || content == "" {
			return mcpFail("id 和 content 必填")
		}
		if err := s.st.AddTaskNote(id, content); err != nil {
			return mcpFail(err.Error())
		}
		s.st.AddActivity("task", s.st.TaskTitle(id), "进展："+content, "MCP")
		s.hub.Broadcast("tasks")
		return mcpOK(map[string]string{"ok": "true"})

	case "task_timeline":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		notes, err := s.st.TaskNotes(id)
		if err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(notes)

	case "task_notes":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		notes, err := s.st.TaskNotes(id)
		if err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(notes)

	case "task_archive":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		on := !a.bool("restore")
		if err := s.st.ArchiveTask(id, on); err != nil {
			return mcpFail(err.Error())
		}
		s.hub.Broadcast("tasks")
		word := "归档"
		if !on {
			word = "恢复"
		}
		return mcpOK(map[string]string{"ok": word})
	}
	return mcpFail("未知工具：" + name)
}

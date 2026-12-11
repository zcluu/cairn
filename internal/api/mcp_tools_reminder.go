package api

import (
	"researchd/internal/store"
	"time"
)

func mcpToolsReminder() []map[string]any {
	return []map[string]any{
		// ---------------------------------------------------------- 提醒
		mcpTool("reminder_create", "创建定时提醒，到点走钉钉 / 邮件", map[string]any{
			"content": mcpStr("提醒内容"),
			"fire_at": mcpStr("首次触发，北京时间 YYYY-MM-DD HH:MM"),
			"repeat":  mcpStr("once / daily / weekly / monthly，默认 once"),
			"task_id": mcpStr("可选，关联的任务 id"),
		}, "content", "fire_at"),
		mcpTool("reminder_list", "查看提醒及下次触发时间", map[string]any{
			"status": mcpStr("pending / done / cancelled，留空为全部"),
		}),
		mcpTool("reminder_cancel", "取消一条提醒", map[string]any{"id": mcpStr("提醒 id")}, "id"),
	}
}

func (s *Server) mcpReminder(name string, a args, base string) (string, bool) {
	switch name {
	// -------------------------------------------------------------- 提醒
	case "reminder_create":
		content, fireAt := a.str("content"), a.str("fire_at")
		if content == "" || fireAt == "" {
			return mcpFail("content 和 fire_at 必填")
		}
		if _, err := time.ParseInLocation(store.ReminderTime, fireAt, store.CST); err != nil {
			return mcpFail("fire_at 格式要 YYYY-MM-DD HH:MM")
		}
		repeat := a.str("repeat")
		if repeat != "" && repeat != "once" && repeat != "daily" && repeat != "weekly" && repeat != "monthly" {
			return mcpFail("repeat 只能是 once / daily / weekly / monthly")
		}
		r, err := s.st.CreateReminder(content, fireAt, repeat, a.str("task_id"))
		if err != nil {
			return mcpFail(err.Error())
		}
		s.st.AddActivity("reminder", content, "设定 "+fireAt, "MCP")
		return mcpOK(r)

	case "reminder_list":
		list, err := s.st.Reminders(a.str("status"))
		if err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(list)

	case "reminder_cancel":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		if err := s.st.CancelReminder(id); err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(map[string]string{"ok": "true"})
	}
	return mcpFail("未知工具：" + name)
}

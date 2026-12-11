package api

import (
	"fmt"
	"researchd/internal/store"
	"time"
)

func mcpToolsMeeting() []map[string]any {
	return []map[string]any{
		// ---------------------------------------------------------- 组会
		mcpTool("meeting_list", "列出组会时段", map[string]any{}),
		mcpTool("meeting_read", "读取一次组会的详情和材料清单", map[string]any{
			"id": mcpStr("组会 id"),
		}, "id"),
		mcpTool("meeting_skip", "跳过这次组会", map[string]any{"id": mcpStr("组会 id")}, "id"),
		mcpTool("meeting_reschedule", "改组会时间", map[string]any{
			"id": mcpStr("组会 id"), "date": mcpStr("新日期 YYYY-MM-DD"),
		}, "id", "date"),
		mcpTool("meeting_attach", "把 deck 或文件挂到某次组会", map[string]any{
			"kind": mcpStr("deck / file"), "id": mcpStr("对象 id"), "period_id": mcpStr("组会 id"),
		}, "kind", "id", "period_id"),
		mcpTool("meeting_files", "列出某次组会挂着的材料", map[string]any{
			"id": mcpStr("组会 id"),
		}, "id"),
		mcpTool("meeting_archive", "把一次组会的材料打包成 zip，返回下载地址；同时带上该时段的日志正文", map[string]any{
			"id": mcpStr("组会 id"),
		}, "id"),
		mcpTool("meeting_materials", "一次组会的全部资料：deck、日志正文、文件。做 PPT 前先用它确认时间范围内的材料", map[string]any{
			"id": mcpStr("组会 id"),
		}, "id"),
		mcpTool("meeting_state", "手动设置一次组会状态：upcoming / paused / skipped / archived", map[string]any{
			"id": mcpStr("组会 id"), "state": mcpStr("目标状态"),
		}, "id", "state"),
		mcpTool("meeting_pause", "暂停/恢复自动排期。暂停后不再补新时段，已有时段不受影响", map[string]any{
			"paused": mcpBool("true 暂停，false 恢复"),
		}, "paused"),
	}
}

func (s *Server) mcpMeeting(name string, a args, base string) (string, bool) {
	switch name {
	// -------------------------------------------------------------- 组会
	case "meeting_list":
		list, err := s.st.Meetings()
		if err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(list)

	case "meeting_current":
		list, err := s.st.Meetings()
		if err != nil {
			return mcpFail(err.Error())
		}
		for _, m := range list {
			if m.State == "upcoming" {
				return mcpOK(m)
			}
		}
		return mcpOK(map[string]string{"state": "none"})

	case "meeting_read":
		id := a.str("id")
		list, err := s.st.Meetings()
		if err != nil {
			return mcpFail(err.Error())
		}
		for _, m := range list {
			if m.ID == id {
				return mcpOK(m)
			}
		}
		return mcpFail("没有这个组会：" + id)

	case "meeting_skip":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		if err := s.st.SetPeriodState(id, "skipped"); err != nil {
			return mcpFail(err.Error())
		}
		// 跳过就顺延：挂在这场上的任务回到各课题的下一场
		if err := s.st.RolloverTasks(id); err != nil {
			return mcpFail(err.Error())
		}
		s.hub.Broadcast("meetings")
		s.hub.Broadcast("tasks")
		return mcpOK(map[string]string{"ok": "true"})

	case "meeting_reschedule":
		id, date := a.str("id"), a.str("date")
		if id == "" || date == "" {
			return mcpFail("id 和 date 必填")
		}
		if _, err := time.ParseInLocation("2006-01-02", date, store.CST); err != nil {
			return mcpFail("date 格式要 YYYY-MM-DD")
		}
		newID, err := s.st.SetPeriodAt(id, date)
		if err != nil {
			return mcpFail(err.Error())
		}
		s.hub.Broadcast("meetings")
		return mcpOK(map[string]string{"ok": "true", "id": newID})

	case "meeting_attach":
		kind, id, pid := a.str("kind"), a.str("id"), a.str("period_id")
		if kind == "" || id == "" || pid == "" {
			return mcpFail("kind / id / period_id 必填")
		}
		if err := s.st.AttachToPeriod(kind, id, pid); err != nil {
			return mcpFail(err.Error())
		}
		s.hub.Broadcast("meetings")
		return mcpOK(map[string]string{"ok": "true"})

	case "meeting_files":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		list, err := s.st.FilesByPeriod(id)
		if err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(list)

	case "meeting_archive":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		list, err := s.st.FilesByPeriod(id)
		if err != nil {
			return mcpFail(err.Error())
		}
		if len(list) == 0 {
			return mcpFail("这次组会还没有材料")
		}
		return fmt.Sprintf("材料：%d 个\n下载地址：%s/api/meetings/%s/archive", len(list), base, id), false

	case "meeting_materials":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		m, err := s.st.PeriodMaterials(id)
		if err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(m)

	case "meeting_state":
		id, state := a.str("id"), a.str("state")
		valid := map[string]bool{"upcoming": true, "paused": true, "skipped": true, "archived": true}
		if !valid[state] {
			return mcpFail("state 只能是 upcoming / paused / skipped / archived")
		}
		if err := s.st.SetPeriodState(id, state); err != nil {
			return mcpFail(err.Error())
		}
		if state == "skipped" || state == "paused" {
			if err := s.st.RolloverTasks(id); err != nil {
				return mcpFail(err.Error())
			}
			s.hub.Broadcast("tasks")
		}
		s.hub.Broadcast("meetings")
		return mcpOK(map[string]bool{"ok": true})

	case "meeting_pause":
		v := "0"
		if a.bool("paused") {
			v = "1"
		}
		if err := s.st.SetSetting("meeting_paused", v); err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(map[string]any{"ok": true, "paused": v == "1"})
	}
	return mcpFail("未知工具：" + name)
}

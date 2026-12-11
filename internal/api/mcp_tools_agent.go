package api

import (
	"researchd/internal/digest"
)

func mcpToolsAgent() []map[string]any {
	return []map[string]any{
		// ---------------------------------------------------------- Agent / 摘要
		mcpTool("agent_status", "Agent 汇总状态（只看有哪些会话在工作，不管具体在干什么）", map[string]any{}),
		mcpTool("agent_sessions", "列出 Agent 会话", map[string]any{}),
		mcpTool("sys_digest", "生成摘要", map[string]any{"range": mcpStr("today / week / meeting")}),
	}
}

func (s *Server) mcpAgent(name string, a args, base string) (string, bool) {
	switch name {
	// -------------------------------------------------------------- Agent / 摘要
	case "agent_status":
		list, err := s.st.Sessions()
		if err != nil {
			return mcpFail(err.Error())
		}
		state := "idle"
		rank := map[string]int{"work": 4, "wait": 3, "err": 2, "done": 1, "idle": 0}
		for _, x := range list {
			if rank[x.State] > rank[state] {
				state = x.State
			}
		}
		return mcpOK(map[string]any{"state": state, "sessions": list})

	case "agent_sessions":
		list, err := s.st.Sessions()
		if err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(list)

	case "sys_digest", "meeting_digest":
		b, err := s.st.Bootstrap()
		if err != nil {
			return mcpFail(err.Error())
		}
		rangeKey := a.str("range")
		if name == "meeting_digest" || rangeKey == "" {
			rangeKey = "meeting"
		}
		d := digest.Build(b, rangeKey)
		return mcpOK(d)
	}

	return mcpFail("未知工具：" + name)
}

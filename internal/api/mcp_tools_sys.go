package api

func mcpToolsSys() []map[string]any {
	return []map[string]any{
		mcpTool("sys_guide", "说明这套工具怎么配合使用，新会话先看一次", map[string]any{}),
		mcpTool("project_list", "列出所有课题", map[string]any{}),
	}
}

func (s *Server) mcpSys(name string, a args, base string) (string, bool) {
	switch name {
	case "sys_guide":
		return mcpGuide, false

	case "project_list":
		list, err := s.st.Projects()
		if err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(list)
	}
	return mcpFail("未知工具：" + name)
}

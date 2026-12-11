package api

import (
	"strconv"
	"strings"
)

func mcpToolsLib() []map[string]any {
	return []map[string]any{
		// ---------------------------------------------------------- 统一资料
		mcpTool("lib_list", "统一列出 deck / note / 文件，带 id、标题、时间和访问地址；可按关键词过滤", map[string]any{
			"kind":  mcpStr("deck / note / file，留空为全部"),
			"query": mcpStr("按标题、备注模糊搜索"),
			"limit": mcpNum("每类最多返回多少条，默认 30，最大 100"),
		}),
		mcpTool("lib_read", "按 id 读任意一条资料：deck 给整份 HTML，note 给正文，文件给元信息和下载地址", map[string]any{
			"id": mcpStr("资料 id（deck: d_ / 文件: f_ / 日志: 数字）"),
		}, "id"),
	}
}

func (s *Server) mcpLib(name string, a args, base string) (string, bool) {
	switch name {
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
				return mcpFail(err.Error())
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
				return mcpFail(err.Error())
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
				return mcpFail(err.Error())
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
		return mcpOK(out)

	case "lib_read":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		switch {
		case strings.HasPrefix(id, "d_"):
			doc, err := s.st.DeckDoc(id)
			if err != nil {
				return mcpFail(err.Error())
			}
			return mcpOK(map[string]any{"kind": "deck", "doc": doc})
		case strings.HasPrefix(id, "f_"):
			files, err := s.st.Files()
			if err != nil {
				return mcpFail(err.Error())
			}
			for _, f := range files {
				if f.ID == id {
					return mcpOK(map[string]any{"kind": "file", "file": f})
				}
			}
			return mcpFail("没有这个文件：" + id)
		}
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return mcpFail("id 认不出来：deck 是 d_ 开头，文件是 f_ 开头，日志是数字")
		}
		note, err := s.st.NoteByID(n)
		if err != nil {
			return mcpFail("没有这条日志：" + id)
		}
		return mcpOK(map[string]any{"kind": "note", "note": note})
	}
	return mcpFail("未知工具：" + name)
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

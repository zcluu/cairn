package api

import (
	"fmt"
	"io/fs"
	"researchd/internal/model"
	"researchd/internal/store"
	"strings"
)

func mcpToolsDeck() []map[string]any {
	return []map[string]any{
		// ---------------------------------------------------------- 演示
		mcpTool("deck_list", "列出演示文稿", map[string]any{}),
		mcpTool("deck_create", "新建演示文稿", map[string]any{
			"project_id": mcpStr("课题 id，留空用第一个课题"),
			"name":       mcpStr("文稿名称"),
			"date":       mcpStr("日期 YYYY-MM-DD，默认今天"),
			"note":       mcpStr("备注"),
		}, "name"),
		mcpTool("deck_read", "读取一份 deck 的整份文档（页面 HTML + 讲稿）", map[string]any{
			"id": mcpStr("deck id"),
		}, "id"),
		mcpTool("deck_update", "改 deck 的名称、备注、日期", map[string]any{
			"id": mcpStr("deck id"), "name": mcpStr("新名称"), "note": mcpStr("备注"), "date": mcpStr("日期 YYYY-MM-DD"),
		}, "id"),
		mcpTool("deck_slides", "列出 deck 的每一页（序号、讲稿、正文摘要）", map[string]any{
			"id": mcpStr("deck id"),
		}, "id"),
		mcpTool("deck_slide_read", "读取某一页的完整 HTML 和讲稿", map[string]any{
			"id": mcpStr("deck id"), "ord": mcpNum("页码，从 1 开始"),
		}, "id", "ord"),
		mcpTool("deck_slide_write", "写一页：ord 为空或超出范围时追加到末尾", map[string]any{
			"id": mcpStr("deck id"), "ord": mcpNum("页码，0 或省略表示追加"),
			"html": mcpStr("页面 HTML，一段 <section class=\"slide\">"), "notes": mcpStr("讲稿"),
		}, "id", "html"),
		mcpTool("deck_slide_delete", "删除某一页", map[string]any{
			"id": mcpStr("deck id"), "ord": mcpNum("页码，从 1 开始"),
		}, "id", "ord"),
		mcpTool("deck_notes", "读取整份 deck 的讲稿", map[string]any{"id": mcpStr("deck id")}, "id"),
		mcpTool("deck_export", "导出为单文件 HTML，存进文件库并返回下载地址", map[string]any{
			"id": mcpStr("deck id"),
		}, "id"),
		mcpTool("deck_delete", "删除整份 deck（含所有页）", map[string]any{"id": mcpStr("deck id")}, "id"),
		mcpTool("deck_history", "看一份 deck 存过的历史版本（新的在前，最多留 50 版）", map[string]any{
			"id": mcpStr("deck id"),
		}, "id"),
		mcpTool("deck_diff", "比较两个版本：哪些页新增、删除、改写；to 留空表示和当前版本比", map[string]any{
			"id": mcpStr("deck id"), "from": mcpNum("旧版本号"), "to": mcpNum("新版本号，留空为当前"),
		}, "id", "from"),
		mcpTool("deck_restore", "把某一版恢复成最新版：会生成一个新版本，历史不丢", map[string]any{
			"id": mcpStr("deck id"), "rev": mcpNum("要恢复的版本号"),
		}, "id", "rev"),
	}
}

func (s *Server) mcpDeck(name string, a args, base string) (string, bool) {
	switch name {
	// -------------------------------------------------------------- 演示
	case "deck_list":
		list, err := s.st.Decks()
		if err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(list)

	case "deck_create":
		name := a.str("name")
		if name == "" {
			return mcpFail("name 必填")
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
			return mcpFail(err.Error())
		}
		if err := s.st.UpdateDeckMeta(d.ID, name, a.str("note"), date); err != nil {
			return mcpFail(err.Error())
		}
		s.st.AddActivity("deck", name, "MCP 新建", "MCP")
		s.hub.Broadcast("decks")
		return mcpOK(map[string]string{"id": d.ID, "name": name, "date": date})

	case "deck_read":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		doc, err := s.st.DeckDoc(id)
		if err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(doc)

	case "deck_update":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		if err := s.st.UpdateDeckMeta(id, a.str("name"), a.str("note"), a.str("date")); err != nil {
			return mcpFail(err.Error())
		}
		s.hub.Broadcast("decks")
		return mcpOK(map[string]string{"ok": "true"})

	case "deck_slides":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		doc, err := s.st.DeckDoc(id)
		if err != nil {
			return mcpFail(err.Error())
		}
		out := make([]map[string]any, 0, len(doc.Pages))
		for _, p := range doc.Pages {
			out = append(out, map[string]any{
				"ord": p.Ord, "notes": p.Notes, "excerpt": excerpt(p.HTML, 120),
			})
		}
		return mcpOK(out)

	case "deck_slide_read":
		id, ord := a.str("id"), a.num("ord", 0)
		if id == "" || ord <= 0 {
			return mcpFail("id 和 ord 必填")
		}
		doc, err := s.st.DeckDoc(id)
		if err != nil {
			return mcpFail(err.Error())
		}
		if ord > len(doc.Pages) {
			return mcpFail(fmt.Sprintf("没有第 %d 页，共 %d 页", ord, len(doc.Pages)))
		}
		return mcpOK(doc.Pages[ord-1])

	case "deck_write_page":
		a["ord"] = float64(0)
		fallthrough

	case "deck_slide_write":
		id, html := a.str("id"), a.str("html")
		if id == "" || html == "" {
			return mcpFail("id 和 html 必填")
		}
		doc, err := s.st.DeckDoc(id)
		if err != nil {
			return mcpFail(err.Error())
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
			return mcpFail(err.Error())
		}
		s.st.AddEvent("deck", s.st.DeckName(id), fmt.Sprintf("AI 写入第 %d 页", ord), "MCP", "is-done")
		s.hub.Broadcast("decks")
		return mcpOK(map[string]any{"ok": true, "ord": ord, "rev": rev})

	case "deck_slide_delete":
		id, ord := a.str("id"), a.num("ord", 0)
		if id == "" || ord <= 0 {
			return mcpFail("id 和 ord 必填")
		}
		doc, err := s.st.DeckDoc(id)
		if err != nil {
			return mcpFail(err.Error())
		}
		if ord > len(doc.Pages) {
			return mcpFail(fmt.Sprintf("没有第 %d 页，共 %d 页", ord, len(doc.Pages)))
		}
		if len(doc.Pages) == 1 {
			return mcpFail("最后一页不能删，直接 deck_delete 删整份")
		}
		doc.Pages = append(doc.Pages[:ord-1], doc.Pages[ord:]...)
		rev, err := s.st.SaveDeckDoc(id, doc)
		if err != nil {
			return mcpFail(err.Error())
		}
		s.hub.Broadcast("decks")
		return mcpOK(map[string]any{"ok": true, "pages": len(doc.Pages), "rev": rev})

	case "deck_notes":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		doc, err := s.st.DeckDoc(id)
		if err != nil {
			return mcpFail(err.Error())
		}
		out := make([]map[string]any, 0, len(doc.Pages))
		for _, p := range doc.Pages {
			out = append(out, map[string]any{"ord": p.Ord, "notes": p.Notes})
		}
		return mcpOK(out)

	case "deck_export":
		return s.exportDeck(a.str("id"))

	case "deck_delete":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		if err := s.st.DeleteDeck(id); err != nil {
			return mcpFail(err.Error())
		}
		s.st.AddActivity("deck", id, "MCP 删除", "MCP")
		s.hub.Broadcast("decks")
		return mcpOK(map[string]string{"ok": "true"})

	case "deck_history":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		doc, err := s.st.DeckDoc(id)
		if err != nil {
			return mcpFail(err.Error())
		}
		revs, err := s.st.DeckRevs(id)
		if err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(map[string]any{"id": id, "current_rev": doc.Rev, "revs": revs})

	case "deck_diff":
		id := a.str("id")
		if id == "" {
			return mcpFail("id 必填")
		}
		from := a.num("from", 0)
		if from <= 0 {
			return mcpFail("from 必填，是旧版本号")
		}
		diff, err := s.st.DeckDiff(id, from, a.num("to", 0))
		if err != nil {
			return mcpFail(err.Error())
		}
		return mcpOK(diff)

	case "deck_restore":
		id, rev := a.str("id"), a.num("rev", 0)
		if id == "" || rev <= 0 {
			return mcpFail("id 和 rev 必填")
		}
		snap, err := s.st.DeckRevDoc(id, rev)
		if err != nil {
			return mcpFail(fmt.Sprintf("没有 v%d：%v", rev, err))
		}
		newRev, err := s.st.SaveDeckDoc(id, snap)
		if err != nil {
			return mcpFail(err.Error())
		}
		s.st.AddEvent("deck", s.st.DeckName(id), fmt.Sprintf("恢复到 v%d（现在是 v%d）", rev, newRev), "MCP", "is-done")
		s.st.AddActivity("deck", s.st.DeckName(id), fmt.Sprintf("恢复 v%d → v%d", rev, newRev), "MCP")
		s.hub.Broadcast("decks")
		return mcpOK(map[string]any{"ok": true, "from": rev, "rev": newRev})
	}
	return mcpFail("未知工具：" + name)
}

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

func deckPageHidden(html string) bool {
	return store.DeckPageHidden(html)
}

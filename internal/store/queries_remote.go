package store

import (
	"fmt"
	"regexp"
	"researchd/internal/model"
	"strings"
	"time"
)

// Remote 读取遥控状态。deck 失效时清空，不回落到最近更新的那份——
// 否则列表页会把「最近改过的 deck」误当成正在放映。
func (s *Store) Remote() model.Remote {
	var r model.Remote
	r.DeckID = s.Setting("remote_deck", "")
	r.From = s.Setting("remote_from", "")
	if r.DeckID != "" {
		var note string
		if err := s.DB.QueryRow(`SELECT name,COALESCE(note,'') FROM decks WHERE id=?`, r.DeckID).
			Scan(&r.Deck, &note); err != nil {
			r.DeckID, r.Deck = "", ""
		} else {
			r.Note = note
		}
	}
	// 隐藏页不进放映，手机端的页数也只算可见页
	vis := s.visibleDeckPages(r.DeckID)
	r.Pages = len(vis)
	if r.Pages < 1 {
		r.Pages = 1
	}
	fmt.Sscanf(s.Setting("remote_page", "1"), "%d", &r.Page)
	if r.Page < 1 {
		r.Page = 1
	}
	if r.Page > r.Pages {
		r.Page = r.Pages
	}
	// 放映心跳：70 秒内没有 ping 就认为放映页已经关了（直接关标签页也能落下来）
	if s.Setting("remote_live", "0") == "1" {
		var at int64
		if _, err := fmt.Sscanf(s.Setting("remote_at", "0"), "%d", &at); err == nil {
			r.Presenting = time.Now().Unix()-at < 70
		}
	}
	// 当前页的标题与导语按可见页取；有隐藏页时也不能错位
	if r.Page <= len(vis) {
		html := vis[r.Page-1]
		r.Eyebrow = tagText(html, "eyebrow")
		r.Title = h1Text(html)
		r.Lead = tagText(html, "lead")
	}
	return r
}

var (
	reClass = regexp.MustCompile(`(?is)<([a-z0-9]+)[^>]*class="([^"]*)"[^>]*>(.*?)</[a-z0-9]+>`)
	reH1    = regexp.MustCompile(`(?is)<h1[^>]*>(.*?)</h1>`)
)

// tagText 从页面 HTML 里抠出带指定 class 的元素的纯文本。
func tagText(html, class string) string {
	for _, m := range reClass.FindAllStringSubmatch(html, -1) {
		if strings.Contains(m[2], class) {
			return strings.TrimSpace(stripTags(m[3]))
		}
	}
	return ""
}

func h1Text(html string) string {
	if m := reH1.FindStringSubmatch(html); len(m) > 1 {
		return strings.TrimSpace(stripTags(m[1]))
	}
	return ""
}

func stripTags(s string) string {
	var b strings.Builder
	depth := 0
	for _, c := range s {
		switch c {
		case '<':
			depth++
		case '>':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				b.WriteRune(c)
			}
		}
	}
	return b.String()
}

// SetRemote 处理上一页/下一页/跳页，越界就夹住，返回最新状态。
// close 只关掉「正在放映」标记，保留 deck 方便手机端下次继续控制；
// ping 是放映页的心跳，只续时间。
func (s *Store) SetRemote(action string, page int, deckID, from string) (model.Remote, error) {
	r := s.Remote()
	live := "1"
	switch action {
	case "close":
		live = "0"
		r.Page = 1
	case "ping":
		// 只续心跳，不动页码
	case "next":
		r.Page++
	case "prev":
		r.Page--
	case "goto":
		r.Page = page
	case "open":
		// 放映页打开某份 deck：换 deck 并回到第一页
		if deckID != "" {
			r.DeckID = deckID
		}
		if page > 0 {
			r.Page = page
		} else {
			r.Page = 1
		}
	}
	if err := s.SetSetting("remote_deck", r.DeckID); err != nil {
		return r, err
	}
	// 换 deck 之后页数变了，重新取一次上限；隐藏页不计入
	pages := len(s.visibleDeckPages(r.DeckID))
	if pages < 1 {
		pages = 1
	}
	if r.Page < 1 {
		r.Page = 1
	}
	if r.Page > pages {
		r.Page = pages
	}
	if err := s.SetSetting("remote_page", fmt.Sprintf("%d", r.Page)); err != nil {
		return r, err
	}
	// 心跳不改来源：不然放映页自己的 from 会被清掉，SSE 里认不出自己
	if action != "ping" {
		if err := s.SetSetting("remote_from", from); err != nil {
			return r, err
		}
	}
	if err := s.SetSetting("remote_live", live); err != nil {
		return r, err
	}
	if live == "1" {
		if err := s.SetSetting("remote_at", fmt.Sprintf("%d", time.Now().Unix())); err != nil {
			return r, err
		}
	}
	return s.Remote(), nil
}

func agentState(list []model.Session) string {
	rank := map[string]int{"work": 4, "wait": 3, "err": 2, "done": 1, "idle": 0}
	best := "idle"
	for _, s := range list {
		if rank[s.State] > rank[best] {
			best = s.State
		}
	}
	return best
}

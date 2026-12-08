// Package digest 生成日报、周报、组会摘要。
// 三处共用同一套逻辑，只是窗口和模板不同。
package digest

import (
	"fmt"
	"time"

	"researchd/internal/model"
	"researchd/internal/store"
)

var weekdays = [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

func Build(b *model.Bootstrap, rangeKey string) model.Digest {
	now := store.Now()

	switch rangeKey {
	case "week":
		start := now.AddDate(0, 0, -6)
		return model.Digest{
			Title:    "本周汇总",
			Sub:      fmt.Sprintf("%s ~ %s", start.Format("01-02"), now.Format("01-02")),
			Sections: sections(b, 7),
		}
	case "meeting":
		label, date := "本次组会", ""
		for _, m := range b.Meetings {
			if m.State == "upcoming" {
				label, date = m.Label, m.Date
				break
			}
		}
		return model.Digest{
			Title:    "组会摘要",
			Sub:      fmt.Sprintf("%s · %s", label, date),
			Sections: sections(b, 14),
		}
	default:
		return model.Digest{
			Title:    "今日汇总",
			Sub:      fmt.Sprintf("%s · %s", now.Format("2006-01-02"), weekdays[int(now.Weekday())]),
			Sections: sections(b, 1),
		}
	}
}

func sections(b *model.Bootstrap, days int) []model.Section {
	cutoff := store.Now().AddDate(0, 0, -days).Format("2006-01-02")

	done := []string{}
	doing := []string{}
	risk := []string{}

	for _, t := range b.Tasks {
		switch {
		case t.Status == "done" && t.Due >= cutoff:
			done = append(done, fmt.Sprintf("%s（%s）", t.Title, t.Due))
		case t.Status == "doing":
			doing = append(doing, t.Title)
		}
		if t.Late {
			risk = append(risk, fmt.Sprintf("%s — 逾期，截止 %s", t.Title, t.Due))
		}
	}

	agents := []string{}
	for _, s := range b.Sessions {
		agents = append(agents, fmt.Sprintf("%s · %s · %s tokens", s.Name, s.Dur, s.Tokens))
	}

	outputs := []string{}
	for i, o := range b.Outputs {
		if i >= 3 {
			break
		}
		outputs = append(outputs, fmt.Sprintf("%s：%s（%s，%d%%）", o.Type, o.Title, o.State, o.Pct))
	}

	return []model.Section{
		{H: "已完成", Items: orNone(done)},
		{H: "进行中", Items: orNone(doing)},
		{H: "风险 / 逾期", Items: orNone(risk)},
		{H: "Agent 会话", Items: orNone(agents)},
		{H: "产出", Items: orNone(outputs)},
	}
}

func orNone(list []string) []string {
	if len(list) == 0 {
		return []string{"无"}
	}
	return list
}

// Markdown 把摘要导出成 md，供复制和下载使用。
func Markdown(d model.Digest) string {
	out := "# " + d.Title + "\n\n" + d.Sub + "\n"
	for _, s := range d.Sections {
		out += "\n## " + s.H + "\n\n"
		for _, i := range s.Items {
			out += "- " + i + "\n"
		}
	}
	return out
}

// FormatTime 用于摘要里的时间戳。
func FormatTime(t time.Time) string { return t.Format("2006-01-02 15:04") }

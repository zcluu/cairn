package store

import (
	"strconv"
	"time"
)

/* ==========================================================================
   AgentLive 是给桌面壳轮询的轻量快照：灯色 + 计数 + 最近几个会话。
   只查 agent_sessions 和逾期任务数，不碰其他表。
   ========================================================================== */

type LiveSession struct {
	Tool  string `json:"tool"`
	Name  string `json:"name"`
	State string `json:"state"`
	// Device 是哪台机器在跑，背屏靠它把同一个工具拆成多个徽章
	Device string `json:"device,omitempty"`
	Age    string `json:"age"`
	// Last 距最近一次上报多久，浮窗用它标"最后一次调度"
	Last string `json:"last"`
	// Seen 最近一次上报的 unix 秒
	Seen int64 `json:"seen"`
}

type Live struct {
	Alerts    *AlertBatch   `json:"alerts,omitempty"`
	State     string        `json:"state"` // work / wait / err / done / idle
	Text      string        `json:"text"`  // 一行摘要，托盘提示用它
	Main      string        `json:"main"`
	Work      int           `json:"work"`
	Wait      int           `json:"wait"`
	Err       int           `json:"err"`
	Late      int           `json:"late"`
	Due       string        `json:"due"`
	Sessions  []LiveSession `json:"sessions"`
	Completed []string      `json:"completed"` // 最近完成的会话，不受浮窗五条上限影响
	// 背屏用：工具 → 设备 → 状态 / 最近上报
	ProviderDevices map[string]map[string]string `json:"provider_devices"`
	DeviceSeen      map[string]map[string]int64  `json:"provider_device_seen"`
}

// shortAge 把时间差压成 3m / 2h / 1d，浮窗一行放得下。
func shortAge(t time.Time) string {
	d := int(Now().Sub(t).Seconds())
	if d < 0 {
		d = 0
	}
	switch {
	case d < 60:
		return strconv.Itoa(d) + "s"
	case d < 3600:
		return strconv.Itoa(d/60) + "m"
	case d < 86400:
		return strconv.Itoa(d/3600) + "h"
	default:
		return strconv.Itoa(d/86400) + "d"
	}
}

// 浮窗只展示"还新鲜"的会话，避免一堆陈年状态堆着。
// 完成后很快就收掉，活跃状态靠心跳续命。
const (
	doneTTL  = 30 * time.Second // 完成：30 秒后不再展示
	errTTL   = 5 * time.Minute  // 出错：留 5 分钟给你看到
	liveTTL  = 10 * time.Minute // 在跑 / 待确认：10 分钟没有任何上报就当结束
	adoptTTL = 5 * time.Minute  // 旧 hook 的同名会话在这个时间内还热着，就认作同一个会话
)

func (s *Store) AgentLive() Live {
	l := Live{Sessions: []LiveSession{}, Completed: []string{},
		ProviderDevices: map[string]map[string]string{}, DeviceSeen: map[string]map[string]int64{}}
	cutoff := Now().Add(-doneTTL).Format(time.RFC3339)
	if rows, err := s.DB.Query(`SELECT name FROM agent_sessions WHERE state='done'
		AND COALESCE(NULLIF(ended_at,''),started_at) >= ?`, cutoff); err == nil {
		for rows.Next() {
			var name string
			if rows.Scan(&name) == nil {
				l.Completed = append(l.Completed, name)
			}
		}
		rows.Close()
	}

	rows, err := s.DB.Query(`SELECT COALESCE(tool,''), name, state, started_at, COALESCE(ended_at,''), COALESCE(device,'')
		FROM agent_sessions
		ORDER BY CASE state WHEN 'err' THEN 0 WHEN 'wait' THEN 1 WHEN 'work' THEN 2 ELSE 3 END,
		         started_at DESC LIMIT 24`)
	if err == nil {
		defer rows.Close()

		// 谁最需要你看谁就赢：出错 > 等你确认 > 在跑 > 刚完成 > 空闲
		// 出错只有半小时内才算数，否则一个陈年错误会让灯一直红着。
		rank := map[string]int{"err": 4, "wait": 3, "work": 2, "done": 1, "idle": 0}
		best := ""
		bestRank := -1

		now := Now()

		for rows.Next() {
			var tool, name, st, started, ended, device string
			if err := rows.Scan(&tool, &name, &st, &started, &ended, &device); err != nil {
				continue
			}

			// 过期的一律不进列表，也不计数
			ref := ended
			if ref == "" {
				ref = started
			}
			at, perr := time.Parse(time.RFC3339, ref)
			if perr != nil {
				continue
			}
			stale := now.Sub(at.In(CST))
			switch st {
			case "done":
				if stale > doneTTL {
					continue
				}
			case "err":
				if stale > errTTL {
					continue
				}
			case "work", "wait":
				if stale > liveTTL {
					continue
				}
			default:
				continue // idle / offline 不进浮窗
			}
			switch st {
			case "work":
				l.Work++
			case "wait":
				l.Wait++
			case "err":
				l.Err++
			}

			eff := st
			if rank[eff] > bestRank {
				bestRank = rank[eff]
				best = eff
				l.Main = name
			}

			age := ""
			if t, err := time.Parse(time.RFC3339, started); err == nil {
				age = shortAge(t.In(CST))
			}
			if len(l.Sessions) < 5 {
				l.Sessions = append(l.Sessions, LiveSession{Tool: tool, Name: name, State: st, Device: device,
					Age: age, Last: shortAge(at.In(CST)), Seen: at.Unix()})
			}
			// 背屏按「工具 + 机器」拆徽章；同一个键取最紧急的那个状态
			if device != "" {
				if _, ok := l.ProviderDevices[tool]; !ok {
					l.ProviderDevices[tool] = map[string]string{}
				}
				if _, ok := l.DeviceSeen[tool]; !ok {
					l.DeviceSeen[tool] = map[string]int64{}
				}
				if _, seen := l.ProviderDevices[tool][device]; !seen {
					l.ProviderDevices[tool][device] = st
					l.DeviceSeen[tool][device] = at.Unix()
				}
			}
		}
		if best == "" {
			best = "idle"
		}
		l.State = best
	}

	today := Today()
	s.DB.QueryRow(`SELECT COUNT(*) FROM tasks WHERE status != 'done' AND due != '' AND due < ?`,
		today).Scan(&l.Late)
	s.DB.QueryRow(`SELECT COALESCE(MIN(due),'') FROM tasks WHERE status != 'done' AND due >= ?`,
		today).Scan(&l.Due)

	switch l.State {
	case "err":
		l.Text = "ERROR"
	case "wait":
		l.Text = "WAITING"
	case "work":
		l.Text = "RUNNING"
	case "done":
		l.Text = "DONE"
	default:
		if l.Late > 0 {
			l.Text = "IDLE · " + strconv.Itoa(l.Late) + " LATE"
		} else {
			l.Text = "IDLE"
		}
	}
	return l
}

package store

import (
	"database/sql"
	"researchd/internal/model"
	"sort"
	"time"
)

func (s *Store) Sessions() ([]model.Session, error) {
	rows, err := s.DB.Query(`SELECT id,tool,name,cmd,state,tokens,duration,started_at,COALESCE(ended_at,'')
		FROM agent_sessions
		ORDER BY CASE state WHEN 'work' THEN 0 WHEN 'wait' THEN 1 WHEN 'err' THEN 2 ELSE 3 END, started_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Session{}
	for rows.Next() {
		var x model.Session
		var tool, started, ended string
		if err := rows.Scan(&x.ID, &tool, &x.Name, &x.Cmd, &x.State, &x.Tokens, &x.Dur, &started, &ended); err != nil {
			return nil, err
		}
		// 最后一次上报时间；老数据没有 ended_at 就退回开始时间
		ref := ended
		if ref == "" {
			ref = started
		}
		x.Last = relTimeSec(ref)
		// 心跳断了就不该再显示成"在跑"：默认窗口里也不会有它，
		// 列表里留个永久的 RUNNING 只会让人以为它还活着。
		if x.State == "work" || x.State == "wait" {
			if at, perr := time.Parse(time.RFC3339, ref); perr == nil && Now().Sub(at.In(CST)) > liveTTL {
				x.State = "done"
			}
		}
		out = append(out, x)
	}
	// 有的行是在读的时候才降级成 done 的，重新排一次，别让它顶在最前面
	rank := map[string]int{"work": 0, "wait": 1, "err": 2, "done": 3}
	sort.SliceStable(out, func(i, j int) bool {
		return rank[out[i].State] < rank[out[j].State]
	})
	return out, rows.Err()
}

// 旧 hook 没有外部 ID，只在同工具的旧会话里按名称匹配。
func (s *Store) UpsertSession(tool, externalID, name, cmd, state, tokens, device string) (*model.Session, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	now := Now().Format(time.RFC3339)
	var id, previous string
	if externalID != "" {
		err = tx.QueryRow(`SELECT id,state FROM agent_sessions WHERE tool=? AND external_id=?`, tool, externalID).Scan(&id, &previous)
		if err == sql.ErrNoRows {
			// 同一段对话从旧 hook 换到带外部 ID 的 hook 时，先认领还热着的同名记录，
			// 否则它会以两条会话的形式各记一半。
			if legacyID, legacyState, ok := adoptLegacy(tx, tool, name, externalID); ok {
				id, previous, err = legacyID, legacyState, nil
			}
		}
	} else {
		err = tx.QueryRow(`SELECT id,state FROM agent_sessions WHERE tool=? AND external_id='' AND name=?`, tool, name).Scan(&id, &previous)
		if err == sql.ErrNoRows {
			// 同一段对话里有的 hook 事件不带外部 ID，别为它再开一条：
			// 同名会话只要还在心跳，就按同一段对话处理。
			if liveID, liveState, ok := liveByID(tx, tool, name); ok {
				id, previous, err = liveID, liveState, nil
			}
		}
	}
	if err == sql.ErrNoRows {
		id = NewID("s")
		_, err = tx.Exec(`INSERT INTO agent_sessions(id,tool,external_id,name,cmd,state,started_at,tokens,duration,device)
			VALUES(?,?,?,?,?,?,?,?,'',?)`, id, tool, externalID, name, cmd, state, now, tokens, device)
	} else if err == nil {
		// ended_at 一律写当前时间：
		// 终态时它是完成时间，活跃时它是心跳——浮窗靠它判断这条会话还活着没有。
		end := now
		// device 由老 hook 升级上来时可能是空的，别把已有的机器名冲掉
		_, err = tx.Exec(`UPDATE agent_sessions SET state=?, ended_at=?, tokens=?, name=?,
			device=CASE WHEN ?='' THEN device ELSE ? END WHERE id=?`,
			state, end, tokens, name, device, device, id)
	}
	if err != nil {
		return nil, err
	}
	if previous != state && (state == "wait" || state == "err" || state == "done") {
		if _, err := tx.Exec(`INSERT INTO agent_alerts(session_id,name,tool,state) VALUES(?,?,?,?)`, id, name, tool, state); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &model.Session{ID: id, Name: name, Cmd: cmd, State: state, Tokens: tokens}, nil
}

// 旧版 hook 只能按工具 + 名称记录，落在 external_id=” 的行上。
// 升级后第一次带外部 ID 上报时，如果这条记录还在心跳，就把外部 ID 补上。
func adoptLegacy(tx *sql.Tx, tool, name, externalID string) (string, string, bool) {
	var id, state, heard string
	err := tx.QueryRow(`SELECT id,state,COALESCE(NULLIF(ended_at,''),started_at)
		FROM agent_sessions WHERE tool=? AND external_id='' AND name=?
		ORDER BY COALESCE(NULLIF(ended_at,''),started_at) DESC LIMIT 1`, tool, name).Scan(&id, &state, &heard)
	if err != nil {
		return "", "", false
	}
	at, perr := time.Parse(time.RFC3339, heard)
	if perr != nil || Now().Sub(at.In(CST)) > adoptTTL {
		return "", "", false
	}
	if _, err := tx.Exec(`UPDATE agent_sessions SET external_id=? WHERE id=?`, externalID, id); err != nil {
		return "", "", false
	}
	return id, state, true
}

// liveByID 找同名、带外部 ID、而且还在心跳的会话；没有就是没有。
func liveByID(tx *sql.Tx, tool, name string) (string, string, bool) {
	var id, state, heard string
	err := tx.QueryRow(`SELECT id,state,COALESCE(NULLIF(ended_at,''),started_at)
		FROM agent_sessions WHERE tool=? AND name=? AND external_id<>''
		ORDER BY COALESCE(NULLIF(ended_at,''),started_at) DESC LIMIT 1`, tool, name).Scan(&id, &state, &heard)
	if err != nil {
		return "", "", false
	}
	at, perr := time.Parse(time.RFC3339, heard)
	if perr != nil || Now().Sub(at.In(CST)) > adoptTTL {
		return "", "", false
	}
	return id, state, true
}

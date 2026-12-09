package store

type AgentAlert struct {
	ID        int64  `json:"id"`
	SessionID string `json:"session_id"`
	Name      string `json:"name"`
	Tool      string `json:"tool"`
	State     string `json:"state"`
}

type AlertBatch struct {
	Cursor int64        `json:"cursor"`
	Events []AgentAlert `json:"events"`
}

// A new consumer starts at the current tip, not with a burst of historical notifications.
func (s *Store) AgentAlerts(after int64) (AlertBatch, error) {
	b := AlertBatch{Cursor: after, Events: []AgentAlert{}}
	if after < 0 {
		err := s.DB.QueryRow(`SELECT COALESCE(MAX(id),0) FROM agent_alerts`).Scan(&b.Cursor)
		return b, err
	}
	rows, err := s.DB.Query(`SELECT id,session_id,name,tool,state FROM agent_alerts WHERE id>? ORDER BY id LIMIT 100`, after)
	if err != nil {
		return b, err
	}
	defer rows.Close()
	for rows.Next() {
		var e AgentAlert
		if err := rows.Scan(&e.ID, &e.SessionID, &e.Name, &e.Tool, &e.State); err != nil {
			return b, err
		}
		b.Events = append(b.Events, e)
		b.Cursor = e.ID
	}
	return b, rows.Err()
}

// Package model 定义前后端共用的数据结构。
// JSON 字段名必须与 web/assets/js 里的用法完全一致。
package model

type Project struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Stage    string `json:"stage"`
	Role     string `json:"role"`
	Progress int    `json:"progress"`
	// 组会排期：空表示继承全局设置
	MeetingDays []int  `json:"meeting_days"`
	MeetingHour string `json:"meeting_hour"`
}

type Task struct {
	ID       string `json:"id"`
	PID      string `json:"pid"`
	Title    string `json:"title"`
	Status   string `json:"status"` // todo / doing / done
	Due      string `json:"due"`
	Tag      string `json:"tag"`
	Priority int    `json:"priority"` // 0 低 / 1 普通 / 2 高 / 3 紧急
	Detail   string `json:"detail"`
	Late     bool   `json:"late"`
	Archived bool   `json:"archived"`
	PeriodID string `json:"period_id"` // 挂在哪次组会
	Auto     bool   `json:"auto"`      // 截止时间跟着组会走
}

// Note 是任务的一条进展记录。
type Note struct {
	T    string `json:"t"`
	Text string `json:"text"`
}

// Reminder 是一次性 / 周期提醒，到点走通知渠道。
type Reminder struct {
	ID      string `json:"id"`
	Content string `json:"content"`
	FireAt  string `json:"fire_at"` // 北京时间 YYYY-MM-DD HH:MM
	Repeat  string `json:"repeat"`  // once / daily / weekly / monthly
	TaskID  string `json:"task_id"`
	Status  string `json:"status"` // pending / done / cancelled
}

type MeetingProject struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// MeetingRow 是某课题在这一场组会里的参与行，材料仍然挂在行 id 上。
type MeetingRow struct {
	ID  string `json:"id"`
	PID string `json:"pid"`
}

type Meeting struct {
	ID       string           `json:"id"`  // 场次 id：s_2026-12-14_1400
	PID      string           `json:"pid"` // 第一个课题，兼容旧调用
	Date     string           `json:"date"`
	Hour     string           `json:"hour"`
	Label    string           `json:"label"`
	Items    []string         `json:"items"`
	State    string           `json:"state"` // upcoming / archived / paused / skipped
	PIDs     []string         `json:"pids"`
	Projects []MeetingProject `json:"projects"`
	Rows     []MeetingRow     `json:"rows"`
	RowID    string           `json:"row_id,omitempty"` // 当前课题的参与行，任务绑定时用
}

// MeetingConfig 是组会安排，下发到前端用于显示开会时间。
type MeetingConfig struct {
	Days   []int  `json:"days"`
	Hour   string `json:"hour"`
	Paused bool   `json:"paused"`
}

type Deck struct {
	ID       string `json:"id"`
	PID      string `json:"pid"`
	Name     string `json:"name"`
	Pages    int    `json:"pages"`
	Rev      int    `json:"rev"`
	Date     string `json:"date"`
	Note     string `json:"note"`
	PeriodID string `json:"period_id"`
}

// DeckShare 是一份演示的公开分享：六位密钥 + 可选有效期。
// 只有拿到密钥的人能读放映页，密钥本身不进 bootstrap。
type DeckShare struct {
	DeckID    string `json:"deck_id"`
	Key       string `json:"key"`
	ExpiresAt string `json:"expires_at"` // RFC3339；空表示永久
	CreatedAt string `json:"created_at"`
	Expired   bool   `json:"expired"`
}

// DeckPage 是编辑器里的一页：一整段 <section class="slide"> 的 HTML 加讲稿。
type DeckPage struct {
	Ord   int    `json:"ord"`
	HTML  string `json:"html"`
	Notes string `json:"notes"`
}

// DeckDoc 是编辑器与放映页共用的整份文档，一次读、一次写。
type DeckDoc struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Date   string     `json:"date"`
	Note   string     `json:"note"`
	Styles string     `json:"styles"`
	Rev    int        `json:"rev"`
	Pages  []DeckPage `json:"pages"`
}

type Session struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Cmd    string `json:"cmd"`
	State  string `json:"state"` // work / wait / err / done / idle
	Dur    string `json:"dur"`
	Tokens string `json:"tokens"`
	// Last 是最近一次 hook 上报的时间，也就是这条会话最后一次被调度
	Last string `json:"last"`
}

type Event struct {
	ID   int64  `json:"id,omitempty"`
	T    string `json:"t"`
	Text string `json:"text"`
	Cls  string `json:"cls"`
}

// Journal 是一条人工日志/组会记录。它是一等资料：有正文、能挂到组会时段、能进简报，
// 不再和 Agent 调度事件混在同一条 events 流里。
type Journal struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Content  string `json:"content"`
	PeriodID string `json:"period_id"`
	PID      string `json:"pid"`
	T        string `json:"t"` // 相对时间，前端直接显示
}

type File struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Size     string `json:"size"`
	From     string `json:"from"`
	Mount    string `json:"mount"`
	Date     string `json:"date"`
	URL      string `json:"url"`
	PeriodID string `json:"period_id"`
	PID      string `json:"pid"`
}

type Output struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
	Venue string `json:"venue"`
	State string `json:"state"`
	Pct   int    `json:"pct"`
}

type Rule struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Trigger string   `json:"trigger"`
	At      string   `json:"at"`
	Ch      []string `json:"ch"`
	On      bool     `json:"on"`
}

type Activity struct {
	T      string `json:"t"`
	Type   string `json:"type"`
	Obj    string `json:"obj"`
	Detail string `json:"detail"`
	From   string `json:"from"`
}

// Bootstrap 是一次性下发的全量状态，前端拿到后直接渲染。
type Bootstrap struct {
	Projects []Project     `json:"projects"`
	Tasks    []Task        `json:"tasks"`
	Meetings []Meeting     `json:"meetings"`
	Decks    []Deck        `json:"decks"`
	Sessions []Session     `json:"sessions"`
	Events   []Event       `json:"events"`
	Notes    []Journal     `json:"notes"`
	Meeting  MeetingConfig `json:"meeting"`
	Files    []File        `json:"files"`
	Outputs  []Output      `json:"outputs"`
	Rules    []Rule        `json:"rules"`
	Activity []Activity    `json:"activity"`
	Today    string        `json:"today"`
	Agent    string        `json:"agent"` // 汇总后的 Agent 状态
	DataDir  string        `json:"data_dir"`
	Remote   Remote        `json:"remote"`
}

// Remote 是手机遥控的当前状态，桌面端与手机端共用这一份。
type Remote struct {
	DeckID     string `json:"deck_id"`
	Deck       string `json:"deck"`
	Page       int    `json:"page"`
	Pages      int    `json:"pages"`
	From       string `json:"from"`       // 最后一次翻页的来源端 id，避免放映页跟随自己的旧响应
	Presenting bool   `json:"presenting"` // 真有放映页在心跳；关掉后自动落下来

	Note    string `json:"note"`
	Eyebrow string `json:"eyebrow"`
	Title   string `json:"title"`
	Lead    string `json:"lead"`
}

// Digest 是摘要接口的返回。
type Digest struct {
	Title    string    `json:"title"`
	Sub      string    `json:"sub"`
	Sections []Section `json:"sections"`
}

type Section struct {
	H     string   `json:"h"`
	Items []string `json:"items"`
}

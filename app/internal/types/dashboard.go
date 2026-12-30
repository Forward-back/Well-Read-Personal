package types

import "time"

// Dashboard usage aggregation. The landing page (personal board) shows one
// calendar cell per day, so every number here is bucketed by the owner's local
// calendar day, not by UTC. Read-only: nothing in this file mutates state.

// ReviewDayCounts buckets one day of spaced-repetition activity.
type ReviewDayCounts struct {
	Reviewed   int64 `json:"reviewed"`   // graded cards
	Easy       int64 `json:"easy"`       // rating = easy
	Remembered int64 `json:"remembered"` // rating = remembered
	Fuzzy      int64 `json:"fuzzy"`      // rating = fuzzy
	Forgot     int64 `json:"forgot"`     // rating = forgot
	Sessions   int64 `json:"sessions"`   // review sessions started
	NewCards   int64 `json:"new_cards"`  // cards first created
	Retention  *int  `json:"retention"`  // (easy+remembered)/reviewed, 0-100; nil when nothing was reviewed
}

// ReadingDayCounts buckets one day of deep-reading activity.
type ReadingDayCounts struct {
	Runs        int64 `json:"runs"`        // runs created
	Finished    int64 `json:"finished"`    // runs that reached finished
	Interrupted int64 `json:"interrupted"` // runs stopped early or still open
	Open        int64 `json:"open"`        // runs created that day, not terminal yet
	Steps       int64 `json:"steps"`       // accumulated step_count
}

// IngestDayCounts buckets one day of knowledge-base intake.
type IngestDayCounts struct {
	Documents int64 `json:"documents"` // knowledge rows created
	Completed int64 `json:"completed"` // of those, parse_status = completed
	Failed    int64 `json:"failed"`    // of those, parse_status = failed
	Pending   int64 `json:"pending"`   // of those, still processing
	Chunks    int64 `json:"chunks"`    // chunks created
}

// ChatDayCounts buckets one day of Q&A traffic.
type ChatDayCounts struct {
	Sessions  int64 `json:"sessions"`  // chat sessions created
	Questions int64 `json:"questions"` // user messages
	Answers   int64 `json:"answers"`   // assistant messages
	Citations int64 `json:"citations"` // assistant messages carrying knowledge references
}

// AgentDayCounts buckets one day of Agent-workspace activity.
type AgentDayCounts struct {
	Workspaces int64 `json:"workspaces"`
	Sessions   int64 `json:"sessions"` // agent-surface sessions created
}

// DailyUsage is one calendar cell.
type DailyUsage struct {
	Date    string           `json:"date"` // YYYY-MM-DD in the requested zone
	Review  ReviewDayCounts  `json:"review"`
	Reading ReadingDayCounts `json:"reading"`
	Ingest  IngestDayCounts  `json:"ingest"`
	Chat    ChatDayCounts    `json:"chat"`
	Agent   AgentDayCounts   `json:"agent"`
}

// Dashboard item kinds. The frontend maps each kind to a module colour and a
// route, so these strings are part of the API contract.
const (
	DashboardItemReviewSession = "review_session"
	DashboardItemReviewCard    = "review_card"
	DashboardItemReadingRun    = "reading_run"
	DashboardItemDocument      = "document"
	DashboardItemChatSession   = "chat_session"
	DashboardItemAgentSession  = "agent_session"
)

// DashboardItem is a jump target: one concrete object created on one day.
type DashboardItem struct {
	Date            string `json:"date"`
	Kind            string `json:"kind"`
	ID              string `json:"id"`
	Title           string `json:"title"`
	Status          string `json:"status,omitempty"`
	Count           int64  `json:"count,omitempty"`
	KnowledgeBaseID string `json:"knowledge_base_id,omitempty"`
	SessionID       string `json:"session_id,omitempty"`
}

// DashboardSnapshot is the response of GET /dashboard/daily.
type DashboardSnapshot struct {
	From  string           `json:"from"`
	To    string           `json:"to"`
	Zone  string           `json:"zone"`
	Days  []*DailyUsage    `json:"days"`
	Items []*DashboardItem `json:"items"`
	// Truncated is true when Items hit the cap and older objects were dropped.
	Truncated bool `json:"truncated"`
}

// Row shapes returned by DashboardRepository. They stay narrow on purpose: the
// service aggregates them in Go so the same SQL works on PostgreSQL and SQLite.

// ReviewLogRow is one graded card log inside the window.
type ReviewLogRow struct {
	ReviewedAt time.Time
	Rating     string
}

// ReviewSessionRow is one review session created inside the window.
type ReviewSessionRow struct {
	CreatedAt time.Time
	ID        string
	Mode      string
	Status    string
	Planned   int64
	Completed int64
}

// ReviewCardRow is one card created inside the window.
type ReviewCardRow struct {
	CreatedAt time.Time
	ID        string
	Question  string
	GroupID   string
}

// ReadingRunRow is one deep-reading run created inside the window.
type ReadingRunRow struct {
	CreatedAt time.Time
	ID        string
	Title     string
	Status    string
	StepCount int64
	SessionID string
}

// KnowledgeRow is one ingested document inside the window.
type KnowledgeRow struct {
	CreatedAt       time.Time
	ID              string
	Title           string
	ParseStatus     string
	KnowledgeBaseID string
}

// ChunkRow is one chunk created inside the window (counted per day only).
type ChunkRow struct {
	CreatedAt time.Time
}

// SessionRow is one chat or agent session created inside the window.
type SessionRow struct {
	CreatedAt   time.Time
	ID          string
	Title       string
	Surface     string
	WorkspaceID string
}

// AgentWorkspaceRow is one Agent workspace created inside the window.
type AgentWorkspaceRow struct {
	CreatedAt time.Time
	ID        string
	Title     string
}

// MessageRow is one chat message inside the window. Content is deliberately not
// selected; References carries the raw JSONB/TEXT value so the service can tell
// whether an answer cited the knowledge base without a dialect-specific cast.
// The column alias avoids `references`, which SQLite treats as a reserved word.
type MessageRow struct {
	CreatedAt  time.Time
	Role       string
	References []byte `gorm:"column:refs"`
	// SessionID / Title / Surface let the board turn a busy day into jump targets
	// without a second pass over messages. Questions are counted per session per
	// day, so one session used on three days yields three items — one per cell.
	SessionID string
	Title     string
	Surface   string
}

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
	Date            string    `json:"date"`
	Kind            string    `json:"kind"`
	ID              string    `json:"id"`
	Title           string    `json:"title"`
	Status          string    `json:"status,omitempty"`
	Count           int64     `json:"count,omitempty"`
	At              time.Time `json:"at"`
	KnowledgeBaseID string    `json:"knowledge_base_id,omitempty"`
	SessionID       string    `json:"session_id,omitempty"`
	ThreadID        string    `json:"thread_id,omitempty"`
	ThreadTitle     string    `json:"thread_title,omitempty"`
}

// DashboardSnapshot is the response of GET /dashboard/daily.
type DashboardSnapshot struct {
	From string        `json:"from"`
	To   string        `json:"to"`
	Zone string        `json:"zone"`
	Days []*DailyUsage `json:"days"`
}

// DayRequest is the query of GET /dashboard/day. An empty Date means today in Zone.
type DayRequest struct {
	Date string `form:"date"`
	Zone string `form:"tz"`
}

// Timeline node kinds. These strings are part of the API contract: the activity
// page maps each kind to a node shape and a deep link, so renaming one is a
// breaking change for the frontend, not a refactor.
const (
	TimelineKindReviewSession = "review_session"
	TimelineKindReviewCard    = "review_card"
	TimelineKindReadingRun    = "reading_run"
	TimelineKindReadingStep   = "reading_step"
	TimelineKindDocument      = "document"
	TimelineKindChunk         = "chunk"
	TimelineKindChatSession   = "chat_session"
	TimelineKindAgentSession  = "agent_session"
	TimelineKindQuestion      = "question"
	TimelineKindSkillUsage    = "skill_usage"
)

// Timeline modules drive the lane colour and the legend. A node's module is fixed
// by its kind, so the frontend never has to guess which module a row belongs to.
const (
	TimelineModuleReview  = "review"
	TimelineModuleReading = "reading"
	TimelineModuleIngest  = "ingest"
	TimelineModuleChat    = "chat"
	TimelineModuleAgent   = "agent"
	TimelineModuleSkill   = "skill"
)

// TimelineRequest is the query of GET /dashboard/timeline. Days counts calendar
// days back from today in Zone, the same way the calendar window does.
type TimelineRequest struct {
	Days int    `form:"days"`
	Zone string `form:"tz"`
}

// TimelineNode is one row of the activity graph. ParentID points at another
// node's ID inside the same response; an empty ParentID means the node starts a
// chain of its own. Nodes are ordered newest first, like git log.
type TimelineNode struct {
	ID              string    `json:"id"`
	ParentID        string    `json:"parent_id,omitempty"`
	Kind            string    `json:"kind"`
	Module          string    `json:"module"`
	Title           string    `json:"title"`
	Sub             string    `json:"sub,omitempty"`
	Status          string    `json:"status,omitempty"`
	At              time.Time `json:"at"`
	Date            string    `json:"date"`
	Count           int64     `json:"count,omitempty"`
	Truncated       bool      `json:"truncated,omitempty"`
	KnowledgeBaseID string    `json:"knowledge_base_id,omitempty"`
	SessionID       string    `json:"session_id,omitempty"`
	// ThreadID groups the objects that belong to one piece of work — normally the
	// document that work starts from. The activity graph peels a branch per thread and
	// keeps everything else on the trunk, so an empty ThreadID is a statement, not a
	// missing value: this object is not about one particular document.
	ThreadID    string `json:"thread_id,omitempty"`
	ThreadTitle string `json:"thread_title,omitempty"`
}

// TimelineSnapshot is the response of GET /dashboard/timeline.
type TimelineSnapshot struct {
	From      string          `json:"from"`
	To        string          `json:"to"`
	Zone      string          `json:"zone"`
	Nodes     []*TimelineNode `json:"nodes"`
	Truncated bool            `json:"truncated"`
}

// TimelineNodeRequest is the query of GET /dashboard/timeline/node. ID carries the
// node's own ID; the kind is read back from it, so a stale client cannot ask for a
// node type it was never given.
type TimelineNodeRequest struct {
	ID   string `form:"id"`
	Zone string `form:"tz"`
}

// TimelineChildren is the response of GET /dashboard/timeline/node: the sub-events
// behind one object-level node, loaded only when the row is expanded.
type TimelineChildren struct {
	ID        string          `json:"id"`
	Kind      string          `json:"kind"`
	Items     []*TimelineNode `json:"items"`
	Truncated bool            `json:"truncated"`
}

// DayDetail is the response of GET /dashboard/day: one calendar day's counts plus
// the objects created inside it, deep enough that every entry is jumpable.
type DayDetail struct {
	Date      string             `json:"date"`
	Zone      string             `json:"zone"`
	Stats     DailyUsage         `json:"stats"`
	Review    DayReviewDetail    `json:"review"`
	Reading   []*DayReadingRun   `json:"reading"`
	Knowledge []*DayDocument     `json:"knowledge"`
	Chats     []*DayConversation `json:"chats"`
	Skills    []*DaySkillUsage   `json:"skills"`
}

// DayReviewDetail lists the cards graded that day and the sessions they belong to.
type DayReviewDetail struct {
	Cards     []*DayReviewCard `json:"cards"`
	Sessions  []*DashboardItem `json:"sessions"`
	Truncated bool             `json:"truncated"`
}

// DayReviewCard is one graded card. CardID/GroupID feed /platform/review?card=.
type DayReviewCard struct {
	CardID      string    `json:"card_id"`
	Question    string    `json:"question"`
	GroupID     string    `json:"group_id"`
	Rating      string    `json:"rating"`
	ReviewedAt  time.Time `json:"reviewed_at"`
	ThreadID    string    `json:"thread_id,omitempty"`
	ThreadTitle string    `json:"thread_title,omitempty"`
}

// DayDocument is one ingested document, including why it failed. A document is
// its own material thread, so downstream objects hang off this id.
type DayDocument struct {
	ID              string    `json:"id"`
	Title           string    `json:"title"`
	KnowledgeBaseID string    `json:"knowledge_base_id"`
	ParseStatus     string    `json:"parse_status"`
	ErrorMessage    string    `json:"error_message,omitempty"`
	Chunks          int64     `json:"chunks"`
	CreatedAt       time.Time `json:"created_at"`
	ThreadID        string    `json:"thread_id,omitempty"`
	ThreadTitle     string    `json:"thread_title,omitempty"`
}

// DayConversation is one chat or Agent session used that day, with the questions
// asked in it. Surface separates the two so the frontend can colour and route them.
// At is the first moment the session was used inside the day, even when the session
// itself was created earlier.
type DayConversation struct {
	SessionID   string         `json:"session_id"`
	Title       string         `json:"title"`
	Surface     string         `json:"surface"`
	At          time.Time      `json:"at"`
	Questions   int64          `json:"questions"`
	Items       []*DayQuestion `json:"items"`
	Truncated   bool           `json:"truncated"`
	ThreadID    string         `json:"thread_id,omitempty"`
	ThreadTitle string         `json:"thread_title,omitempty"`
}

// DayQuestion is one user message. MessageID feeds /platform/chat/:id?message_id=.
type DayQuestion struct {
	MessageID string    `json:"message_id"`
	Excerpt   string    `json:"excerpt"`
	CreatedAt time.Time `json:"created_at"`
}

// DayReadingRun is one deep-reading run touched that day: how far it got, which
// sections were worked, how many notes each kind produced. At is when the run last
// moved that day (creation or latest step), so the drawer can place it on the graph.
type DayReadingRun struct {
	RunID                string                  `json:"run_id"`
	Title                string                  `json:"title"`
	Status               string                  `json:"status"`
	SessionID            string                  `json:"session_id"`
	At                   time.Time               `json:"at"`
	Steps                int64                   `json:"steps"`
	Sections             []*DayReadingSection    `json:"sections"`
	Notes                DayReadingNotes         `json:"notes"`
	Annotations          []*DayReadingAnnotation `json:"annotations"`
	AnnotationsTruncated bool                    `json:"annotations_truncated"`
	ThreadID             string                  `json:"thread_id,omitempty"`
	ThreadTitle          string                  `json:"thread_title,omitempty"`
}

// DayReadingSection is a section touched by run steps. SectionID has no title in
// the database — the reading workbench resolves it from the document outline.
type DayReadingSection struct {
	SectionID string `json:"section_id"`
	// Title is resolved from the run's reading plan when available; old runs may have none.
	Title   string    `json:"title,omitempty"`
	Actions int64     `json:"actions"`
	LastAt  time.Time `json:"last_at"`
}

// DayReadingNotes counts notes left that day, per kind.
type DayReadingNotes struct {
	Questions      int64 `json:"questions"`
	Conclusions    int64 `json:"conclusions"`
	Terms          int64 `json:"terms"`
	Contradictions int64 `json:"contradictions"`
	SelfTests      int64 `json:"self_tests"`
	Feynman        int64 `json:"feynman"`
	Annotations    int64 `json:"annotations"`
}

// DayReadingAnnotation is a highlight worth jumping back to: KnowledgeID/ChunkID
// address the chunk in the knowledge base page, and KnowledgeBaseID gives the
// drawer the route the page actually reads.
type DayReadingAnnotation struct {
	ID              string `json:"id"`
	RunID           string `json:"run_id"`
	Quote           string `json:"quote"`
	Comment         string `json:"comment,omitempty"`
	KnowledgeID     string `json:"knowledge_id,omitempty"`
	ChunkID         string `json:"chunk_id,omitempty"`
	KnowledgeBaseID string `json:"knowledge_base_id,omitempty"`
}

// DaySkillUsage is one skill's usage count that day, with the sessions involved.
// Calls carries every usage instant so the activity graph can place the call at its
// real time instead of collapsing a skill into a timeless count.
type DaySkillUsage struct {
	SkillName string          `json:"skill_name"`
	Count     int64           `json:"count"`
	Sessions  []string        `json:"sessions,omitempty"`
	Calls     []*DaySkillCall `json:"calls,omitempty"`
}

// DaySkillCall is one skill usage inside the day.
type DaySkillCall struct {
	At          time.Time `json:"at"`
	SessionID   string    `json:"session_id,omitempty"`
	ThreadID    string    `json:"thread_id,omitempty"`
	ThreadTitle string    `json:"thread_title,omitempty"`
}

// Row shapes returned by DashboardRepository. They stay narrow on purpose: the
// service aggregates them in Go so the same SQL works on PostgreSQL and SQLite.

// ReviewLogRow is one graded card log inside the window.
type ReviewLogRow struct {
	ReviewedAt time.Time
	Rating     string
}

// ReviewLogDetailRow is a graded card with its identity, for the day drawer.
type ReviewLogDetailRow struct {
	ReviewedAt time.Time
	Rating     string
	CardID     string
	Question   string
	GroupID    string
	// SessionID is the chain root in the activity timeline: a graded card belongs
	// to the review session it was done in, empty for cards graded outside one.
	SessionID string
}

// ChunkDetailRow is one chunk of a document, for the timeline's on-demand expand.
type ChunkDetailRow struct {
	CreatedAt time.Time
	ID        string
	Index     int64
	Excerpt   string
	ChunkType string
	Enabled   bool
}

// MessageDetailRow is one user message with its excerpt, for the day drawer.
type MessageDetailRow struct {
	CreatedAt time.Time
	ID        string
	SessionID string
	Content   string
}

// KnowledgeDetailRow is one document with its failure reason, for the day drawer.
type KnowledgeDetailRow struct {
	CreatedAt       time.Time
	ID              string
	Title           string
	ParseStatus     string
	ErrorMessage    string
	KnowledgeBaseID string
}

// ReadingStepRow is one run step, used to reconstruct which sections a day touched.
type ReadingStepRow struct {
	RunID     string
	SectionID string
	Action    string
	CreatedAt time.Time
	// The run's own identity comes along because a run worked on today may have
	// been created days earlier and would otherwise be missing from the drawer.
	RunTitle     string
	RunStatus    string
	RunSessionID string
	// DocumentIDs is the run's raw `document_ids` array, the thread the run hangs off.
	DocumentIDs []byte `gorm:"column:document_ids"`
	// Plan is the run's raw plan JSON; its sections carry the human titles.
	Plan []byte `gorm:"column:plan"`
}

// ReadingNoteRow is a per-run count of one note kind created inside the window.
type ReadingNoteRow struct {
	RunID string
	Kind  string
	Count int64
}

// ReadingAnnotationRow is one highlight left inside the window.
type ReadingAnnotationRow struct {
	ID              string
	RunID           string
	Quote           string
	Comment         string
	KnowledgeID     string
	ChunkID         string
	KnowledgeBaseID string
	CreatedAt       time.Time
}

// SkillUsageRow is one skill injection inside the window.
type SkillUsageRow struct {
	SkillName string
	SessionID string
	CreatedAt time.Time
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
	// DocumentIDs is the run's raw `document_ids` JSONB array; the first entry is the
	// document the run is about and therefore the thread the graph branches on.
	DocumentIDs []byte `gorm:"column:document_ids"`
}

// ReviewSessionSourceRow counts how many cards of one document a review session
// graded. The board uses it to decide whether that session was about one document
// (a branch) or about the queue as a whole (the trunk).
type ReviewSessionSourceRow struct {
	SessionID   string
	KnowledgeID string
	Graded      int64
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
	// KnowledgeID lets the day drawer show how many chunks each document produced.
	KnowledgeID string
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

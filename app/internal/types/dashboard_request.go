package types

// DashboardRequest is the query binding for GET /dashboard/daily. All fields are
// optional: the default window is the last 30 local days.
type DashboardRequest struct {
	From string // YYYY-MM-DD, inclusive
	To   string // YYYY-MM-DD, inclusive
	Zone string // IANA name, e.g. Asia/Shanghai; falls back to server local
	Days int    // shorthand when From/To are absent (1-120)
}

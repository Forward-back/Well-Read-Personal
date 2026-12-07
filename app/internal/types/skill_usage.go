package types

import "time"

// AgentSkillUsage is one successful Agent turn that ran with a session-bound
// skill. Failure and stopped turns are not recorded; the ledger feeds the
// lightweight usage statistics on the skill detail page.
type AgentSkillUsage struct {
	ID        string    `gorm:"type:varchar(36);primaryKey"`
	TenantID  uint64    `gorm:"index:idx_agent_skill_usage_tenant_skill_time,priority:1"`
	UserID    string    `gorm:"type:varchar(512)"`
	SkillID   string    `gorm:"type:varchar(36);index:idx_agent_skill_usage_tenant_skill_time,priority:2"`
	SessionID string    `gorm:"type:varchar(36)"`
	MessageID string    `gorm:"type:varchar(36)"`
	ModelID   string    `gorm:"type:varchar(64)"`
	CreatedAt time.Time `gorm:"index:idx_agent_skill_usage_tenant_skill_time,priority:3"`
}

// TableName pins the table so GORM's pluralizer cannot drift.
func (AgentSkillUsage) TableName() string { return "agent_skill_usages" }

package types

import (
	"time"

	"gorm.io/gorm"
)

// SkillMaintenanceSessionMarker tags legacy skill-install sessions that must
// stay hidden from the console list.
const SkillMaintenanceSessionMarker = "skill_maintenance:"

// TenantSkillCatalogEntity is one workspace skill definition. Skills are
// prompt-only in the personal edition: they are injected into Agent sessions
// and never installed onto sandbox images.
type TenantSkillCatalogEntity struct {
	ID           string `gorm:"type:varchar(36);primaryKey"`
	TenantID     uint64
	Name         string `gorm:"type:varchar(255);not null"`
	Version      string `gorm:"type:varchar(64)"`
	Description  string `gorm:"type:text"`
	Instructions string `gorm:"type:text"`
	// BundleRef locates the one stored zip for this definition.
	BundleRef    string `gorm:"type:varchar(1024)"`
	BundleSHA256 string `gorm:"type:varchar(64)"`
	// Enabled controls whether the skill can be chosen for Agent sessions.
	// Disabled skills stay in the catalog for history.
	Enabled   bool `gorm:"not null;default:true"`
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt gorm.DeletedAt
}

// TableName pins the table so GORM's pluralizer cannot drift.
func (e *TenantSkillCatalogEntity) TableName() string { return "tenant_skill_catalog" }

// SkillInjection is the validated skill payload handed to the Agent session.
type SkillInjection struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Version      string `json:"version"`
	ContentHash  string `json:"content_hash"`
	Instructions string `json:"instructions"`
}

// MessageSkill is the persisted record of the skill used for one answer.
type MessageSkill struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Version         string `json:"version"`
	ContentHash     string `json:"content_hash"`
	InjectionStatus string `json:"injection_status"`
}

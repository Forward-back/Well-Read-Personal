package types

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// DefaultAgentName is the fallback display name when the owner has not
// chosen one. It matches the name the workbench shipped with.
const DefaultAgentName = "Gaze"

// DefaultAgentPersona is the identity/personality block used when the owner
// leaves the persona field empty. It is the only block a persona replaces:
// tool, confirmation and reporting rules stay fixed.
const DefaultAgentPersona = "沉稳、务实，用证据与工具结果说话；不夸大、不编造，不确定时先核实再下结论。"

// AgentReplyStyle keys. "default" adds no style block at all.
const (
	AgentReplyStyleDefault      = "default"
	AgentReplyStyleInspiration  = "inspiration"
	AgentReplyStyleProfessional = "professional"
	AgentReplyStyleFriendly     = "friendly"
	AgentReplyStyleCandid       = "candid"
	AgentReplyStyleImaginative  = "imaginative"
	AgentReplyStyleEfficient    = "efficient"
)

// AgentStylePrompts maps a reply-style key to the owner's prompt override.
// Keys absent from the map use the built-in prompt.
type AgentStylePrompts map[string]string

// Value implements driver.Valuer so GORM persists the overrides as JSON text.
func (p AgentStylePrompts) Value() (driver.Value, error) {
	if p == nil {
		return "{}", nil
	}
	return json.Marshal(p)
}

// Scan implements sql.Scanner for Postgres text and SQLite TEXT drivers.
func (p *AgentStylePrompts) Scan(value interface{}) error {
	if value == nil {
		*p = AgentStylePrompts{}
		return nil
	}
	var data []byte
	switch v := value.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return errors.New("AgentStylePrompts.Scan: unsupported type")
	}
	if len(data) == 0 {
		*p = AgentStylePrompts{}
		return nil
	}
	return json.Unmarshal(data, p)
}

// Agent write-mode keys. Empty session values follow the settings default.
const (
	AgentWriteModePlan    = "plan"
	AgentWriteModeApprove = "approve"
	AgentWriteModeFull    = "full"
)

// AgentWriteModes is the fixed order surfaced to the settings/session UI.
var AgentWriteModes = []string{AgentWriteModePlan, AgentWriteModeApprove, AgentWriteModeFull}

// IsValidAgentWriteMode reports whether key is a supported write mode.
func IsValidAgentWriteMode(key string) bool {
	switch strings.TrimSpace(key) {
	case AgentWriteModePlan, AgentWriteModeApprove, AgentWriteModeFull:
		return true
	default:
		return false
	}
}

// NormalizeAgentWriteMode returns a valid mode, defaulting to approve.
func NormalizeAgentWriteMode(key string) string {
	key = strings.TrimSpace(key)
	if IsValidAgentWriteMode(key) {
		return key
	}
	return AgentWriteModeApprove
}

// AgentSettings is the owner's Agent-workspace personalisation. One row per
// user; an absent row means "all defaults".
type AgentSettings struct {
	UserID            string            `json:"user_id"            gorm:"type:varchar(36);primaryKey"`
	TenantID          uint64            `json:"tenant_id"`
	Nickname          string            `json:"nickname"           gorm:"type:varchar(100);not null;default:''"`
	AgentName         string            `json:"agent_name"         gorm:"type:varchar(100);not null;default:''"`
	ReplyStyle        string            `json:"reply_style"        gorm:"type:varchar(50);not null;default:'default'"`
	WriteMode         string            `json:"write_mode"         gorm:"type:varchar(16);not null;default:'approve'"`
	StylePrompts      AgentStylePrompts `json:"style_prompts"      gorm:"type:text;not null"`
	GlobalInstruction string            `json:"global_instruction" gorm:"type:text;not null;default:''"`
	Persona           string            `json:"persona"            gorm:"type:text;not null;default:''"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
}

// TableName pins the table created by migration 15.
func (AgentSettings) TableName() string { return "agent_settings" }

// AgentReplyStyle describes one built-in reply style. Name is a neutral
// Chinese label; the UI localises it by Key.
type AgentReplyStyle struct {
	Key           string `json:"key"`
	DefaultPrompt string `json:"default_prompt"`
}

// AgentReplyStyles is the fixed catalogue served to the settings UI.
var AgentReplyStyles = []AgentReplyStyle{
	{Key: AgentReplyStyleDefault, DefaultPrompt: ""},
	{Key: AgentReplyStyleInspiration, DefaultPrompt: "多用提问与追问引导用户自己得出结论；先给线索和思考框架，再逐步收敛。除非用户明确要求，不直接给最终答案。"},
	{Key: AgentReplyStyleProfessional, DefaultPrompt: "使用精确、克制的表述；先给结论和依据，再给必要的推理过程。避免口语化与夸张措辞，不确定处明确标注。"},
	{Key: AgentReplyStyleFriendly, DefaultPrompt: "语气温和、有耐心，多用鼓励与共情；把复杂概念讲得平易近人，避免术语堆砌。"},
	{Key: AgentReplyStyleCandid, DefaultPrompt: "直接指出问题与风险，不绕弯子；对事不对人，同时给出具体可执行的改进建议。"},
	{Key: AgentReplyStyleImaginative, DefaultPrompt: "鼓励发散联想与类比，多给非常规视角和可能性；发散后要明确区分事实与设想。"},
	{Key: AgentReplyStyleEfficient, DefaultPrompt: "结论先行，信息密度优先；省略寒暄与重复解释，只保留行动所需内容。"},
}

// AgentStyleDefaultPrompt returns the built-in prompt for a style key.
func AgentStyleDefaultPrompt(key string) (string, bool) {
	for _, style := range AgentReplyStyles {
		if style.Key == key {
			return style.DefaultPrompt, true
		}
	}
	return "", false
}

// IsValidAgentReplyStyle reports whether key is one of the built-in styles.
func IsValidAgentReplyStyle(key string) bool {
	_, ok := AgentStyleDefaultPrompt(key)
	return ok
}

const (
	AgentSettingsNameMaxRunes   = 20
	AgentSettingsStylePromptMax = 1000
	AgentSettingsInstructionMax = 2000
	AgentSettingsPersonaMax     = 2000
)

// UpdateAgentSettingsRequest is the payload for PUT /settings/agent.
type UpdateAgentSettingsRequest struct {
	Nickname          string `json:"nickname"`
	AgentName         string `json:"agent_name"`
	ReplyStyle        string `json:"reply_style"`
	WriteMode         string `json:"write_mode"`
	GlobalInstruction string `json:"global_instruction"`
	Persona           string `json:"persona"`
}

// UpdateAgentStylePromptRequest is the payload for PUT /settings/agent/styles/:key.
type UpdateAgentStylePromptRequest struct {
	Prompt string `json:"prompt"`
}

// AgentStyleView is one catalogue entry plus the effective prompt and
// whether the owner has overridden it.
type AgentStyleView struct {
	Key             string `json:"key"`
	DefaultPrompt   string `json:"default_prompt"`
	EffectivePrompt string `json:"effective_prompt"`
	Customized      bool   `json:"customized"`
}

// AgentSettingsView is the GET/PUT response payload.
type AgentSettingsView struct {
	Nickname          string           `json:"nickname"`
	AgentName         string           `json:"agent_name"`
	ReplyStyle        string           `json:"reply_style"`
	WriteMode         string           `json:"write_mode"`
	GlobalInstruction string           `json:"global_instruction"`
	Persona           string           `json:"persona"`
	Username          string           `json:"username"`
	Styles            []AgentStyleView `json:"styles"`
}

// NewAgentSettingsView projects stored settings (possibly defaults) into the
// API view. username is the owner's display-name fallback.
func NewAgentSettingsView(settings *AgentSettings, username string) *AgentSettingsView {
	if settings == nil {
		settings = &AgentSettings{ReplyStyle: AgentReplyStyleDefault, WriteMode: AgentWriteModeApprove}
	}
	view := &AgentSettingsView{
		Nickname:          settings.Nickname,
		AgentName:         settings.AgentName,
		ReplyStyle:        settings.ReplyStyle,
		WriteMode:         NormalizeAgentWriteMode(settings.WriteMode),
		GlobalInstruction: settings.GlobalInstruction,
		Persona:           settings.Persona,
		Username:          username,
		Styles:            make([]AgentStyleView, 0, len(AgentReplyStyles)),
	}
	for _, style := range AgentReplyStyles {
		override, ok := settings.StylePrompts[style.Key]
		effective := style.DefaultPrompt
		if ok && override != "" {
			effective = override
		}
		view.Styles = append(view.Styles, AgentStyleView{
			Key:             style.Key,
			DefaultPrompt:   style.DefaultPrompt,
			EffectivePrompt: effective,
			Customized:      ok && override != "",
		})
	}
	return view
}

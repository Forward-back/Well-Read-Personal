-- Session-level Agent write modes, plan artifacts index, and draft-conflict
-- snapshots. Plan bodies live in the .gaze home; this table only indexes them.

ALTER TABLE agent_settings ADD COLUMN IF NOT EXISTS write_mode VARCHAR(16) NOT NULL DEFAULT 'approve';

-- Empty follows the settings default; an explicit value overrides it per session.
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS agent_write_mode VARCHAR(16) NOT NULL DEFAULT '';

ALTER TABLE doc_drafts ADD COLUMN IF NOT EXISTS conflict_content TEXT NOT NULL DEFAULT '';
ALTER TABLE doc_drafts ADD COLUMN IF NOT EXISTS conflict_base_version_id VARCHAR(36) NOT NULL DEFAULT '';
ALTER TABLE doc_drafts ADD COLUMN IF NOT EXISTS conflict_version_id VARCHAR(36) NOT NULL DEFAULT '';
ALTER TABLE doc_drafts ADD COLUMN IF NOT EXISTS conflict_created_at TIMESTAMP WITH TIME ZONE;

ALTER TABLE agent_pending_tasks ADD COLUMN IF NOT EXISTS resolve_draft_knowledge_id VARCHAR(36) NOT NULL DEFAULT '';
ALTER TABLE agent_pending_tasks ADD COLUMN IF NOT EXISTS plan_id VARCHAR(36) NOT NULL DEFAULT '';
ALTER TABLE agent_pending_tasks ADD COLUMN IF NOT EXISTS plan_step_indexes JSONB NOT NULL DEFAULT '[]'::jsonb;

CREATE TABLE IF NOT EXISTS agent_plans (
    id VARCHAR(36) PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    user_id VARCHAR(512) NOT NULL DEFAULT '',
    workspace_id VARCHAR(36) NOT NULL DEFAULT '',
    session_id VARCHAR(36) NOT NULL,
    message_id VARCHAR(36) NOT NULL DEFAULT '',
    title VARCHAR(255) NOT NULL DEFAULT '',
    file_path VARCHAR(512) NOT NULL DEFAULT '',
    status VARCHAR(16) NOT NULL DEFAULT 'draft',
    step_state JSONB NOT NULL DEFAULT '[]'::jsonb,
    base_documents JSONB NOT NULL DEFAULT '[]'::jsonb,
    revision INT NOT NULL DEFAULT 1,
    execution_mode VARCHAR(16) NOT NULL DEFAULT '',
    approved_at TIMESTAMP WITH TIME ZONE,
    executed_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_agent_plans_session
    ON agent_plans (tenant_id, session_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_agent_plans_status
    ON agent_plans (tenant_id, status);

-- SQLite variant of 000017_agent_write_modes_plans.

ALTER TABLE agent_settings ADD COLUMN write_mode VARCHAR(16) NOT NULL DEFAULT 'approve';

ALTER TABLE sessions ADD COLUMN agent_write_mode VARCHAR(16) NOT NULL DEFAULT '';

ALTER TABLE doc_drafts ADD COLUMN conflict_content TEXT NOT NULL DEFAULT '';
ALTER TABLE doc_drafts ADD COLUMN conflict_base_version_id VARCHAR(36) NOT NULL DEFAULT '';
ALTER TABLE doc_drafts ADD COLUMN conflict_version_id VARCHAR(36) NOT NULL DEFAULT '';
ALTER TABLE doc_drafts ADD COLUMN conflict_created_at TIMESTAMP;

ALTER TABLE agent_pending_tasks ADD COLUMN resolve_draft_knowledge_id VARCHAR(36) NOT NULL DEFAULT '';
ALTER TABLE agent_pending_tasks ADD COLUMN plan_id VARCHAR(36) NOT NULL DEFAULT '';
ALTER TABLE agent_pending_tasks ADD COLUMN plan_step_indexes TEXT NOT NULL DEFAULT '[]';

CREATE TABLE IF NOT EXISTS agent_plans (
    id VARCHAR(36) PRIMARY KEY,
    tenant_id INTEGER NOT NULL,
    user_id VARCHAR(512) NOT NULL DEFAULT '',
    workspace_id VARCHAR(36) NOT NULL DEFAULT '',
    session_id VARCHAR(36) NOT NULL,
    message_id VARCHAR(36) NOT NULL DEFAULT '',
    title VARCHAR(255) NOT NULL DEFAULT '',
    file_path VARCHAR(512) NOT NULL DEFAULT '',
    status VARCHAR(16) NOT NULL DEFAULT 'draft',
    step_state TEXT NOT NULL DEFAULT '[]',
    base_documents TEXT NOT NULL DEFAULT '[]',
    revision INTEGER NOT NULL DEFAULT 1,
    execution_mode VARCHAR(16) NOT NULL DEFAULT '',
    approved_at TIMESTAMP,
    executed_at TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_agent_plans_session
    ON agent_plans (tenant_id, session_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_agent_plans_status
    ON agent_plans (tenant_id, status);

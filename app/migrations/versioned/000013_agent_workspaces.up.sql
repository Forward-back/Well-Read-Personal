-- Agent workspaces: one workspace owns the KB scope and groups its sessions.

CREATE TABLE IF NOT EXISTS agent_workspaces (
    id VARCHAR(36) PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    user_id VARCHAR(512) NOT NULL DEFAULT '',
    title VARCHAR(255) NOT NULL DEFAULT '',
    knowledge_base_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    knowledge_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_agent_workspaces_scope
    ON agent_workspaces (tenant_id, user_id);

ALTER TABLE sessions ADD COLUMN IF NOT EXISTS workspace_id VARCHAR(36) NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_sessions_tenant_workspace
    ON sessions (tenant_id, workspace_id);

-- Backfill one workspace per existing Agent session so old sessions keep their
-- knowledge-base scope and gain the workspace/session hierarchy.
INSERT INTO agent_workspaces (id, tenant_id, user_id, title, knowledge_base_ids, knowledge_ids)
SELECT
    'ws_' || left(replace(s.id, '-', ''), 32),
    s.tenant_id,
    COALESCE(s.user_id, ''),
    COALESCE(NULLIF(s.title, ''), 'Agent 工作区'),
    COALESCE(s.agent_config -> 'knowledge_base_ids', '[]'::jsonb),
    COALESCE(s.agent_config -> 'knowledge_ids', '[]'::jsonb)
FROM sessions s
WHERE s.surface = 'agent'
  AND (s.workspace_id IS NULL OR s.workspace_id = '')
  AND NOT EXISTS (
      SELECT 1 FROM agent_workspaces w
      WHERE w.id = 'ws_' || left(replace(s.id, '-', ''), 32)
  );

UPDATE sessions s
SET workspace_id = 'ws_' || left(replace(s.id, '-', ''), 32)
WHERE s.surface = 'agent'
  AND (s.workspace_id IS NULL OR s.workspace_id = '');

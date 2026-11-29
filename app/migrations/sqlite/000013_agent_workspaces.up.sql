-- SQLite variant of 000013_agent_workspaces.

CREATE TABLE IF NOT EXISTS agent_workspaces (
    id VARCHAR(36) PRIMARY KEY,
    tenant_id INTEGER NOT NULL,
    user_id VARCHAR(512) NOT NULL DEFAULT '',
    title VARCHAR(255) NOT NULL DEFAULT '',
    knowledge_base_ids TEXT NOT NULL DEFAULT '[]',
    knowledge_ids TEXT NOT NULL DEFAULT '[]',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_agent_workspaces_scope
    ON agent_workspaces (tenant_id, user_id);

ALTER TABLE sessions ADD COLUMN workspace_id VARCHAR(36) NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_sessions_tenant_workspace
    ON sessions (tenant_id, workspace_id);

INSERT INTO agent_workspaces (id, tenant_id, user_id, title, knowledge_base_ids, knowledge_ids)
SELECT
    'ws_' || substr(replace(s.id, '-', ''), 1, 32),
    s.tenant_id,
    COALESCE(s.user_id, ''),
    COALESCE(NULLIF(s.title, ''), 'Agent 工作区'),
    COALESCE(json_extract(s.agent_config, '$.knowledge_base_ids'), '[]'),
    COALESCE(json_extract(s.agent_config, '$.knowledge_ids'), '[]')
FROM sessions s
WHERE s.surface = 'agent'
  AND (s.workspace_id IS NULL OR s.workspace_id = '')
  AND NOT EXISTS (
      SELECT 1 FROM agent_workspaces w
      WHERE w.id = 'ws_' || substr(replace(s.id, '-', ''), 1, 32)
  );

UPDATE sessions
SET workspace_id = 'ws_' || substr(replace(id, '-', ''), 1, 32)
WHERE surface = 'agent'
  AND (workspace_id IS NULL OR workspace_id = '');

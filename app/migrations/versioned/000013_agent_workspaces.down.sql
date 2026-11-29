DROP INDEX IF EXISTS idx_sessions_tenant_workspace;
ALTER TABLE sessions DROP COLUMN IF EXISTS workspace_id;
DROP INDEX IF EXISTS idx_agent_workspaces_scope;
DROP TABLE IF EXISTS agent_workspaces;

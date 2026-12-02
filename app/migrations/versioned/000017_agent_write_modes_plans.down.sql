DROP INDEX IF EXISTS idx_agent_plans_status;
DROP INDEX IF EXISTS idx_agent_plans_session;
DROP TABLE IF EXISTS agent_plans;

ALTER TABLE agent_pending_tasks DROP COLUMN IF EXISTS plan_step_indexes;
ALTER TABLE agent_pending_tasks DROP COLUMN IF EXISTS plan_id;
ALTER TABLE agent_pending_tasks DROP COLUMN IF EXISTS resolve_draft_knowledge_id;

ALTER TABLE doc_drafts DROP COLUMN IF EXISTS conflict_created_at;
ALTER TABLE doc_drafts DROP COLUMN IF EXISTS conflict_version_id;
ALTER TABLE doc_drafts DROP COLUMN IF EXISTS conflict_base_version_id;
ALTER TABLE doc_drafts DROP COLUMN IF EXISTS conflict_content;

ALTER TABLE sessions DROP COLUMN IF EXISTS agent_write_mode;
ALTER TABLE agent_settings DROP COLUMN IF EXISTS write_mode;

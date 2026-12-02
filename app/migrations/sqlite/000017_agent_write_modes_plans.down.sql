-- SQLite variant of 000017_agent_write_modes_plans down.

DROP INDEX IF EXISTS idx_agent_plans_status;
DROP INDEX IF EXISTS idx_agent_plans_session;
DROP TABLE IF EXISTS agent_plans;

ALTER TABLE agent_pending_tasks DROP COLUMN plan_step_indexes;
ALTER TABLE agent_pending_tasks DROP COLUMN plan_id;
ALTER TABLE agent_pending_tasks DROP COLUMN resolve_draft_knowledge_id;

ALTER TABLE doc_drafts DROP COLUMN conflict_created_at;
ALTER TABLE doc_drafts DROP COLUMN conflict_version_id;
ALTER TABLE doc_drafts DROP COLUMN conflict_base_version_id;
ALTER TABLE doc_drafts DROP COLUMN conflict_content;

ALTER TABLE sessions DROP COLUMN agent_write_mode;
ALTER TABLE agent_settings DROP COLUMN write_mode;

-- SQLite variant of 000016_agent_session_skill.

ALTER TABLE sessions ADD COLUMN agent_skill_id VARCHAR(36) NOT NULL DEFAULT '';

-- Session-level skills for the Agent workspace: one optional tenant catalog
-- skill per session. Empty means no skill. The skill is resolved on every
-- turn, so disabling or deleting it later fails the next turn (fail closed).

ALTER TABLE sessions ADD COLUMN IF NOT EXISTS agent_skill_id VARCHAR(36) NOT NULL DEFAULT '';

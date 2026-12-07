-- SQLite variant of 000018_agent_skill_usage.

CREATE TABLE IF NOT EXISTS agent_skill_usages (
    id VARCHAR(36) PRIMARY KEY,
    tenant_id INTEGER NOT NULL,
    user_id VARCHAR(512) NOT NULL DEFAULT '',
    skill_id VARCHAR(36) NOT NULL,
    session_id VARCHAR(36) NOT NULL DEFAULT '',
    message_id VARCHAR(36) NOT NULL DEFAULT '',
    model_id VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_agent_skill_usage_tenant_skill_time
    ON agent_skill_usages (tenant_id, skill_id, created_at);

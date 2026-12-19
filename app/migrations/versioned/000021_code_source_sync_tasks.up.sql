-- Async code-source sync tasks. State is stored in the database (not Redis)
-- so Lite deployments without Redis see the same progress as asynq ones. The
-- partial unique index keeps at most one pending/running task per knowledge
-- base and source key.

CREATE TABLE IF NOT EXISTS code_source_sync_tasks (
    id VARCHAR(36) PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    knowledge_base_id VARCHAR(36) NOT NULL,
    source_key VARCHAR(64) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'pending',
    stage VARCHAR(16) NOT NULL DEFAULT '',
    files_done INTEGER NOT NULL DEFAULT 0,
    files_total INTEGER NOT NULL DEFAULT 0,
    result TEXT NOT NULL DEFAULT '',
    error TEXT NOT NULL DEFAULT '',
    attempt INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    started_at TIMESTAMP WITH TIME ZONE NULL,
    finished_at TIMESTAMP WITH TIME ZONE NULL,
    heartbeat_at TIMESTAMP WITH TIME ZONE NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_code_source_sync_tasks_active
    ON code_source_sync_tasks(knowledge_base_id, source_key)
    WHERE status IN ('pending', 'running');
CREATE INDEX IF NOT EXISTS idx_code_source_sync_tasks_kb
    ON code_source_sync_tasks(tenant_id, knowledge_base_id, created_at);

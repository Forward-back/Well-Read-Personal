-- SQLite variant of 000014_doc_drafts.

CREATE TABLE IF NOT EXISTS doc_drafts (
    id VARCHAR(36) PRIMARY KEY,
    tenant_id INTEGER NOT NULL,
    user_id VARCHAR(512) NOT NULL DEFAULT '',
    knowledge_id VARCHAR(36) NOT NULL,
    base_version_id VARCHAR(36) NOT NULL DEFAULT '',
    content TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_doc_drafts_owner
    ON doc_drafts (tenant_id, user_id, knowledge_id);
CREATE INDEX IF NOT EXISTS idx_doc_drafts_knowledge
    ON doc_drafts (tenant_id, knowledge_id);

-- SQLite variant of 000020_knowledge_assets.

ALTER TABLE resources ADD COLUMN kb_id VARCHAR(36) NULL;
ALTER TABLE resources ADD COLUMN asset_group VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE resources ADD COLUMN metadata TEXT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_resources_kb_content
    ON resources(tenant_id, kb_id, content_hash)
    WHERE state = 'active' AND kind = 'image' AND kb_id IS NOT NULL AND kb_id <> '';
CREATE INDEX IF NOT EXISTS idx_resources_kb_group
    ON resources(tenant_id, kb_id, asset_group);

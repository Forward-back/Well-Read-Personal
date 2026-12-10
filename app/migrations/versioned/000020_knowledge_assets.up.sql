-- Knowledge-base scoped image assets. Resources keep their generic identity;
-- only image rows with a kb_id participate in per-KB content dedupe and in the
-- daily attachment reconciliation.

ALTER TABLE resources ADD COLUMN IF NOT EXISTS kb_id VARCHAR(36) NULL;
ALTER TABLE resources ADD COLUMN IF NOT EXISTS asset_group VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE resources ADD COLUMN IF NOT EXISTS metadata JSONB NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_resources_kb_content
    ON resources(tenant_id, kb_id, content_hash)
    WHERE state = 'active' AND kind = 'image' AND kb_id IS NOT NULL AND kb_id <> '';
CREATE INDEX IF NOT EXISTS idx_resources_kb_group
    ON resources(tenant_id, kb_id, asset_group);

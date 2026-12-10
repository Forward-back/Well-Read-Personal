-- SQLite variant of 000020_knowledge_assets down.

DROP INDEX IF EXISTS idx_resources_kb_group;
DROP INDEX IF EXISTS idx_resources_kb_content;

ALTER TABLE resources DROP COLUMN metadata;
ALTER TABLE resources DROP COLUMN asset_group;
ALTER TABLE resources DROP COLUMN kb_id;

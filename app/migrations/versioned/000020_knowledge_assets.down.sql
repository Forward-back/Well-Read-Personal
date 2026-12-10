DROP INDEX IF EXISTS idx_resources_kb_group;
DROP INDEX IF EXISTS idx_resources_kb_content;

ALTER TABLE resources DROP COLUMN IF EXISTS metadata;
ALTER TABLE resources DROP COLUMN IF EXISTS asset_group;
ALTER TABLE resources DROP COLUMN IF EXISTS kb_id;

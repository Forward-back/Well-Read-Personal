-- Restore the retired extract_config column (empty; old feature data is gone).

ALTER TABLE knowledge_bases ADD COLUMN IF NOT EXISTS extract_config JSONB NULL DEFAULT NULL;

-- Retire the legacy LLM graph-extraction pipeline. Graph recall now uses only
-- the card graph (graph_enabled / card_coarse_enabled); the old ExtractConfig
-- was written to a no-op graph stub and is no longer read.

ALTER TABLE knowledge_bases DROP COLUMN IF EXISTS extract_config;

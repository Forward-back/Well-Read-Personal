-- SQLite variant of 000023_drop_extract_config.
-- Retire the legacy LLM graph-extraction pipeline; graph recall uses only the
-- card graph (graph_enabled / card_coarse_enabled).

ALTER TABLE knowledge_bases DROP COLUMN extract_config;

-- SQLite variant of 000023_drop_extract_config (down).

ALTER TABLE knowledge_bases ADD COLUMN extract_config TEXT NULL DEFAULT NULL;

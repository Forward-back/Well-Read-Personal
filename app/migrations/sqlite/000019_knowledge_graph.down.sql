-- SQLite variant of 000019_knowledge_graph down.

DROP INDEX IF EXISTS idx_knowledge_edges_to;
DROP INDEX IF EXISTS idx_knowledge_edges_kb_from;
DROP INDEX IF EXISTS idx_knowledge_edges_unique;
DROP TABLE IF EXISTS knowledge_edges;

DROP INDEX IF EXISTS idx_knowledge_nodes_knowledge;
DROP INDEX IF EXISTS idx_knowledge_nodes_kb_parent;
DROP INDEX IF EXISTS idx_knowledge_nodes_kb_type;
DROP INDEX IF EXISTS idx_knowledge_nodes_section_path;
DROP INDEX IF EXISTS idx_knowledge_nodes_knowledge_type;
DROP TABLE IF EXISTS knowledge_nodes;

ALTER TABLE knowledge_bases DROP COLUMN card_coarse_enabled;
ALTER TABLE knowledge_bases DROP COLUMN graph_enabled;

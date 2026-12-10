-- Unified graph nodes for code files, documents and document sections, plus
-- knowledge-base enable flags. Nodes and edges are rebuilt by the application;
-- this migration only owns the schema.

CREATE TABLE IF NOT EXISTS knowledge_nodes (
    id VARCHAR(64) PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    knowledge_base_id VARCHAR(36) NOT NULL,
    knowledge_id VARCHAR(36) NULL,
    node_type VARCHAR(20) NOT NULL,
    parent_id VARCHAR(64) NULL,
    path VARCHAR(1024) NOT NULL DEFAULT '',
    title VARCHAR(512) NOT NULL DEFAULT '',
    content_hash VARCHAR(64) NOT NULL DEFAULT '',
    size_bytes BIGINT NOT NULL DEFAULT 0,
    line_count INTEGER NOT NULL DEFAULT 0,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    card_summary TEXT NOT NULL DEFAULT '',
    card_summary_source VARCHAR(16) NOT NULL DEFAULT 'heuristic',
    card_model VARCHAR(255) NOT NULL DEFAULT '',
    card_prompt_version VARCHAR(32) NOT NULL DEFAULT '',
    card_hash VARCHAR(64) NOT NULL DEFAULT '',
    card_sync_status VARCHAR(16) NOT NULL DEFAULT 'none',
    card_sync_error TEXT NOT NULL DEFAULT '',
    graph_version BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_knowledge_nodes_knowledge_type
    ON knowledge_nodes(knowledge_id, node_type)
    WHERE node_type IN ('code_file', 'doc');
CREATE UNIQUE INDEX IF NOT EXISTS idx_knowledge_nodes_section_path
    ON knowledge_nodes(knowledge_id, path)
    WHERE node_type = 'doc_section';
CREATE INDEX IF NOT EXISTS idx_knowledge_nodes_kb_type
    ON knowledge_nodes(knowledge_base_id, node_type);
CREATE INDEX IF NOT EXISTS idx_knowledge_nodes_kb_parent
    ON knowledge_nodes(knowledge_base_id, parent_id);
CREATE INDEX IF NOT EXISTS idx_knowledge_nodes_knowledge
    ON knowledge_nodes(knowledge_id);

CREATE TABLE IF NOT EXISTS knowledge_edges (
    id VARCHAR(36) PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    knowledge_base_id VARCHAR(36) NOT NULL,
    from_node_id VARCHAR(64) NOT NULL,
    to_node_id VARCHAR(64) NOT NULL,
    edge_type VARCHAR(20) NOT NULL,
    weight DOUBLE PRECISION NOT NULL DEFAULT 1.0,
    raw_specifier TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_knowledge_edges_unique
    ON knowledge_edges(from_node_id, to_node_id, edge_type);
CREATE INDEX IF NOT EXISTS idx_knowledge_edges_kb_from
    ON knowledge_edges(knowledge_base_id, from_node_id);
CREATE INDEX IF NOT EXISTS idx_knowledge_edges_to
    ON knowledge_edges(to_node_id);

ALTER TABLE knowledge_bases ADD COLUMN IF NOT EXISTS graph_enabled BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE knowledge_bases ADD COLUMN IF NOT EXISTS card_coarse_enabled BOOLEAN NOT NULL DEFAULT TRUE;

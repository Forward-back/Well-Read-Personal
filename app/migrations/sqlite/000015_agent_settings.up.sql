-- SQLite variant of 000015_agent_settings.

CREATE TABLE IF NOT EXISTS agent_settings (
    user_id VARCHAR(36) PRIMARY KEY,
    tenant_id INTEGER NOT NULL DEFAULT 0,
    nickname VARCHAR(100) NOT NULL DEFAULT '',
    agent_name VARCHAR(100) NOT NULL DEFAULT '',
    reply_style VARCHAR(50) NOT NULL DEFAULT 'default',
    style_prompts TEXT NOT NULL DEFAULT '{}',
    global_instruction TEXT NOT NULL DEFAULT '',
    persona TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

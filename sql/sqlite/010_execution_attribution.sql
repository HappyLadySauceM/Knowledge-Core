ALTER TABLE content_articles ADD COLUMN editor_agent_id TEXT NOT NULL DEFAULT '';
ALTER TABLE content_revisions ADD COLUMN editor_agent_id TEXT NOT NULL DEFAULT '';
ALTER TABLE content_proposals ADD COLUMN agent_id TEXT NOT NULL DEFAULT '';

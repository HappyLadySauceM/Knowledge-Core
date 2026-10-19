ALTER TABLE collaboration_messages ADD COLUMN author_kind TEXT NOT NULL DEFAULT 'human' CHECK (author_kind IN ('human','agent'));
UPDATE collaboration_messages SET author_kind = 'agent' WHERE run_id <> '';
CREATE INDEX collaboration_human_window ON collaboration_messages(organization_id,group_id,author_kind,sequence);

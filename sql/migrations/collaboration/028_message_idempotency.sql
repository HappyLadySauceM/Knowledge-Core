ALTER TABLE collaboration_messages ADD COLUMN author_id TEXT NOT NULL DEFAULT '';
ALTER TABLE collaboration_messages ADD COLUMN client_key TEXT NULL;
CREATE UNIQUE INDEX collaboration_message_client_key ON collaboration_messages(organization_id,group_id,author_id,client_key) WHERE client_key IS NOT NULL AND client_key <> '';

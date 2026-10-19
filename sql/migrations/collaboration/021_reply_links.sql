CREATE TABLE collaboration_reply_links (
 organization_id TEXT NOT NULL,
 group_id TEXT NOT NULL,
 message_id TEXT NOT NULL,
 agent_id TEXT NOT NULL,
 run_id TEXT NOT NULL UNIQUE,
 PRIMARY KEY (organization_id,message_id,agent_id),
 FOREIGN KEY (organization_id,group_id,message_id) REFERENCES collaboration_messages(organization_id,group_id,id) ON DELETE RESTRICT
);
CREATE INDEX collaboration_reply_links_group ON collaboration_reply_links(organization_id,group_id,message_id);

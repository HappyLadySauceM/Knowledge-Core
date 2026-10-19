CREATE TABLE knowledge_feedback (
 organization_id TEXT NOT NULL,
 id TEXT NOT NULL,
 entry_id TEXT NOT NULL,
 revision BIGINT NOT NULL CHECK(revision > 0),
 actor_id TEXT NOT NULL,
 helpful BOOLEAN NOT NULL,
 reason TEXT NOT NULL,
 candidate_id TEXT NOT NULL,
 created_at BIGINT NOT NULL,
 PRIMARY KEY(organization_id,id),
 UNIQUE(organization_id,entry_id,revision,actor_id,helpful),
 FOREIGN KEY(organization_id,entry_id,revision) REFERENCES knowledge_versions(organization_id,entry_id,revision)
);
CREATE INDEX knowledge_feedback_entry ON knowledge_feedback(organization_id,entry_id,created_at,id);

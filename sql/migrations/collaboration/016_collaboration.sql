CREATE TABLE collaboration_access (organization_id TEXT PRIMARY KEY);
CREATE TABLE collaboration_groups (
 organization_id TEXT NOT NULL, id TEXT NOT NULL, name TEXT NOT NULL,
 data TEXT NOT NULL, version BIGINT NOT NULL CHECK(version > 0),
 last_sequence BIGINT NOT NULL DEFAULT 0 CHECK(last_sequence >= 0),
 PRIMARY KEY(organization_id,id)
);
CREATE TABLE collaboration_participants (
 organization_id TEXT NOT NULL,group_id TEXT NOT NULL,participant_id TEXT NOT NULL,
 kind TEXT NOT NULL CHECK(kind IN ('human','agent')),
 PRIMARY KEY(organization_id,group_id,participant_id),
 FOREIGN KEY(organization_id,group_id) REFERENCES collaboration_groups(organization_id,id) ON DELETE RESTRICT
);
CREATE INDEX collaboration_participant_read ON collaboration_participants(organization_id,participant_id,kind,group_id);
CREATE TABLE collaboration_messages (
 organization_id TEXT NOT NULL,group_id TEXT NOT NULL,id TEXT NOT NULL,
 sequence BIGINT NOT NULL CHECK(sequence > 0),created_at TIMESTAMPTZ NOT NULL,data TEXT NOT NULL,
 PRIMARY KEY(organization_id,group_id,id),UNIQUE(organization_id,group_id,sequence),
 FOREIGN KEY(organization_id,group_id) REFERENCES collaboration_groups(organization_id,id) ON DELETE RESTRICT
);
CREATE TABLE collaboration_read_cursors (
 organization_id TEXT NOT NULL,group_id TEXT NOT NULL,actor_id TEXT NOT NULL,
 sequence BIGINT NOT NULL CHECK(sequence >= 0),PRIMARY KEY(organization_id,group_id,actor_id),
 FOREIGN KEY(organization_id,group_id) REFERENCES collaboration_groups(organization_id,id) ON DELETE RESTRICT
);

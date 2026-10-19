CREATE TABLE knowledge_extraction_configuration (organization_id TEXT PRIMARY KEY, version BIGINT NOT NULL CHECK(version > 0), data TEXT NOT NULL);
CREATE TABLE knowledge_quiet_windows (organization_id TEXT NOT NULL, group_id TEXT NOT NULL, authorizer_id TEXT NOT NULL, enabled BOOLEAN NOT NULL, version BIGINT NOT NULL CHECK(version > 0), data TEXT NOT NULL, PRIMARY KEY(organization_id,group_id));
CREATE INDEX knowledge_quiet_enabled ON knowledge_quiet_windows(enabled,organization_id,group_id);
CREATE TABLE knowledge_extractions (organization_id TEXT NOT NULL, id TEXT NOT NULL, group_id TEXT NOT NULL, initiator_id TEXT NOT NULL, status TEXT NOT NULL CHECK(status IN ('queued','succeeded','failed','blocked','cancelled')), run_id TEXT NOT NULL, after_sequence BIGINT NOT NULL CHECK(after_sequence >= 0), through_sequence BIGINT NOT NULL CHECK(through_sequence > after_sequence), version BIGINT NOT NULL CHECK(version > 0), created_at TIMESTAMP NOT NULL, data TEXT NOT NULL, PRIMARY KEY(organization_id,id));
CREATE UNIQUE INDEX knowledge_extraction_active ON knowledge_extractions(organization_id,group_id) WHERE status = 'queued';
CREATE UNIQUE INDEX knowledge_extraction_run ON knowledge_extractions(run_id) WHERE run_id <> '';
CREATE INDEX knowledge_extraction_history ON knowledge_extractions(organization_id,group_id,created_at);
CREATE TABLE knowledge_extraction_cursors (organization_id TEXT NOT NULL, group_id TEXT NOT NULL, sequence BIGINT NOT NULL CHECK(sequence > 0), PRIMARY KEY(organization_id,group_id));

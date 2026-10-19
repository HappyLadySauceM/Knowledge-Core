CREATE TABLE knowledge_catalog (
 organization_id TEXT PRIMARY KEY
);
CREATE TABLE knowledge_domains (
 organization_id TEXT NOT NULL,
 id TEXT NOT NULL,
 name TEXT NOT NULL,
 data TEXT NOT NULL,
 version BIGINT NOT NULL CHECK(version > 0),
 PRIMARY KEY(organization_id,id)
);
CREATE TABLE knowledge_aliases (
 organization_id TEXT NOT NULL,
 key TEXT NOT NULL,
 domain_id TEXT NOT NULL,
 PRIMARY KEY(organization_id,key),
 FOREIGN KEY(organization_id,domain_id) REFERENCES knowledge_domains(organization_id,id)
);
CREATE TABLE knowledge_entries (
 organization_id TEXT NOT NULL,
 id TEXT NOT NULL,
 domain_id TEXT NOT NULL,
 document_id TEXT NOT NULL,
 status TEXT NOT NULL CHECK(status IN ('active','disabled')),
 data TEXT NOT NULL,
 version BIGINT NOT NULL CHECK(version > 0),
 revision BIGINT NOT NULL CHECK(revision > 0),
 PRIMARY KEY(organization_id,id),
 FOREIGN KEY(organization_id,domain_id) REFERENCES knowledge_domains(organization_id,id)
);
CREATE TABLE knowledge_versions (
 organization_id TEXT NOT NULL,
 entry_id TEXT NOT NULL,
 revision BIGINT NOT NULL CHECK(revision > 0),
 document_revision BIGINT NOT NULL CHECK(document_revision > 0),
 data TEXT NOT NULL,
 PRIMARY KEY(organization_id,entry_id,revision),
 FOREIGN KEY(organization_id,entry_id) REFERENCES knowledge_entries(organization_id,id)
);
CREATE TABLE knowledge_skills (
 organization_id TEXT NOT NULL,
 id TEXT NOT NULL,
 domain_id TEXT NOT NULL,
 status TEXT NOT NULL CHECK(status IN ('active','disabled')),
 data TEXT NOT NULL,
 version BIGINT NOT NULL CHECK(version > 0),
 revision BIGINT NOT NULL CHECK(revision > 0),
 PRIMARY KEY(organization_id,id)
);
CREATE TABLE knowledge_skill_versions (
 organization_id TEXT NOT NULL,
 skill_id TEXT NOT NULL,
 revision BIGINT NOT NULL CHECK(revision > 0),
 data TEXT NOT NULL,
 PRIMARY KEY(organization_id,skill_id,revision),
 FOREIGN KEY(organization_id,skill_id) REFERENCES knowledge_skills(organization_id,id)
);
CREATE TABLE knowledge_candidates (
 organization_id TEXT NOT NULL,
 id TEXT NOT NULL,
 domain_id TEXT NOT NULL,
 initiator_id TEXT NOT NULL,
 status TEXT NOT NULL CHECK(status IN ('pending','accepted','rejected','merged')),
 version BIGINT NOT NULL CHECK(version > 0),
 data TEXT NOT NULL,
 PRIMARY KEY(organization_id,id)
);
CREATE INDEX knowledge_candidates_filter ON knowledge_candidates(organization_id,domain_id,status,id);
CREATE TABLE knowledge_sources (
 organization_id TEXT NOT NULL,
 kind TEXT NOT NULL,
 consumer_id TEXT NOT NULL,
 slot TEXT NOT NULL,
 group_id TEXT NOT NULL,
 source_key TEXT NOT NULL,
 data TEXT NOT NULL,
 PRIMARY KEY(organization_id,kind,consumer_id,slot,group_id,source_key)
);
CREATE TABLE knowledge_provenance (
 organization_id TEXT NOT NULL,
 kind TEXT NOT NULL,
 consumer_id TEXT NOT NULL,
 group_id TEXT NOT NULL,
 PRIMARY KEY(organization_id,kind,consumer_id,group_id)
);

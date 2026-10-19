-- Independent Agent configurations and immutable, encrypted connection snapshots.
-- 独立 Agent 配置与带加密凭据的不可变连接快照。
CREATE TABLE agent_connections (
 id TEXT NOT NULL, organization_id TEXT NOT NULL, name TEXT NOT NULL, protocol TEXT NOT NULL,
 base_url TEXT NOT NULL, encrypted_key TEXT NOT NULL, models TEXT NOT NULL,
 version BIGINT NOT NULL CHECK (version > 0), updated_at TIMESTAMP NOT NULL,
 PRIMARY KEY (organization_id, id)
);
CREATE TABLE agent_connection_versions (
 id TEXT NOT NULL, organization_id TEXT NOT NULL, name TEXT NOT NULL, protocol TEXT NOT NULL,
 base_url TEXT NOT NULL, encrypted_key TEXT NOT NULL, models TEXT NOT NULL,
 version BIGINT NOT NULL CHECK (version > 0), updated_at TIMESTAMP NOT NULL,
 PRIMARY KEY (organization_id, id, version)
);
CREATE TABLE agent_configurations (
 id TEXT NOT NULL, organization_id TEXT NOT NULL, name TEXT NOT NULL, duty TEXT NOT NULL,
 prompt TEXT NOT NULL, connection_id TEXT NOT NULL, model TEXT NOT NULL, enabled BOOLEAN NOT NULL,
 version BIGINT NOT NULL CHECK (version > 0), updated_at TIMESTAMP NOT NULL,
 PRIMARY KEY (organization_id, id)
);
CREATE INDEX agent_configurations_connection ON agent_configurations (organization_id, connection_id);
CREATE TABLE agent_configuration_versions (
 id TEXT NOT NULL, organization_id TEXT NOT NULL, name TEXT NOT NULL, duty TEXT NOT NULL,
 prompt TEXT NOT NULL, connection_id TEXT NOT NULL, model TEXT NOT NULL, enabled BOOLEAN NOT NULL,
 version BIGINT NOT NULL CHECK (version > 0), updated_at TIMESTAMP NOT NULL,
 PRIMARY KEY (organization_id, id, version)
);

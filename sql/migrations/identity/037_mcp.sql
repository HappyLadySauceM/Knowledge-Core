CREATE TABLE identity_mcp_state (id integer PRIMARY KEY, enabled boolean NOT NULL DEFAULT false);
INSERT INTO identity_mcp_state(id) VALUES(1);
CREATE TABLE identity_mcp_tokens (
 id text PRIMARY KEY, actor text NOT NULL, security_version bigint NOT NULL,
 name text NOT NULL, digest text UNIQUE NOT NULL, scopes text NOT NULL,
 expires bigint NOT NULL, last_used bigint NOT NULL DEFAULT 0
);
CREATE TABLE identity_mcp_logs (
 id text PRIMARY KEY, token_id text NOT NULL, name text NOT NULL,
 operation text NOT NULL, target text NOT NULL, success boolean NOT NULL, created bigint NOT NULL
);
CREATE INDEX identity_mcp_recent ON identity_mcp_logs(created DESC);

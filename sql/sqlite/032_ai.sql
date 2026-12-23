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
CREATE TABLE agent_ai_settings(id integer PRIMARY KEY, version bigint NOT NULL, settings text NOT NULL, secret text NOT NULL);
INSERT INTO agent_ai_settings VALUES(1,1,'{}','');
CREATE TABLE agent_ai_usage(day text NOT NULL, kind text NOT NULL, calls bigint NOT NULL DEFAULT 0, failures bigint NOT NULL DEFAULT 0, tokens bigint NOT NULL DEFAULT 0, PRIMARY KEY(day,kind));
CREATE TABLE agent_ai_limits(bucket text PRIMARY KEY, expires bigint NOT NULL, calls bigint NOT NULL);

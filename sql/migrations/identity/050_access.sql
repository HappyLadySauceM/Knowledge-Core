ALTER TABLE users ALTER COLUMN email DROP NOT NULL, ALTER COLUMN normalized_email DROP NOT NULL;
ALTER TABLE external_identities DROP CONSTRAINT external_identities_provider_check;
ALTER TABLE external_identities ADD CONSTRAINT external_identities_provider_check CHECK(provider IN ('github','google','qq','wechat'));
CREATE TABLE identity_settings (name text PRIMARY KEY, body text NOT NULL, version bigint NOT NULL);
CREATE TABLE identity_security_events (
 id text PRIMARY KEY, user_id text NOT NULL, ip text NOT NULL, device text NOT NULL, kind text NOT NULL,
 level text NOT NULL, detail text NOT NULL, created bigint NOT NULL, until_at bigint NOT NULL DEFAULT 0,
 session_id text NOT NULL DEFAULT '', device_key text NOT NULL DEFAULT '', actor text NOT NULL DEFAULT ''
);
CREATE INDEX identity_events_time ON identity_security_events(created DESC);
CREATE INDEX identity_events_user ON identity_security_events(user_id,created DESC);
CREATE INDEX identity_events_active ON identity_security_events(until_at) WHERE until_at>0;
CREATE INDEX identity_events_session ON identity_security_events(session_id) WHERE session_id<>'';
ALTER TABLE action_tokens ADD COLUMN pending text NOT NULL DEFAULT '';

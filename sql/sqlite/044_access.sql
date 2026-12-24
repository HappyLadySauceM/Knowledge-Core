CREATE TABLE users_new (
    id uuid NOT NULL PRIMARY KEY,
    email text,
    normalized_email text UNIQUE CHECK (length(normalized_email) BETWEEN 3 AND 254),
    display_name text NOT NULL CHECK (length(display_name) BETWEEN 1 AND 160),
    status text NOT NULL CHECK (status IN ('active', 'disabled')),
    email_verified_at datetime,
    security_version bigint NOT NULL DEFAULT 1 CHECK (security_version > 0),
    created_at datetime NOT NULL,
    updated_at datetime NOT NULL,
 must_change_password boolean NOT NULL DEFAULT false,
username text CHECK (
    length(username) BETWEEN 3 AND 64
    AND username = lower(username)
    AND username NOT LIKE '%@%'
    AND substr(username, 1, 1) NOT IN ('-', '.', '_')
    AND substr(username, -1) NOT IN ('-', '.', '_')
),
 reader_registration boolean NOT NULL DEFAULT false,
 profile_data text NOT NULL DEFAULT '{}', avatar_data text NOT NULL DEFAULT '', profile_version bigint NOT NULL DEFAULT 1
);
INSERT INTO users_new SELECT * FROM users;
DROP TABLE users;
ALTER TABLE users_new RENAME TO users;
CREATE UNIQUE INDEX users_username_key ON users(username);
CREATE INDEX users_readers_created ON users(reader_registration,created_at DESC);
CREATE TABLE external_new (
    id uuid NOT NULL PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider text NOT NULL CHECK (provider IN ('github','google','qq','wechat')),
    subject text NOT NULL,
    email text NOT NULL,
    created_at datetime NOT NULL,
    UNIQUE (provider, subject),
    UNIQUE (user_id, provider)
);

INSERT INTO external_new SELECT * FROM external_identities;
DROP TABLE external_identities;
ALTER TABLE external_new RENAME TO external_identities;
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
CREATE TABLE notification_settings (id integer PRIMARY KEY, body text NOT NULL, version bigint NOT NULL);

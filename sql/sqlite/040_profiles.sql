ALTER TABLE users ADD COLUMN profile_data text NOT NULL DEFAULT '{}';
ALTER TABLE users ADD COLUMN avatar_data text NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN profile_version bigint NOT NULL DEFAULT 1;
CREATE INDEX sessions_user_created ON sessions(user_id,created_at DESC);
CREATE INDEX users_readers_created ON users(reader_registration,created_at DESC);

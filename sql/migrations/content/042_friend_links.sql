ALTER TABLE content_site ADD COLUMN social_links text;

CREATE TABLE content_friend_links (
  id text PRIMARY KEY,
  name text NOT NULL,
  url text NOT NULL UNIQUE,
  avatar text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  category text NOT NULL DEFAULT '',
  priority integer NOT NULL DEFAULT 0,
  status text NOT NULL CHECK (status IN ('pending','approved','paused','rejected')),
  version bigint NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL
);
CREATE INDEX content_friend_links_status ON content_friend_links(status, priority, created_at);

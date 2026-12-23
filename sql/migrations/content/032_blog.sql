ALTER TABLE content_articles ADD COLUMN cover text NOT NULL DEFAULT '';
ALTER TABLE content_articles ADD COLUMN summary text NOT NULL DEFAULT '';
ALTER TABLE content_articles ADD COLUMN featured integer NOT NULL DEFAULT 0;
ALTER TABLE content_articles ADD COLUMN closed boolean NOT NULL DEFAULT false;
ALTER TABLE content_articles ADD COLUMN published_at timestamptz;
UPDATE content_articles SET published_at=(SELECT created_at FROM content_revisions WHERE article_id=content_articles.id AND revision=content_articles.published_revision) WHERE published_revision>0;
ALTER TABLE content_revisions ADD COLUMN cover text NOT NULL DEFAULT '';
ALTER TABLE content_revisions ADD COLUMN summary text NOT NULL DEFAULT '';
ALTER TABLE content_revisions ADD COLUMN featured integer NOT NULL DEFAULT 0;
ALTER TABLE content_revisions ADD COLUMN closed boolean NOT NULL DEFAULT false;
ALTER TABLE content_site ADD COLUMN closed boolean NOT NULL DEFAULT false;
ALTER TABLE content_site ADD COLUMN icon text NOT NULL DEFAULT '';
CREATE TABLE content_terms (
 kind text NOT NULL CHECK(kind IN ('categories','tags')), slug text NOT NULL, name text NOT NULL,
 PRIMARY KEY(kind,slug), UNIQUE(kind,name)
);
CREATE TABLE content_comments (
 id uuid PRIMARY KEY, article_id uuid NOT NULL REFERENCES content_articles(id) ON DELETE CASCADE,
 nickname text NOT NULL, body text NOT NULL, reply text NOT NULL DEFAULT '',
 status text NOT NULL CHECK(status IN ('pending','approved','rejected')),created_at timestamptz NOT NULL
);
CREATE INDEX content_comments_post ON content_comments(article_id,status,created_at);
CREATE INDEX content_comments_queue ON content_comments(status,created_at);

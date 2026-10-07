CREATE TABLE content_articles (
 id uuid PRIMARY KEY, organization_id uuid NOT NULL, owner_id uuid NOT NULL,
 title text NOT NULL,slug text NOT NULL,body text NOT NULL,category text NOT NULL,tags text NOT NULL,
 visibility text NOT NULL CHECK(visibility IN ('private','organization')),
 revision bigint NOT NULL CHECK(revision>0),published_revision bigint NOT NULL DEFAULT 0,
 version bigint NOT NULL CHECK(version>0),public_slug text UNIQUE,created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 UNIQUE(organization_id,slug),CHECK(published_revision>=0 AND published_revision<=revision)
);
CREATE TABLE content_revisions(
 article_id uuid NOT NULL REFERENCES content_articles(id) ON DELETE CASCADE,revision bigint NOT NULL,
 organization_id uuid NOT NULL,owner_id uuid NOT NULL,title text NOT NULL,slug text NOT NULL,body text NOT NULL,
 category text NOT NULL,tags text NOT NULL,visibility text NOT NULL,created_at timestamptz NOT NULL,
 PRIMARY KEY(article_id,revision)
);
CREATE TABLE content_proposals(
 id uuid PRIMARY KEY,article_id uuid NOT NULL REFERENCES content_articles(id) ON DELETE CASCADE,
 author_id uuid NOT NULL,title text NOT NULL,body text NOT NULL,base_revision bigint NOT NULL CHECK(base_revision>0),
 status text NOT NULL CHECK(status IN ('pending','accepted','rejected')),created_at timestamptz NOT NULL
);
CREATE TABLE content_site(id integer PRIMARY KEY CHECK(id=1),title text NOT NULL,description text NOT NULL);
CREATE INDEX content_articles_org_updated ON content_articles(organization_id,updated_at);
CREATE INDEX content_proposals_article ON content_proposals(article_id,created_at);

ALTER TABLE content_site ADD COLUMN about_page_id text NOT NULL DEFAULT '';
ALTER TABLE content_site ADD COLUMN navigation text;
ALTER TABLE content_site ADD COLUMN friend_section text;

CREATE TABLE content_pages (
 id text PRIMARY KEY, organization_id text NOT NULL,
 version bigint NOT NULL, revision bigint NOT NULL,
 published_revision bigint NOT NULL DEFAULT 0, public_slug text UNIQUE,
 slug text NOT NULL UNIQUE, updated_at timestamptz NOT NULL,
 CHECK (version>0 AND revision>0 AND published_revision BETWEEN 0 AND revision)
);
CREATE TABLE content_page_revisions (
 page_id text NOT NULL REFERENCES content_pages(id) ON DELETE CASCADE,
 revision bigint NOT NULL, title text NOT NULL, slug text NOT NULL,
 format text NOT NULL, layout text NOT NULL, source text NOT NULL,
 seo_title text NOT NULL, seo_description text NOT NULL, created_at timestamptz NOT NULL,
 PRIMARY KEY(page_id,revision)
);

INSERT INTO content_pages(id,organization_id,version,revision,published_revision,public_slug,slug,updated_at)
 SELECT '00000000-0000-4000-8000-000000000001',
 COALESCE((SELECT organization_id FROM media_references WHERE kind='site' AND slot='about' LIMIT 1),
 (SELECT CAST(id AS text) FROM organizations ORDER BY created_at,id LIMIT 1)),
 1,1,1,'about','about',CURRENT_TIMESTAMP FROM content_site WHERE trim(about_body)<>'';
INSERT INTO content_page_revisions(page_id,revision,title,slug,format,layout,source,seo_title,seo_description,created_at)
 SELECT p.id,1,COALESCE(NULLIF(trim(s.about_title),''),'关于本站'),'about','markdown','site',s.about_body,'','',CURRENT_TIMESTAMP
 FROM content_pages p CROSS JOIN content_site s;
UPDATE content_site SET about_page_id=(SELECT id FROM content_pages),about_body='',about_title='',version=version+1 WHERE EXISTS(SELECT 1 FROM content_pages);
UPDATE media_references SET kind='page',consumer_id=(SELECT id FROM content_pages),slot='published'
 WHERE kind='site' AND slot='about' AND EXISTS(SELECT 1 FROM content_pages);
INSERT INTO media_references(organization_id,kind,consumer_id,slot,asset_id,public)
 SELECT organization_id,kind,consumer_id,'revision:1',asset_id,false FROM media_references WHERE kind='page' AND slot='published';

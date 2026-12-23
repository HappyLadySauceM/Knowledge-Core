ALTER TABLE content_site ADD COLUMN discovery text NOT NULL DEFAULT '{}';
ALTER TABLE content_articles ADD COLUMN seo_title text NOT NULL DEFAULT '';
ALTER TABLE content_articles ADD COLUMN seo_description text NOT NULL DEFAULT '';
ALTER TABLE content_articles ADD COLUMN no_index boolean NOT NULL DEFAULT false;
ALTER TABLE content_revisions ADD COLUMN seo_title text NOT NULL DEFAULT '';
ALTER TABLE content_revisions ADD COLUMN seo_description text NOT NULL DEFAULT '';
ALTER TABLE content_revisions ADD COLUMN no_index boolean NOT NULL DEFAULT false;
ALTER TABLE content_page_revisions ADD COLUMN no_index boolean NOT NULL DEFAULT false;

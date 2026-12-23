ALTER TABLE content_articles ADD COLUMN properties text NOT NULL DEFAULT '';
ALTER TABLE content_revisions ADD COLUMN properties text NOT NULL DEFAULT '';

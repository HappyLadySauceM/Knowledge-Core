ALTER TABLE users ADD COLUMN reader_registration boolean NOT NULL DEFAULT false;
ALTER TABLE content_site ADD COLUMN registration_closed boolean NOT NULL DEFAULT false;
ALTER TABLE content_comments ADD COLUMN author_id text NOT NULL DEFAULT '';
UPDATE content_site SET title='KnowledgeCore', version=version+1 WHERE title IN ('Knowledge-Core','Knowledge Core','Knowledge / Core');

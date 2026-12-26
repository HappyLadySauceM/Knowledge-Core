CREATE TABLE content_public_version (
    id integer PRIMARY KEY CHECK (id = 1),
    version bigint NOT NULL
);
INSERT INTO content_public_version (id, version) VALUES (1, 1);

CREATE TRIGGER content_articles_public_insert AFTER INSERT ON content_articles
FOR EACH ROW WHEN (NEW.published_revision > 0)
BEGIN
    UPDATE content_public_version SET version = version + 1 WHERE id = 1;
END;

CREATE TRIGGER content_articles_public_update AFTER UPDATE ON content_articles
FOR EACH ROW WHEN (OLD.published_revision <> NEW.published_revision OR OLD.public_slug IS DISTINCT FROM NEW.public_slug)
BEGIN
    UPDATE content_public_version SET version = version + 1 WHERE id = 1;
END;

CREATE TRIGGER content_articles_public_delete AFTER DELETE ON content_articles
FOR EACH ROW WHEN (OLD.published_revision > 0)
BEGIN
    UPDATE content_public_version SET version = version + 1 WHERE id = 1;
END;

CREATE TRIGGER content_pages_public_insert AFTER INSERT ON content_pages
FOR EACH ROW WHEN (NEW.published_revision > 0)
BEGIN
    UPDATE content_public_version SET version = version + 1 WHERE id = 1;
END;

CREATE TRIGGER content_pages_public_update AFTER UPDATE ON content_pages
FOR EACH ROW WHEN (OLD.published_revision <> NEW.published_revision OR OLD.public_slug IS DISTINCT FROM NEW.public_slug)
BEGIN
    UPDATE content_public_version SET version = version + 1 WHERE id = 1;
END;

CREATE TRIGGER content_pages_public_delete AFTER DELETE ON content_pages
FOR EACH ROW WHEN (OLD.published_revision > 0)
BEGIN
    UPDATE content_public_version SET version = version + 1 WHERE id = 1;
END;

CREATE TRIGGER content_provenance_public_insert AFTER INSERT ON content_provenance
FOR EACH ROW WHEN ((NEW.slot = 'published' OR NEW.slot LIKE 'revision:%'))
BEGIN
    UPDATE content_public_version SET version = version + 1 WHERE id = 1;
END;

CREATE TRIGGER content_provenance_public_update AFTER UPDATE ON content_provenance
FOR EACH ROW WHEN ((NEW.slot = 'published' OR NEW.slot LIKE 'revision:%') OR (OLD.slot = 'published' OR OLD.slot LIKE 'revision:%'))
BEGIN
    UPDATE content_public_version SET version = version + 1 WHERE id = 1;
END;

CREATE TRIGGER content_provenance_public_delete AFTER DELETE ON content_provenance
FOR EACH ROW WHEN ((OLD.slot = 'published' OR OLD.slot LIKE 'revision:%'))
BEGIN
    UPDATE content_public_version SET version = version + 1 WHERE id = 1;
END;

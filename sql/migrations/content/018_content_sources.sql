CREATE UNIQUE INDEX content_article_scope ON content_articles(organization_id,id);
CREATE TABLE content_provenance (
 organization_id UUID NOT NULL,article_id UUID NOT NULL,slot TEXT NOT NULL,group_id UUID NOT NULL,
 PRIMARY KEY(organization_id,article_id,slot,group_id),
 FOREIGN KEY(organization_id,article_id) REFERENCES content_articles(organization_id,id) ON DELETE CASCADE
);

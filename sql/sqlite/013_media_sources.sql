ALTER TABLE media_uploads ADD COLUMN source_groups TEXT NOT NULL DEFAULT '[]';
CREATE UNIQUE INDEX media_asset_scope ON media_assets(organization_id,id);
CREATE TABLE media_provenance (
 organization_id TEXT NOT NULL,asset_id TEXT NOT NULL,group_id TEXT NOT NULL,
 PRIMARY KEY(organization_id,asset_id,group_id),
 FOREIGN KEY(organization_id,asset_id) REFERENCES media_assets(organization_id,id) ON DELETE CASCADE
);

ALTER TABLE media_assets ADD COLUMN folder TEXT NOT NULL DEFAULT '';
ALTER TABLE media_uploads ADD COLUMN folder TEXT NOT NULL DEFAULT '';
CREATE INDEX media_assets_folder ON media_assets(organization_id, folder, id);

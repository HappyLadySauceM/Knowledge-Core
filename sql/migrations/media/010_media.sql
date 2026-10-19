CREATE TABLE media_pools (
 organization_id TEXT PRIMARY KEY,
 used_bytes BIGINT NOT NULL DEFAULT 0 CHECK (used_bytes >= 0),
 reserved_bytes BIGINT NOT NULL DEFAULT 0 CHECK (reserved_bytes >= 0),
 staging_bytes BIGINT NOT NULL DEFAULT 0 CHECK (staging_bytes >= 0)
);
CREATE TABLE media_objects (object_key TEXT PRIMARY KEY, organization_id TEXT NOT NULL, staging_charge BIGINT NOT NULL CHECK (staging_charge >= 0), retired_at TIMESTAMPTZ NULL);
CREATE INDEX media_objects_retired ON media_objects(retired_at);
CREATE TABLE media_assets (
 id TEXT PRIMARY KEY, organization_id TEXT NOT NULL, owner_id TEXT NOT NULL,
 name TEXT NOT NULL, mime TEXT NOT NULL, kind TEXT NOT NULL,
 visibility TEXT NOT NULL CHECK (visibility IN ('private','public')),
 object_key TEXT NOT NULL UNIQUE REFERENCES media_objects(object_key), digest TEXT NOT NULL,
 size BIGINT NOT NULL CHECK (size >= 0), generation BIGINT NOT NULL CHECK (generation > 0)
);
CREATE INDEX media_assets_organization ON media_assets(organization_id, id);
CREATE TABLE media_uploads (
 id TEXT PRIMARY KEY, actor_id TEXT NOT NULL, organization_id TEXT NOT NULL, asset_id TEXT NOT NULL,
 name TEXT NOT NULL, object_key TEXT NOT NULL UNIQUE REFERENCES media_objects(object_key),
 state TEXT NOT NULL CHECK (state IN ('pending','writing')), size BIGINT NOT NULL CHECK (size >= 0),
 delta BIGINT NOT NULL CHECK (delta >= 0), staging_size BIGINT NOT NULL CHECK (staging_size >= 0), expected_generation BIGINT NOT NULL,
 confirm_public_replacement BOOLEAN NOT NULL DEFAULT FALSE, text_edit BOOLEAN NOT NULL DEFAULT FALSE, expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX media_uploads_expiration ON media_uploads(expires_at);
CREATE TABLE media_references (
 organization_id TEXT NOT NULL, kind TEXT NOT NULL, consumer_id TEXT NOT NULL, slot TEXT NOT NULL,
 asset_id TEXT NOT NULL REFERENCES media_assets(id) ON DELETE RESTRICT, public BOOLEAN NOT NULL DEFAULT FALSE,
 PRIMARY KEY (organization_id,kind,consumer_id,slot,asset_id)
);
CREATE INDEX media_references_asset ON media_references(asset_id,public);
ALTER TABLE content_site ADD COLUMN logo_asset_id TEXT NOT NULL DEFAULT '';
ALTER TABLE content_site ADD COLUMN brand_color TEXT NOT NULL DEFAULT '#2563eb';
ALTER TABLE content_site ADD COLUMN theme TEXT NOT NULL DEFAULT 'system';
ALTER TABLE content_site ADD COLUMN seo_title TEXT NOT NULL DEFAULT '';
ALTER TABLE content_site ADD COLUMN seo_description TEXT NOT NULL DEFAULT '';
ALTER TABLE content_site ADD COLUMN share_image_asset_id TEXT NOT NULL DEFAULT '';
ALTER TABLE content_site ADD COLUMN version BIGINT NOT NULL DEFAULT 1;

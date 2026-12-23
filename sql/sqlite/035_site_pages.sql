ALTER TABLE content_site ADD COLUMN founded_on text NOT NULL DEFAULT '';
ALTER TABLE content_site ADD COLUMN icp_number text NOT NULL DEFAULT '';
ALTER TABLE content_site ADD COLUMN police_number text NOT NULL DEFAULT '';
ALTER TABLE content_site ADD COLUMN copyright text NOT NULL DEFAULT '';
ALTER TABLE content_site ADD COLUMN about_title text NOT NULL DEFAULT '';
ALTER TABLE content_site ADD COLUMN about_body text NOT NULL DEFAULT '';
ALTER TABLE content_site ADD COLUMN footer_links text NOT NULL DEFAULT '[]';

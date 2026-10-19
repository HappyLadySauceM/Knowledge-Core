ALTER TABLE agent_configurations ADD COLUMN skill_ids TEXT NOT NULL DEFAULT '[]';
ALTER TABLE agent_configuration_versions ADD COLUMN skill_ids TEXT NOT NULL DEFAULT '[]';

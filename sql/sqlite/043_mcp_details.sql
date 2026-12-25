ALTER TABLE identity_mcp_logs ADD COLUMN target_name text NOT NULL DEFAULT '';
ALTER TABLE identity_mcp_logs ADD COLUMN failure text NOT NULL DEFAULT '';
ALTER TABLE identity_mcp_logs ADD COLUMN changes text NOT NULL DEFAULT '';

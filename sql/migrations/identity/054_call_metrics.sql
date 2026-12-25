ALTER TABLE identity_mcp_logs ADD COLUMN duration_ms bigint;
ALTER TABLE identity_mcp_logs ADD COLUMN impact text NOT NULL DEFAULT '';
ALTER TABLE identity_mcp_logs ADD COLUMN added bigint;
ALTER TABLE identity_mcp_logs ADD COLUMN removed bigint;

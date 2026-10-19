ALTER TABLE execution_tasks ADD COLUMN kind TEXT NOT NULL DEFAULT '';
ALTER TABLE collaboration_messages ADD COLUMN run_id TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX collaboration_message_run ON collaboration_messages(run_id) WHERE run_id <> '';

CREATE TABLE agent_ai_calls (
 id text PRIMARY KEY, created bigint NOT NULL, kind text NOT NULL, model text NOT NULL,
 tokens bigint NOT NULL, success boolean NOT NULL, duration_ms bigint NOT NULL
);
CREATE INDEX agent_ai_calls_recent ON agent_ai_calls(created DESC, id);

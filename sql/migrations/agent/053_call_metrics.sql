ALTER TABLE agent_ai_calls ADD COLUMN input_tokens bigint;
ALTER TABLE agent_ai_calls ADD COLUMN output_tokens bigint;
ALTER TABLE agent_ai_calls ADD COLUMN failure text NOT NULL DEFAULT '';

CREATE TABLE agent_ai_settings(id integer PRIMARY KEY, version bigint NOT NULL, settings text NOT NULL, secret text NOT NULL);
INSERT INTO agent_ai_settings VALUES(1,1,'{}','');
CREATE TABLE agent_ai_usage(day text NOT NULL, kind text NOT NULL, calls bigint NOT NULL DEFAULT 0, failures bigint NOT NULL DEFAULT 0, tokens bigint NOT NULL DEFAULT 0, PRIMARY KEY(day,kind));
CREATE TABLE agent_ai_limits(bucket text PRIMARY KEY, expires bigint NOT NULL, calls bigint NOT NULL);

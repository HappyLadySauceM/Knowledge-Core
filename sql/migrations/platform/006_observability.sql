ALTER TABLE email_outbox
 ADD COLUMN traceparent varchar(55) NOT NULL DEFAULT '',
 ADD COLUMN tracestate varchar(512) NOT NULL DEFAULT '',
 ADD COLUMN request_id varchar(64) NOT NULL DEFAULT '';
ALTER TABLE audit_events
 ADD COLUMN trace_id varchar(32) NOT NULL DEFAULT '',
 ADD COLUMN span_id varchar(16) NOT NULL DEFAULT '';

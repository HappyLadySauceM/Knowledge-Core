CREATE TABLE email_outbox (
    id uuid PRIMARY KEY,
    recipient text NOT NULL,
    subject text NOT NULL,
    ciphertext text NOT NULL,
    state text NOT NULL CHECK (state IN ('pending', 'sending', 'sent', 'failed')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    available_at timestamptz NOT NULL,
    locked_until timestamptz,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL
);

CREATE INDEX email_outbox_ready_idx
    ON email_outbox (available_at, created_at)
    WHERE state IN ('pending', 'sending');

CREATE INDEX email_outbox_expiry_idx
    ON email_outbox (expires_at, created_at, id)
    WHERE state IN ('pending', 'sending');

CREATE INDEX email_outbox_failed_idx
    ON email_outbox (id)
    WHERE state = 'failed';

CREATE INDEX email_outbox_sending_lease_idx
    ON email_outbox (locked_until, expires_at, created_at, id)
    WHERE state = 'sending';


